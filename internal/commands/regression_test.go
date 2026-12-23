package commands_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/commands"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/store"
	"github.com/Aydin-ab/barn/internal/testutil"
)

// Regression cases that run the commands.

// writeTaskMD writes a task folder with this TASK.md, and a sidecar with its status unless it's to do.
func writeTaskMD(t *testing.T, b *app.Barn, status, name, text string) string {
	t.Helper()
	path := filepath.Join(b.Store.Root, name)
	write(t, filepath.Join(path, "TASK.md"), text)
	if status != "todo" {
		write(t, filepath.Join(path, ".barn.json"), `{"schema_version": 1, "status": "`+status+`"}`)
	}
	return path
}

var badValues = []string{
	"due: next week\n",
	"created: \"2026-12-01\"\n",
	"priority: [high]\n",
	"folder: 123\n",
	"folder: ''\n",
}

func TestBadValuesListShowRm(t *testing.T) {
	for _, line := range badValues {
		t.Run(line, func(t *testing.T) {
			b := tasksBarn(t, nil, "")
			writeTaskMD(t, b, "todo", "a", "---\ntype: coding\n"+line+"---\n# a\n")
			for _, argv := range [][]string{{"list"}, {"list", "--json"}, {"show", "a"}, {"show", "a", "--json"}} {
				if code, _, errOut := barn(t, argv...); code != 0 || errOut != "" {
					t.Errorf("%v: got %d %q", argv, code, errOut)
				}
			}
			if code, out, _ := barn(t, "validate", "a"); code != 1 && !strings.HasPrefix(line, "folder") {
				t.Errorf("validate: %d %q", code, out)
			}
			code, out, errOut := barn(t, "rm", "a", "--json")
			if code != 0 || errOut != "" || !strings.Contains(out, `"name": "a"`) {
				t.Errorf("rm: %d %q %q", code, out, errOut)
			}
		})
	}
}

func TestBadValuesAsPlainText(t *testing.T) {
	b := tasksBarn(t, nil, "")
	writeTaskMD(t, b, "todo", "a", "---\ntype: coding\ndue: next week\ncreated: soon\npriority: [high]\n---\n")
	writeTaskMD(t, b, "todo", "b", "---\ntype: coding\ndue: 2026-12-20\n---\n")
	out := lines(func() string { _, out, _ := barn(t, "list"); return out }())
	if !reflect.DeepEqual(strings.Fields(out[1]), []string{"b", "to", "do", "medium", "2026-12-20"}) ||
		!reflect.DeepEqual(strings.Fields(out[2]), []string{"a", "to", "do", "medium", "next", "week"}) {
		t.Errorf("list: %q", out)
	}
	_, data := runJSON(t, "show", "a")
	task := data.Get("task").(*model.Dict)
	if task.Get("due") != "next week" || task.Get("created") != "soon" || task.Get("priority") != "medium" {
		t.Errorf("show: %s", model.Dumps(task))
	}
	_, got, _ := barn(t, "validate", "a")
	want := []string{
		"a: error: priority ['high'] isn't one of low, medium, high",
		"a: error: created 'soon' isn't a date (YYYY-MM-DD)",
		"a: error: due 'next week' isn't a date (YYYY-MM-DD)",
	}
	if !reflect.DeepEqual(lines(got), want) {
		t.Errorf("validate: %q", got)
	}
}

// Python checked that Task.to_json ran while the folder was still there; here the reply carries what only
// TASK.md knew.
func TestRmRepliesBeforeItDeletes(t *testing.T) {
	b := tasksBarn(t, nil, "")
	path := writeTaskMD(t, b, "todo", "a", "---\ntype: coding\npriority: high\n---\n")
	code, data := runJSON(t, "rm", "a")
	if code != 0 || dig(data, "task", "type") != "coding" || dig(data, "task", "priority") != "high" || exists(path) {
		t.Errorf("got %d %s", code, model.Dumps(data))
	}
}

