package lifecycle

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/harness/fake"
	"github.com/Aydin-ab/barn/internal/model"
)

// crash ends a task's current session in the fake, as a reboot would, and leaves the task in progress.
func crash(t *testing.T, b *app.Barn, name string) {
	t.Helper()
	h, err := b.Harness("fake")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.(harness.Stopper).Stop(*find(t, b, name).State.Current()); err != nil {
		t.Fatal(err)
	}
}

func outcomes(results []Restored) string {
	out := ""
	for _, r := range results {
		out += r.Task.Name + ":" + r.Outcome + " "
	}
	return out
}

func lastEvent(t *testing.T, b *app.Barn) model.Event {
	t.Helper()
	evs, err := b.Log.Read(nil, "", "")
	if err != nil || len(evs) == 0 {
		t.Fatal("no events", err)
	}
	return evs[len(evs)-1]
}

func TestRestoreResumesAStoppedSessionInPlace(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	crash(t, b, "fix-auth")
	results := must[[]Restored](t)(Restore(b, nil))
	eq(t, outcomes(results), "fix-auth:restored ")
	task := find(t, b, "fix-auth")
	eq(t, task.Status, model.InProgress)
	eq(t, ids(task), "f0001")
	eq(t, task.State.StartedAt.Equal(now), true)
	s := f.session("f0001")
	eq(t, s.Get("state"), any("running"))
	prompts := strs(s.Get("prompts"))
	eq(t, prompts[len(prompts)-1], "Do the task in TASK.md at "+task.Path+". Continue where the last session stopped.")
	e := lastEvent(t, b)
	eq(t, e.Kind+" "+e.Task+" "+e.Account, "task.restored fix-auth fake:work")
	eq(t, e.Data.Get("session_id"), any("f0001"))
	eq(t, e.Data.Get("previous_session_id"), any("f0001"))
	eq(t, e.Data.Get("path"), any(task.Path))
}

func TestRestoreLeavesARunningSessionAlone(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	eq(t, outcomes(must[[]Restored](t)(Restore(b, nil))), "fix-auth:running ")
	eq(t, len(strs(f.session("f0001").Get("prompts"))), 1)
	eqList(t, kindsOnly(t, b), []string{"task.started"})
}

func TestRestoreTakesOnlyTasksInProgress(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	eq(t, outcomes(must[[]Restored](t)(Restore(b, nil))), "")
	_, err := Restore(b, []string{"fix-auth"})
	code(t, err, "E004")
}

func TestRestoreChecksEveryNameBeforeRestoringAny(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	crash(t, b, "fix-auth")
	must[*model.Task](t)(b.Store.Create("other", model.NewDict(), "# other\n"))
	_, err := Restore(b, []string{"fix-auth", "other"})
	code(t, err, "E004")
	eq(t, f.session("f0001").Get("state"), any("stopped"))
	_, err = Restore(b, []string{"fix-auth", "nope"})
	code(t, err, "E001")
}

func TestRestoreStartsANewSessionWhenTheHarnessCantResume(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	f.patch.noResume = true
	started(t, b)
	crash(t, b, "fix-auth")
	eq(t, outcomes(must[[]Restored](t)(Restore(b, nil))), "fix-auth:restored ")
	eq(t, ids(find(t, b, "fix-auth")), "f0001 f0002")
	eq(t, len(strs(f.session("f0002").Get("prompts"))), 1)
	eq(t, f.stderr.String(), "barn: warning: E010 fake can't resume this session\n")
}

func TestRestoreSkipsASessionItCantCheck(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	f.patch.noStatus = true
	started(t, b)
	crash(t, b, "fix-auth")
	eq(t, outcomes(must[[]Restored](t)(Restore(b, nil))), "")
	results := must[[]Restored](t)(Restore(b, []string{"fix-auth"}))
	eq(t, outcomes(results), "fix-auth:unknown ")
	code(t, results[0].Err, "E010")
	f.patch.noStatus = false
	f.patch.running = func(model.SessionRef) (bool, error) { return false, errors.New("list failed") }
	results = must[[]Restored](t)(Restore(b, nil))
	eq(t, outcomes(results), "fix-auth:unknown ")
	eq(t, results[0].Err.Error(), "list failed")
	eq(t, f.session("f0001").Get("state"), any("stopped"))
}

func TestRestoreGoesOnAfterAFailure(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	must[*model.Task](t)(b.Store.Create("other", model.NewDict(), "# other\n"))
	must[*model.Task](t)(Start(b, "other", "", "", nil, false))
	crash(t, b, "fix-auth")
	crash(t, b, "other")
	real := fake.New(nil, nil, "").(*fake.FakeHarness)
	f.patch.resume = func(ref model.SessionRef, spec model.LaunchSpec) (model.SessionRef, error) {
		if ref.ID == "f0001" {
			return model.SessionRef{}, errs.New("E014", "fake:work", "refused")
		}
		return real.Resume(ref, spec)
	}
	results := must[[]Restored](t)(Restore(b, nil))
	eq(t, outcomes(results), "fix-auth:failed other:restored ")
	code(t, results[0].Err, "E014")
	eq(t, f.session("f0002").Get("state"), any("running"))
}

func TestRestoreRunsSetupWhenTheFolderIsGone(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	crash(t, b, "fix-auth")
	task := find(t, b, "fix-auth")
	task.State.Folder = filepath.Join(f.tmp, "gone")
	if err := b.Store.SaveState(task); err != nil {
		t.Fatal(err)
	}
	must[[]Restored](t)(Restore(b, []string{"fix-auth"}))
	task = find(t, b, "fix-auth")
	eq(t, task.State.Folder, task.Path)
	eq(t, f.session("f0001").Get("folder"), any(task.Path))
}

// A command that changes a task while restore works on an earlier one wins: restore reads each task again
// before it acts, so it doesn't resume an old session beside the new one or write over what was saved.
func TestRestoreRereadsEachTaskBeforeItActs(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	must[*model.Task](t)(b.Store.Create("other", model.NewDict(), "# other\n"))
	must[*model.Task](t)(Start(b, "other", "", "", nil, false))
	crash(t, b, "fix-auth")
	crash(t, b, "other")
	elsewhere := f.barn("", nil)
	real := fake.New(nil, nil, "").(*fake.FakeHarness)
	switched := false
	f.patch.running = func(ref model.SessionRef) (bool, error) {
		if !switched {
			switched = true
			must[*model.Task](t)(Switch(elsewhere, "other", "fake:other", false, nil))
		}
		running, err := real.Running(ref)
		return err == nil && running[0], err
	}
	eq(t, outcomes(must[[]Restored](t)(Restore(b, nil))), "fix-auth:restored other:running ")
	other := find(t, b, "other")
	eq(t, ids(other), "f0002 f0003")
	eq(t, other.State.On, "fake:other")
	eq(t, f.session("f0002").Get("state"), any("stopped"))
}

// Without names, a task on a harness that can't tell whether a session runs is left out before anything else
// about it is checked, such as an account that's gone from the config.
func TestRestoreLeavesOutAHarnessThatCantTellBeforeOtherChecks(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	task := must[*model.Task](t)(b.Store.SetStatus(find(t, b, "fix-auth"), model.InProgress))
	task.State.Sessions = []model.SessionRef{{Harness: "codex", Account: "gone", ID: "0199a213-81c0-7800-8aa1-bbab2a035a53", Extra: model.NewDict()}}
	if err := b.Store.SaveState(task); err != nil {
		t.Fatal(err)
	}
	eq(t, outcomes(must[[]Restored](t)(Restore(b, nil))), "")
}
