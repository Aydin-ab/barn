package lifecycle

import (
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// barn restart stops the task's session and resumes it in place with the continue_message, then opens it.
func TestRestartStopsTheSessionAndResumesItInPlace(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	task := must[*model.Task](t)(Restart(b, "fix-auth", true, nil))
	eq(t, task.Status, model.InProgress)
	eq(t, ids(task), "f0001")
	eq(t, endeds(find(t, b, "fix-auth")), "f0001:None")
	s := f.session("f0001")
	eq(t, s.Get("state"), any("running"))
	prompts := strs(s.Get("prompts"))
	eq(t, prompts[len(prompts)-1], "Do the task in TASK.md at "+task.Path+". Continue where the last session stopped.")
	e := lastEvent(t, b)
	eq(t, e.Kind+" "+e.Task+" "+e.Account, "task.restarted fix-auth fake:work")
	eq(t, e.Data.Get("session_id"), any("f0001"))
	eq(t, e.Data.Get("previous_session_id"), any("f0001"))
	eq(t, e.Data.Get("path"), any(task.Path))
	sameExecs(t, b, attachArgv("f0001"))
	eq(t, f.stderr.String(), "")
}

func TestRestartNeedsATaskInProgress(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	_, err := Restart(b, "fix-auth", false, nil)
	code(t, err, "E004")
}

// Without a way to stop the session there is nothing to restart: barn restart refuses and changes nothing.
func TestRestartRefusesWhenTheHarnessCantStop(t *testing.T) {
	f := newFixture(t)
	f.patch.noStop = true
	b := f.make("", nil)
	started(t, b)
	_, err := Restart(b, "fix-auth", false, nil)
	eq(t, code(t, err, "E010").Message, "fake can't stop this session")
	eq(t, f.session("f0001").Get("state"), any("running"))
	eq(t, lastEvent(t, b).Kind, "task.started")
}

// check_launch runs before the stop, with $BARN_COMMAND set to restart, so a refusal leaves the session running.
func TestRestartRefusedByCheckLaunchLeavesTheSessionRunning(t *testing.T) {
	f := newFixture(t)
	b := f.make("[steps]\ncheck_launch = { shell = \"busy\" }\n",
		map[string][]run.Completed{sh("busy"): append(ok(""), fails(1, "no restarts\n")...)})
	started(t, b)
	_, err := Restart(b, "fix-auth", false, nil)
	eq(t, strings.Contains(code(t, err, "E009").Message, "no restarts"), true)
	eq(t, f.session("f0001").Get("state"), any("running"))
	calls := b.Runner.(*run.ScriptedRunner).Calls
	eq(t, *calls[len(calls)-1].Env["BARN_COMMAND"], "restart")
}

// A resume that fails after the stop records the session as stopped, so barn restore can bring it back.
func TestRestartRecordsTheStoppedSessionWhenTheResumeFails(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	f.patch.resume = func(model.SessionRef, model.LaunchSpec) (model.SessionRef, error) {
		return model.SessionRef{}, errs.New("E014", "fake:work", "full")
	}
	_, err := Restart(b, "fix-auth", false, nil)
	code(t, err, "E014")
	task := find(t, b, "fix-auth")
	eq(t, task.Status, model.InProgress)
	eq(t, endeds(task), "f0001:stopped")
}
