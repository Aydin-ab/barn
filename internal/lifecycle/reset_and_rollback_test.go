package lifecycle

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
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

// When the rollback move fails too, the original error stays and a warning says where the
// task's folder is.
func TestStartRollbackFailureKeepsTheErrorAndWarns(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	todo := filepath.Join(b.Store.Root, "todo", "fix-auth")
	inProgress := filepath.Join(b.Store.Root, "in-progress", "fix-auth")
	f.patch.launch = func(model.LaunchSpec) (model.SessionRef, error) {
		if err := os.MkdirAll(todo, 0o755); err != nil {
			t.Fatal(err)
		}
		return model.SessionRef{}, errs.New("E014", "fake:work", "full")
	}
	_, err := Start(b, "fix-auth", "", "", nil, false)
	eq(t, code(t, err, "E014").Message, "launch on fake:work failed: full")
	eq(t, f.stderr.String(), "barn: warning: couldn't move fix-auth back to to do (E003 a task named fix-auth "+
		"exists); its folder is still "+inProgress+"\n")
	eq(t, isFile(filepath.Join(inProgress, "TASK.md")), true)
}

func TestReopenRollbackFailureKeepsTheErrorAndWarns(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("", nil)
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	done := filepath.Join(b.Store.Root, "done", "fix-auth")
	inProgress := filepath.Join(b.Store.Root, "in-progress", "fix-auth")
	f.patch.resume = func(model.SessionRef, model.LaunchSpec) (model.SessionRef, error) {
		if err := os.MkdirAll(done, 0o755); err != nil {
			t.Fatal(err)
		}
		return model.SessionRef{}, errs.New("E014", "fake:work", "full")
	}
	_, err := Reopen(b, "fix-auth", false, false, nil)
	code(t, err, "E014")
	eq(t, f.stderr.String(), "barn: warning: couldn't move fix-auth back to done (E003 a task named fix-auth "+
		"exists); its folder is still "+inProgress+"\n")
	eq(t, isFile(filepath.Join(inProgress, "TASK.md")), true)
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