func TestBomIsIgnored(t *testing.T) {
	b := tasksBarn(t, nil, "")
	writeTaskMD(t, b, "todo", "a", "\ufeff---\ntype: coding\ncreated: 2026-12-01\npriority: high\n---\n# a\n")
	task, err := b.Store.Find("a")
	if err != nil || task.Priority() != "high" || task.Body != "# a\n" {
		t.Errorf("got %+v %v", task, err)
	}
	if code, out, errOut := barn(t, "validate", "a"); code != 0 || out != "a is valid.\n" || errOut != "" {
		t.Errorf("got %d %q %q", code, out, errOut)
	}
}

func TestShowDoneTask(t *testing.T) {
	b := tasksBarn(t, nil, "")
	writeTaskMD(t, b, "done", "a", "---\ntype: coding\n---\n")
	saveState(t, b, "a", model.TaskState{On: "fake:work", StartedAt: testutil.FixedNow.Add(-2*time.Hour - 5*time.Minute), FinishedAt: testutil.FixedNow})
	_, out, _ := barn(t, "show", "a")
	got := lines(out)
	if got[0] != "Task      a" || got[3] != "Folder    "+filepath.Join(b.Store.Root, "a") || got[4] != "Ran       2h 05m" {
		t.Errorf("got %q", out)
	}
	for _, line := range got {
		if strings.HasPrefix(line, "Since") {
			t.Errorf("got %q", out)
		}
	}
}

