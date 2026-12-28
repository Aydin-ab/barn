package commands_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// newStartBarn is tasksBarn on the fake harness, with the accounts work and other.
func newStartBarn(t *testing.T) *app.Barn {
	t.Helper()
	acct := t.TempDir()
	b := tasksBarn(t, nil, "default_account = \"fake:work\"\n[accounts.fake]\nwork = \""+acct+"\"\nother = \""+acct+"\"\n")
	t.Setenv("BARN_FAKE_DIR", filepath.Join(acct, "fake"))
	return b
}

// barn new --start creates the task, then starts it with the start options and the harness args.
func TestNewStartCreatesAndStarts(t *testing.T) {
	b := newStartBarn(t)
	folder := t.TempDir()
	code, stdout, stderr := barn(t, "new", "fix-auth", "Fix it", "--start", "--account", "fake:other", "--work-dir", folder, "--json", "--", "--model", "x")
	if code != 0 || strings.Count(stdout, "\n") != 1 {
		t.Fatal(code, stdout, stderr)
	}
	data, err := model.LoadsDict(stdout)
	if err != nil {
		t.Fatal(err)
	}
	if dig(data, "task", "name") != "fix-auth" || dig(data, "task", "status") != "in_progress" || dig(data, "task", "account") != "fake:other" ||
		dig(data, "task", "session_id") != "f0001" || data.Len() != 2 {
		t.Fatalf("%s", model.Dumps(data))
	}
	got := []string{}
	for _, e := range emitted(t, b) {
		got = append(got, e.Kind)
	}
	if strings.Join(got, " ") != "task.created task.started" {
		t.Fatal(got)
	}
	task, err := b.Store.Find("fix-auth")
	if err != nil {
		t.Fatal(err)
	}
	if task.State.Folder != folder {
		t.Errorf("folder %s, want %s", task.State.Folder, folder)
	}
	if args := model.Dumps(fakeArgs(t, filepath.Dir(os.Getenv("BARN_FAKE_DIR")), "f0001")); args != `["--model", "x"]` {
		t.Errorf("args %q", args)
	}
}

func TestNewStartText(t *testing.T) {
	newStartBarn(t)
	code, stdout, stderr := barn(t, "new", "fix-auth", "--start", "--no-open")
	if code != 0 || stderr != "" {
		t.Fatal(code, stdout, stderr)
	}
	lines := lines(stdout)
	if len(lines) != 2 || lines[0] != "Created fix-auth." || !strings.HasPrefix(lines[1], "Started fix-auth on fake:work in ") {
		t.Fatalf("%q", stdout)
	}
}

// The start options and harness args need --start on barn new.
func TestNewStartOptionsNeedStart(t *testing.T) {
	tasksBarn(t, nil, "")
	for _, argv := range [][]string{{"--account", "fake:a"}, {"--work-dir", "/tmp"}, {"--no-open"}} {
		code, _, stderr := barn(t, append([]string{"new", "x"}, argv...)...)
		if code != 2 || !strings.Contains(stderr, "argument "+argv[0]+": not allowed without argument --start") {
			t.Errorf("%v: %d %s", argv, code, stderr)
		}
	}
	if code, _, stderr := barn(t, "new", "x", "--", "--model", "y"); code != 2 || !strings.HasPrefix(stderr, "usage: barn new ") ||
		!strings.HasSuffix(stderr, "\nbarn new: error: takes no args after --\n") {
		t.Errorf("%d %s", code, stderr)
	}
}

// A prompt intake writes TASK.md later, so there's nothing to start yet.
func TestNewStartWithARunningIntakeWarns(t *testing.T) {
	runner := &run.ScriptedRunner{Script: map[string][]run.Completed{"/bin/sh": {{}}}}
	tasksBarn(t, runner, "[steps]\nwrite_task = { shell = \"make-task\" }\n")
	code, stdout, stderr := barn(t, "new", "later", "--start", "--json")
	if code != 0 || strings.TrimSpace(stdout) != `{"api_version": 1, "task": null, "write_task": "running"}` ||
		!strings.Contains(stderr, "later isn't started: its TASK.md is still being written") {
		t.Fatalf("%d %q %q", code, stdout, stderr)
	}
}
