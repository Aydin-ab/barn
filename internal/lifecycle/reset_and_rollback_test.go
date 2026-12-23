package lifecycle

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/store"
)

// Reset stops the session as finish does, so a start after it launches a second session and
// the first no longer runs; with --keep-session the first still runs.
func TestResetStopsTheSessionAndStartLaunchesAnother(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("", nil)
	must[*model.Task](t)(Reset(b, "fix-auth", false))
	eq(t, f.session("f0001").Get("state"), any("stopped"))
	task := must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false))
	eq(t, ids(task), "f0001 f0002")
	eq(t, endeds(task), "f0001:stopped f0002:None")
	eq(t, f.session("f0001").Get("state"), any("stopped"))
	eq(t, f.session("f0002").Get("name"), any("fix-auth"))
}

func TestResetKeepSessionLeavesItRunningAndStartLaunchesAnother(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("", nil)
	must[*model.Task](t)(Reset(b, "fix-auth", true))
	task := must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false))
	eq(t, ids(task), "f0001 f0002")
	eq(t, f.session("f0001").Get("state"), any("running"))
}

// A launch that fails after the old session was stopped records that session as ended: stopped.
func TestSwitchLaunchFailureMarksTheStoppedSession(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("", nil)
	f.patch.launch = func(model.LaunchSpec) (model.SessionRef, error) {
		return model.SessionRef{}, errs.New("E014", "fake:other", "full")
	}
	_, err := Switch(b, "fix-auth", "fake:other", false, nil)
	code(t, err, "E014")
	eq(t, f.session("f0001").Get("state"), any("stopped"))
	task := find(t, b, "fix-auth")
	eq(t, task.Status, model.InProgress)
	eq(t, task.State.On, "fake:work")
	eq(t, endeds(task), "f0001:stopped")
	eqList(t, kindsOnly(t, b), []string{"task.started"})
}

func TestSwitchLaunchFailureLeavesAnUnstoppedSessionOpen(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("", nil)
	f.patch.noStop = true
	f.patch.launch = func(model.LaunchSpec) (model.SessionRef, error) {
		return model.SessionRef{}, errs.New("E014", "fake:other", "full")
	}
	_, err := Switch(b, "fix-auth", "fake:other", false, nil)
	code(t, err, "E014")
	eq(t, endeds(find(t, b, "fix-auth")), "f0001:None")
}

// setStatusOnDisk is another command changing the task's status while this one runs.
func setStatusOnDisk(t *testing.T, path string, status model.Status) {
	t.Helper()
	sidecar := `{"schema_version": 1, "status": "` + string(status) + `"}`
	if err := os.WriteFile(filepath.Join(path, store.Sidecar), []byte(sidecar), 0o644); err != nil {
		t.Fatal(err)
	}
}

// When the rollback fails too, the original error stays and a warning says why.
func TestStartRollbackFailureKeepsTheErrorAndWarns(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	path := filepath.Join(b.Store.Root, "fix-auth")
	f.patch.launch = func(model.LaunchSpec) (model.SessionRef, error) {
		setStatusOnDisk(t, path, model.Done)
		return model.SessionRef{}, errs.New("E014", "fake:work", "full")
	}
	_, err := Start(b, "fix-auth", "", "", nil, false)
	eq(t, code(t, err, "E014").Message, "launch on fake:work failed: full")
	eq(t, f.stderr.String(), "barn: warning: couldn't set fix-auth back to to do (E004 fix-auth is done; "+
		"this needs in progress)\n")
	eq(t, isFile(filepath.Join(path, "TASK.md")), true)
}

func TestReopenRollbackFailureKeepsTheErrorAndWarns(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("", nil)
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	path := filepath.Join(b.Store.Root, "fix-auth")
	f.patch.resume = func(model.SessionRef, model.LaunchSpec) (model.SessionRef, error) {
		setStatusOnDisk(t, path, model.Todo)
		return model.SessionRef{}, errs.New("E014", "fake:work", "full")
	}
	_, err := Reopen(b, "fix-auth", false, false, nil)
	code(t, err, "E014")
	eq(t, f.stderr.String(), "barn: warning: couldn't set fix-auth back to done (E004 fix-auth is to do; "+
		"this needs in progress)\n")
	eq(t, isFile(filepath.Join(path, "TASK.md")), true)
}

func TestStartRollbackMovesBackWithoutAWarning(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	f.patch.launch = func(model.LaunchSpec) (model.SessionRef, error) {
		return model.SessionRef{}, errs.New("E014", "fake:work", "full")
	}
	_, err := Start(b, "fix-auth", "", "", nil, false)
	code(t, err, "E014")
	eq(t, f.stderr.String(), "")
	eq(t, find(t, b, "fix-auth").Status, model.Todo)
}

// rm never deletes a task whose sidecar it can't read: its status is unknown, so it may be in progress.
func TestRmRefusesATaskWhoseSidecarIsUnreadable(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("", nil)
	path := filepath.Join(b.Store.Root, "fix-auth")
	if err := os.WriteFile(filepath.Join(path, store.Sidecar), []byte("{oops"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, force := range []bool{false, true} {
		_, err := Remove(b, "fix-auth", force)
		code(t, err, "E011")
		eq(t, isFile(filepath.Join(path, "TASK.md")), true)
	}
}

// A switch whose recorded folder is gone runs the setup step again, as reopen does, before it stops anything.
func TestSwitchRunsSetupWhenTheFolderIsGone(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("", nil)
	task := find(t, b, "fix-auth")
	task.State.Folder = filepath.Join(t.TempDir(), "gone")
	if err := b.Store.SaveState(task); err != nil {
		t.Fatal(err)
	}
	switched := must[*model.Task](t)(Switch(b, "fix-auth", "fake:other", false, nil))
	eq(t, switched.State.Folder, task.Path)
	eq(t, switched.Status, model.InProgress)
}