// regressionBarn is their barn: the fake on tmp, the accounts fake:work and fake:other, the
// status folders made. It returns the Barn and tmp.
func regressionBarn(t *testing.T) (*app.Barn, string) {
	t.Helper()
	home := testutil.Isolated(t)
	tmp := t.TempDir()
	t.Setenv("BARN_FAKE_DIR", filepath.Join(tmp, "fake"))
	acct := filepath.Join(tmp, "acct")
	path := filepath.Join(tmp, "config.toml")
	write(t, path, `tasks_dir = "`+filepath.Join(home, "Tasks")+`"`+"\ndefault_account = \"fake:work\"\n"+
		"[accounts.fake]\nwork = \""+acct+"\"\nother = \""+acct+"\"\n")
	if err := os.Mkdir(acct, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadConfig(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	b := app.FromConfig(cfg, &run.ScriptedRunner{Script: map[string][]run.Completed{}})
	if err := b.Store.EnsureLayout(); err != nil {
		t.Fatal(err)
	}
	commands.SetLoad(t, b)
	return b, tmp
}

// The start and finish halves of test_bad_values_list_show_start_finish_rm.
func TestBadValuesStartFinish(t *testing.T) {
	for _, line := range badValues {
		t.Run(line, func(t *testing.T) {
			b, _ := regressionBarn(t)
			writeTaskMD(t, b, "todo", "a", "---\ntype: coding\n"+line+"---\n# a\n")
			for _, argv := range [][]string{{"start", "a", "--no-open", "--json"}, {"finish", "a", "--json"}} {
				if code, out, errOut := barn(t, argv...); code != 0 {
					t.Errorf("%v: got %d %q %q", argv, code, out, errOut)
				}
			}
			code, out, errOut := barn(t, "rm", "a", "--json")
			if code != 0 || errOut != "" || !strings.Contains(out, `"name": "a"`) {
				t.Errorf("rm: %d %q %q", code, out, errOut)
			}
		})
	}
}

func TestUnreadableSidecarChangesNothing(t *testing.T) {
	for _, c := range []struct {
		status string
		argv   []string
	}{
		{"todo", []string{"start", "a", "--no-open"}},
		{"in-progress", []string{"finish", "a"}},
		{"done", []string{"reopen", "a", "--no-open"}},
		{"in-progress", []string{"reset", "a"}},
		{"in-progress", []string{"switch", "a", "fake:other", "--no-open"}},
	} {
		t.Run(c.argv[0], func(t *testing.T) {
			b, tmp := regressionBarn(t)
			path := writeTaskMD(t, b, c.status, "a", "---\ntype: coding\n---\n")
			sidecar := filepath.Join(path, store.Sidecar)
			write(t, sidecar, "{x")
			code, _, errOut := barn(t, c.argv...)
			if code != 1 || !strings.HasPrefix(errOut, "barn: E011") || !strings.Contains(errOut, ".barn.json is unreadable") {
				t.Errorf("got %d %q", code, errOut)
			}
			if text, err := os.ReadFile(sidecar); err != nil || string(text) != "{x" || !isDir(path) {
				t.Errorf("sidecar: %q %v", text, err)
			}
			if calls := runner(b).Calls; len(calls) != 0 {
				t.Errorf("calls: %v", calls)
			}
			if got := emitted(t, b); len(got) != 0 {
				t.Errorf("events: %v", got)
			}
			if exists(filepath.Join(tmp, "fake", "sessions")) {
				t.Error("the fake made a session")
			}
		})
	}
}

func TestJSONNeverOpens(t *testing.T) {
	b, _ := regressionBarn(t)
	writeTaskMD(t, b, "todo", "a", "---\ntype: coding\n---\n")
	for _, argv := range [][]string{{"start", "a"}, {"switch", "a", "fake:other"}, {"finish", "a"}, {"reopen", "a"}} {
		if code, _ := runJSON(t, argv...); code != 0 {
			t.Errorf("%v: code %d", argv, code)
		}
	}
	if got := execs(b); len(got) != 0 {
		t.Errorf("execs: %v", got)
	}
}

func TestTaskEventsCarryTheFolder(t *testing.T) {
	b, _ := regressionBarn(t)
	for _, argv := range [][]string{
		{"new", "a"},
		{"start", "a", "--no-open"},
		{"switch", "a", "fake:other", "--no-open"},
		{"reset", "a"},
		{"start", "a", "--no-open"},
		{"finish", "a"},
		{"reopen", "a", "--no-open"},
		{"finish", "a"},
		{"rm", "a"},
	} {
		if code, _, errOut := barn(t, argv...); code != 0 {
			t.Fatalf("%v: %d %q", argv, code, errOut)
		}
	}
	got := []string{}
	for _, e := range emitted(t, b) {
		if strings.HasPrefix(e.Kind, "task.") {
			got = append(got, e.Kind+" "+model.PyStr(e.Data.Get("path")))
		}
	}
	root := b.Store.Root
	todo, doing, done := filepath.Join(root, "a"), filepath.Join(root, "a"), filepath.Join(root, "a")
	want := []string{
		"task.created " + todo,
		"task.started " + doing,
		"task.switched " + doing,
		"task.reset " + todo,
		"task.started " + doing,
		"task.finished " + done,
		"task.reopened " + doing,
		"task.finished " + done,
		"task.removed " + done,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestATaskWithoutTypeOrCreated(t *testing.T) {
	b := tasksBarn(t, nil, "")
	writeTaskMD(t, b, "todo", "bare", "---\npriority: low\n---\n# bare\n")
	for _, argv := range [][]string{{"list"}, {"show", "bare"}, {"status"}, {"status", "--json"}, {"show", "bare", "--json"}} {
		if code, _, errOut := barn(t, argv...); code != 0 || errOut != "" {
			t.Errorf("%v: got %d %q", argv, code, errOut)
		}
	}
	code, data := runJSON(t, "list")
	task := data.Get("tasks").([]any)[0].(*model.Dict)
	if code != 0 || task.Get("type") != nil || !task.Has("created") || task.Get("created") != nil {
		t.Errorf("got %d %s", code, model.Dumps(data))
	}
	if code, out, _ := barn(t, "validate", "bare"); code != 0 {
		t.Errorf("validate: %d %q", code, out)
	}
	writeTaskMD(t, b, "todo", "empty", "---\ntype:\ncreated:\n---\n# empty\n")
	if code, out, _ := barn(t, "validate", "empty"); code != 0 || out != "empty is valid.\n" {
		t.Errorf("validate empty: %d %q", code, out)
	}
	_, data = runJSON(t, "show", "empty")
	if task := data.Get("task").(*model.Dict); task.Get("type") != nil || !task.Has("created") || task.Get("created") != nil {
		t.Errorf("show empty: %s", model.Dumps(data))
	}
}
