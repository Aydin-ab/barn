package lifecycle

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

func TestAttachArgvOpensTheCurrentSessionInTheTasksFolder(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	task, argv, folder, err := AttachArgv(b, "fix-auth", "")
	if err != nil {
		t.Fatal(err)
	}
	eqList(t, argv, attachArgv("f0001"))
	eq(t, folder, task.Path)
}

func TestAttachArgvOpensAnEarlierSessionByTheStartOfItsID(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	must[*model.Task](t)(Switch(b, "fix-auth", "fake:other", false, nil))
	_, argv, _, err := AttachArgv(b, "fix-auth", "f0001")
	if err != nil {
		t.Fatal(err)
	}
	eqList(t, argv, attachArgv("f0001"))
	_, argv, _, err = AttachArgv(b, "fix-auth", "f0002")
	if err != nil {
		t.Fatal(err)
	}
	eqList(t, argv, attachArgv("f0002"))
	_, _, _, err = AttachArgv(b, "fix-auth", "f000")
	code(t, err, "E013")
	eq(t, err.Error(), `E013 fix-auth has no session: several ids start with "f000"`)
	_, _, _, err = AttachArgv(b, "fix-auth", "zz")
	code(t, err, "E013")
	eq(t, err.Error(), `E013 fix-auth has no session: no id starts with "zz"`)
}

func TestAttachArgvOpensASessionOfADoneTask(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	_, argv, _, err := AttachArgv(b, "fix-auth", "f0001")
	if err != nil {
		t.Fatal(err)
	}
	eqList(t, argv, attachArgv("f0001"))
}

// The harness may look for a stopped session in the folder it ran in, so attach runs its command there.
func TestAttachRunsTheCommandInTheSessionsFolder(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	if _, err := Attach(b, "fix-auth", ""); err != nil {
		t.Fatal(err)
	}
	calls := b.Runner.(*run.ScriptedRunner).Calls
	i := slices.IndexFunc(calls, func(c run.Call) bool { return c.Exec })
	if i < 0 {
		t.Fatal("no exec")
	}
	eq(t, calls[i].Cwd, find(t, b, "fix-auth").Path)
}

// elsewhere records the task's session in a sign-in folder the config doesn't list, so Barn can't reach it.
func elsewhere(t *testing.T, b *app.Barn) {
	t.Helper()
	task, err := b.Store.Find("fix-auth")
	if err != nil {
		t.Fatal(err)
	}
	task.State.Current().Extra.Set("config_dir", "/tmp/elsewhere")
	if err := b.Store.SaveState(task); err != nil {
		t.Fatal(err)
	}
}

const cantReach = "fake:work: the session's sign-in folder isn't in your config"

func TestAttachRefusesASessionInAFolderTheConfigDoesntList(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	elsewhere(t, b)
	_, _, _, err := AttachArgv(b, "fix-auth", "")
	eq(t, code(t, err, "E008").Message, cantReach)
}

// Finish can't reach such a session, so it says the session still runs rather than record it stopped.
func TestFinishWarnsOfASessionInAFolderTheConfigDoesntList(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	elsewhere(t, b)
	task := must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	eq(t, task.Status, model.Done)
	eq(t, f.session("f0001").Get("state"), any("running"))
	eq(t, endeds(task), "f0001:None")
	eq(t, f.stderr.String(), "barn: warning: session f0001 on fake:work is still running: "+cantReach+"\n")
}

// A second agent in the same folder would be worse than none, so switch and a fresh reopen refuse.
func TestSwitchAndAFreshReopenRefuseBesideASessionInAFolderTheConfigDoesntList(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	elsewhere(t, b)
	_, err := Switch(b, "fix-auth", "fake:other", false, nil)
	eq(t, code(t, err, "E008").Message, cantReach)
	f.patch.stop = func(model.SessionRef) error { t.Error("stopped"); return nil }
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	f.stderr.Reset()
	_, err = Reopen(b, "fix-auth", true, false, nil)
	eq(t, code(t, err, "E008").Message, cantReach)
	eq(t, find(t, b, "fix-auth").Status, model.Done)
	eq(t, f.session("f0001").Get("state"), any("running"))
	if paths, _ := filepath.Glob(filepath.Join(f.fakeDir, "sessions", "f*.json")); len(paths) != 1 {
		t.Errorf("sessions: %v", paths)
	}
}

// A reset can't stop such a session, so a start after it refuses too.
func TestStartRefusesBesideASessionInAFolderTheConfigDoesntList(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	elsewhere(t, b)
	must[*model.Task](t)(Reset(b, "fix-auth", false))
	_, err := Start(b, "fix-auth", "", "", nil, false)
	eq(t, code(t, err, "E008").Message, cantReach)
	eq(t, f.session("f0001").Get("state"), any("running"))
	if paths, _ := filepath.Glob(filepath.Join(f.fakeDir, "sessions", "f*.json")); len(paths) != 1 {
		t.Errorf("sessions: %v", paths)
	}
}

func TestRestartRefusesASessionInAFolderTheConfigDoesntList(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	elsewhere(t, b)
	_, err := Restart(b, "fix-auth", false, false, nil)
	eq(t, code(t, err, "E008").Message, cantReach)
	eq(t, f.session("f0001").Get("state"), any("running"))
}
