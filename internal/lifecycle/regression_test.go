package lifecycle

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/store"
)

// Lifecycle regression cases. The command-line halves (list, show, validate, and
// --json never opening) are the commands' tests.

func (f *fixture) regressionBarn() *app.Barn {
	f.t.Helper()
	b := f.barn("", nil)
	if err := b.Store.EnsureLayout(); err != nil {
		f.t.Fatal(err)
	}
	return b
}

// write writes a task folder with this TASK.md, and a sidecar with its status unless it's to do.
func write(t *testing.T, b *app.Barn, status, name, text string) string {
	t.Helper()
	path := filepath.Join(b.Store.Root, name)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "TASK.md"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if status != "todo" {
		sidecar := `{"schema_version": 1, "status": "` + status + `"}`
		if err := os.WriteFile(filepath.Join(path, store.Sidecar), []byte(sidecar), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

var bad = []string{
	"due: next week\n",
	"created: \"2026-12-01\"\n",
	"priority: [high]\n",
	"folder: 123\n",
	"folder: ''\n",
}

func TestBadValuesStartFinishRm(t *testing.T) {
	for _, line := range bad {
		t.Run(line, func(t *testing.T) {
			f := newFixture(t)
			b := f.regressionBarn()
			write(t, b, "todo", "a", "---\ntype: coding\n"+line+"---\n# a\n")
			must[*model.Task](t)(Start(b, "a", "", "", nil, false))
			must[*model.Task](t)(Finish(b, "a", false, false))
			eq(t, must[*model.Task](t)(Remove(b, "a")).Name, "a")
		})
	}
}

func TestUnreadableSidecarChangesNothing(t *testing.T) {
	for _, c := range []struct {
		status string
		call   func(*app.Barn) error
	}{
		{"todo", func(b *app.Barn) error { _, err := Start(b, "a", "", "", nil, false); return err }},
		{"in_progress", func(b *app.Barn) error { _, err := Finish(b, "a", false, false); return err }},
		{"done", func(b *app.Barn) error { _, err := Reopen(b, "a", false, false, nil); return err }},
		{"in_progress", func(b *app.Barn) error { _, err := Reset(b, "a", false); return err }},
		{"in_progress", func(b *app.Barn) error { _, err := Switch(b, "a", "fake:other", false, nil); return err }},
	} {
		t.Run(c.status, func(t *testing.T) {
			f := newFixture(t)
			b := f.regressionBarn()
			path := write(t, b, c.status, "a", "---\ntype: coding\n---\n")
			sidecar := filepath.Join(path, store.Sidecar)
			if err := os.WriteFile(sidecar, []byte("{x"), 0o644); err != nil {
				t.Fatal(err)
			}
			e := code(t, c.call(b), "E011")
			eq(t, strings.Contains(e.Message, ".barn.json is unreadable"), true)
			eq(t, string(must[[]byte](t)(os.ReadFile(sidecar))), "{x")
			eq(t, len(calls(b)), 0)
			eqList(t, kinds(t, b), []string{})
			eq(t, f.sessionsExist(), false)
		})
	}
}

func TestTaskEventsCarryTheFolder(t *testing.T) {
	f := newFixture(t)
	b := f.regressionBarn()
	must[*model.Task](t)(New(b, "a", "", nil))
	must[*model.Task](t)(Start(b, "a", "", "", nil, false))
	must[*model.Task](t)(Switch(b, "a", "fake:other", false, nil))
	must[*model.Task](t)(Reset(b, "a", false))
	must[*model.Task](t)(Start(b, "a", "", "", nil, false))
	must[*model.Task](t)(Finish(b, "a", false, false))
	must[*model.Task](t)(Reopen(b, "a", false, false, nil))
	must[*model.Task](t)(Finish(b, "a", false, false))
	must[*model.Task](t)(Remove(b, "a"))
	evs := must[[]model.Event](t)(b.Log.Read(nil, ""))
	got := []string{}
	for _, e := range evs {
		if strings.HasPrefix(e.Kind, "task.") {
			got = append(got, e.Kind+" "+model.PyStr(e.Data.Get("path")))
		}
	}
	root := b.Store.Root
	todo, doing, done := filepath.Join(root, "a"), filepath.Join(root, "a"), filepath.Join(root, "a")
	eqList(t, got, []string{
		"task.created " + todo,
		"task.started " + doing,
		"task.switched " + doing,
		"task.reset " + todo,
		"task.started " + doing,
		"task.finished " + done,
		"task.reopened " + doing,
		"task.finished " + done,
		"task.removed " + done,
	})
}

func TestEventHandlersRunInTheTaskFolder(t *testing.T) {
	f := newFixture(t)
	b := f.barn("[events]\n\"task.finished\" = { shell = \"pwd\" }\n", map[string][]run.Completed{"/bin/sh -c": {{}}})
	write(t, b, "in_progress", "a", "---\ntype: coding\n---\n")
	must[*model.Task](t)(Finish(b, "a", false, false))
	var found []string
	done := filepath.Join(b.Store.Root, "a")
	for _, c := range calls(b) {
		if c.Argv[len(c.Argv)-1] == "pwd" {
			found = append(found, c.Cwd+" "+*c.Env["BARN_TASK_PATH"])
		}
	}
	eqList(t, found, []string{done + " " + done})
}
