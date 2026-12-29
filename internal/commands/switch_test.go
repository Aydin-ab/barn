package commands_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/lifecycle"
	"github.com/Aydin-ab/barn/internal/model"
)

// The command side of switch. internal/lifecycle tests the rest.

// switchBarn is fix-auth started on fake:work, nothing opened. It returns the Barn and tmp.
func switchBarn(t *testing.T) (*app.Barn, string) {
	t.Helper()
	b, tmp := regressionBarn(t)
	meta := model.NewDict("type", "coding", "created", model.Date{Year: 2026, Month: 12, Day: 18})
	if _, err := b.Store.Create("fix-auth", meta, "# fix-auth\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := lifecycle.Start(b, "fix-auth", "", "", nil, false); err != nil {
		t.Fatal(err)
	}
	return b, tmp
}

func fakeSession(t *testing.T, tmp, id string) map[string]any {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(tmp, "fake", "sessions", id+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(text, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func endeds(t *testing.T, b *app.Barn) []string {
	t.Helper()
	task, err := b.Store.Find("fix-auth")
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, ref := range task.State.Sessions {
		out = append(out, ref.Ended)
	}
	return out
}

// On a fake that declares no stop, switch warns E010 and still launches the new session.
func TestSwitchAdapterWithoutStop(t *testing.T) {
	patch := patchFake(t)
	b, tmp := switchBarn(t)
	patch.noStop = true
	expect(t, []string{"switch", "fix-auth", "fake:other", "--no-open"}, 0,
		"Switched fix-auth from fake:work to fake:other (session f0002).\n"+
			"Session f0001 on fake:work is still running. Stop it there.\n",
		"barn: warning: E010 fake can't stop this session\n")
	if state := fakeSession(t, tmp, "f0001")["state"]; state != "running" {
		t.Errorf("f0001: %v", state)
	}
	if got := endeds(t, b); got[0] != "switched" {
		t.Errorf("endeds: %q", got)
	}
}

func TestSwitchStopFailureWarnsAndSwitches(t *testing.T) {
	patch := patchFake(t)
	b, _ := switchBarn(t)
	patch.stop = func(model.SessionRef) error { return errs.New("E008", "fake:work", "not signed in") }
	code, out, errOut := barn(t, "switch", "fix-auth", "fake:other", "--no-open")
	if code != 0 || errOut != "barn: warning: E008 fake:work: not signed in\n" {
		t.Errorf("got %d %q", code, errOut)
	}
	if !strings.Contains(out, "Session f0001 on fake:work is still running. Stop it there.") {
		t.Errorf("out %q", out)
	}
	task, err := b.Store.Find("fix-auth")
	if err != nil || task.State.On != "fake:other" || !reflect.DeepEqual(endeds(t, b), []string{"switched", ""}) {
		t.Errorf("saved: %+v %v", task.State, err)
	}
}

func TestSwitchNoOpenAndJSON(t *testing.T) {
	b, _ := switchBarn(t)
	code, data := runJSON(t, "switch", "fix", "fake:other", "--no-open")
	if code != 0 || dig(data, "task", "account") != "fake:other" || dig(data, "task", "session_id") != "f0002" {
		t.Errorf("got %d %s", code, model.Dumps(data))
	}
	if got := execs(b); len(got) != 0 {
		t.Errorf("execs: %v", got)
	}
}

func TestSwitchText(t *testing.T) {
	b, _ := switchBarn(t)
	expect(t, []string{"switch", "fix", "fake:other"}, 0, "Switched fix-auth from fake:work to fake:other (session f0002).\n", "")
	h, err := b.Harness("fake")
	if err != nil {
		t.Fatal(err)
	}
	want := h.AttachArgv(model.SessionRef{Harness: "fake", Account: "other", ID: "f0002"})
	if got := execs(b); !reflect.DeepEqual(got, [][]string{want}) {
		t.Errorf("execs: %v", got)
	}
}

func TestSwitchArgsReachTheLaunch(t *testing.T) {
	b, tmp := switchBarn(t)
	if code, _, errOut := barn(t, "switch", "fix-auth", "fake:other", "--no-open", "--", "--model", "y"); code != 0 {
		t.Fatalf("switch: %d %q", code, errOut)
	}
	if got := fakeSession(t, tmp, "f0002")["args"]; !reflect.DeepEqual(got, []any{"--model", "y"}) {
		t.Errorf("args: %v", got)
	}
	if _, err := lifecycle.Switch(b, "fix-auth", "fake:work", false, []string{"--z"}); err != nil {
		t.Fatal(err)
	}
	if got := fakeSession(t, tmp, "f0003")["args"]; !reflect.DeepEqual(got, []any{"--z"}) {
		t.Errorf("args: %v", got)
	}
}

// A session that already ended needs no stop: the switch keeps how it ended, and says nothing of it, even when
// Barn couldn't reach it.
func TestASwitchOverAnEndedSessionSaysNothingOfIt(t *testing.T) {
	b, _ := switchBarn(t)
	task, err := b.Store.Find("fix-auth")
	if err != nil {
		t.Fatal(err)
	}
	task.State.Current().Ended = "stopped"
	task.State.Current().Extra.Set("config_dir", "/tmp/elsewhere")
	if err := b.Store.SaveState(task); err != nil {
		t.Fatal(err)
	}
	expect(t, []string{"switch", "fix", "fake:other"}, 0, "Switched fix-auth from fake:work to fake:other (session f0002).\n", "")
	if got := endeds(t, b); !reflect.DeepEqual(got, []string{"stopped", ""}) {
		t.Errorf("ended: %v", got)
	}
}
