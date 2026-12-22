package hooks

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/model"
)

// barn.handler_failed names where the handler is configured, never its text or its stderr.
func TestAFailedHandlerIsLoggedByWhereItIsConfigured(t *testing.T) {
	f := setup(t)
	h := f.make("[events]\n'task.started' = [{ shell = 'echo fine' }, { shell = \": 'Authorization: Bearer SECRET'; echo api_key=SECRET >&2; exit 3\" }]\n"+
		"'*' = { shell = 'exit 4' }\n", nil)
	h.Emit(f.taskEvent("task.started"))
	logged := readKinds(t, h, "barn.handler_failed")
	if len(logged) != 2 {
		t.Fatal(kindsOf(logged))
	}
	want := []*model.Dict{
		model.NewDict("handler", `events."task.started"[1] (shell)`, "event", "task.started", "exit", 3),
		model.NewDict("handler", `events."*"[0] (shell)`, "event", "task.started", "exit", 4),
	}
	for i, e := range logged {
		if !model.Equal(e.Data, want[i]) {
			t.Error(model.Dumps(e.Data))
		}
	}
	warned := f.stderr.String()
	for _, line := range []string{
		"barn: warning: events.\"task.started\"[1] (shell) failed: api_key=SECRET\n",
		"barn: warning: events.\"*\"[0] (shell) failed: exit 4\n",
	} {
		if !strings.Contains(warned, line) {
			t.Errorf("no %q in %q", line, warned)
		}
	}
	if strings.Contains(warned, "Bearer") {
		t.Error(warned)
	}
	noSecretUnder(t, h.Config.StateDir)
}

func TestAStepHandlerIsNamedByItsStep(t *testing.T) {
	if got := StepWhere("on_limit", "switch_to"); got != "steps.on_limit (switch_to)" {
		t.Error(got)
	}
	if got := eventWhere("task.finished", 0, "shell"); got != `events."task.finished"[0] (shell)` {
		t.Error(got)
	}
}

func noSecretUnder(t *testing.T, dir string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "SECRET") {
			t.Errorf("%s holds the secret: %s", path, data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
