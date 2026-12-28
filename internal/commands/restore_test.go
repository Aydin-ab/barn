package commands_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Aydin-ab/barn/internal/model"
)

// stopFakeSession marks a fake session stopped, as a reboot would leave it.
func stopFakeSession(t *testing.T, tmp, id string) {
	t.Helper()
	path := filepath.Join(tmp, "fake", "sessions", id+".json")
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := model.LoadsDict(string(text))
	if err != nil {
		t.Fatal(err)
	}
	data.Set("state", "stopped")
	write(t, path, model.Dumps(data))
}

func TestRestoreSaysWhatItBroughtBack(t *testing.T) {
	_, tmp := lifecycleBarn(t)
	barn(t, "start", "fix-auth", "--no-open")
	stopFakeSession(t, tmp, "f0001")
	if code, out, errOut := barn(t, "restore"); code != 0 || out != "Restored fix-auth on fake:work (session f0001).\n" || errOut != "" {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	if code, out, errOut := barn(t, "restore"); code != 0 || out != "Nothing to restore.\n" || errOut != "" {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	if code, out, errOut := barn(t, "restore", "fix-auth"); code != 0 || out != "fix-auth: its session is still running.\n" || errOut != "" {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
}

func TestRestoreJSONListsEachOutcome(t *testing.T) {
	_, tmp := lifecycleBarn(t)
	barn(t, "start", "fix-auth", "--no-open")
	stopFakeSession(t, tmp, "f0001")
	code, data := runJSON(t, "restore")
	restored, _ := data.Get("restored").([]any)
	if code != 0 || len(restored) != 1 || restored[0].(*model.Dict).Get("name") != "fix-auth" {
		t.Fatalf("%d %s", code, model.Dumps(data))
	}
	for _, key := range []string{"running", "failed"} {
		if list, ok := data.Get(key).([]any); !ok || len(list) != 0 {
			t.Errorf("%s: %v", key, data.Get(key))
		}
	}
}

func TestRestoreReportsAFailureAndExitsOne(t *testing.T) {
	b, tmp := lifecycleBarn(t)
	barn(t, "start", "fix-auth", "--no-open")
	stopFakeSession(t, tmp, "f0001")
	task, err := b.Store.Find("fix-auth")
	if err != nil {
		t.Fatal(err)
	}
	task.State.Sessions[0].Account = "gone"
	if err := b.Store.SaveState(task); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := barn(t, "restore"); code != 1 || out != "" || errOut != "barn: E007 fix-auth: no account fake:gone in config\n" {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	code, data := runJSON(t, "restore")
	failed, _ := data.Get("failed").([]any)
	if code != 1 || len(failed) != 1 || failed[0].(*model.Dict).Get("task") != "fix-auth" {
		t.Fatalf("%d %s", code, model.Dumps(data))
	}
	if e, _ := failed[0].(*model.Dict).Get("error").(*model.Dict); e == nil || e.Get("code") != "E007" {
		t.Fatalf("%s", model.Dumps(data))
	}
}

func TestRestoreRefusesATaskThatIsntInProgress(t *testing.T) {
	lifecycleBarn(t)
	if code, _, errOut := barn(t, "restore", "fix-auth"); code != 1 || errOut != "barn: E004 fix-auth is to do, but this needs in progress\n" {
		t.Fatalf("%d %q", code, errOut)
	}
}
