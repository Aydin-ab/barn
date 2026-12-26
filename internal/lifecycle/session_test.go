package lifecycle

import (
	"testing"

	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

func TestReopenedCarriesTheResumedSession(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	task := must[*model.Task](t)(Reopen(b, "fix-auth", false, false, nil))
	eq(t, lastKind(t, b), event("task.reopened", "fix-auth", "fake:work", "path", task.Path, "session_id", "f0001"))
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	task = must[*model.Task](t)(Reopen(b, "fix-auth", true, false, nil))
	eq(t, lastKind(t, b), event("task.reopened", "fix-auth", "fake:work", "path", task.Path, "session_id", "f0002"))
}

func TestSwitchedWithoutASessionHasNoPreviousSession(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	move(t, b, "fix-auth", model.InProgress)
	task := must[*model.Task](t)(Switch(b, "fix-auth", "fake:other", false, nil))
	eq(t, lastKind(t, b), event("task.switched", "fix-auth", "fake:other",
		"from", nil, "to", "fake:other", "session_id", "f0001", "previous_session_id", nil, "path", task.Path))
}

func TestRemovedCarriesTheLastSession(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	task := must[*model.Task](t)(Remove(b, "fix-auth"))
	eq(t, lastKind(t, b), event("task.removed", "fix-auth", "", "path", task.Path, "session_id", "f0001", "work_dir", task.Path))
}

// Each step's BARN_SESSION: none before start launches, the new one for open, the current one for finish, and
// the one being left for a switch's handoff.
func TestStepsGetTheSession(t *testing.T) {
	f := newFixture(t)
	toml := "[steps]\nprompt = { shell = 'say' }\nopen = { shell = 'open' }\nhandoff = { shell = 'hand' }\nfinish = { shell = 'check' }\n"
	b := f.make(toml, map[string][]run.Completed{"sh": ok("")})
	must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, true))
	must[*model.Task](t)(Switch(b, "fix-auth", "fake:other", true, nil))
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	got := []string{}
	for _, c := range calls(b) {
		got = append(got, c.Argv[len(c.Argv)-1]+" "+*c.Env["BARN_SESSION"])
	}
	eqList(t, got, []string{"say ", "open f0001", "hand f0001", "open f0002", "check f0002"})
	eq(t, f.stderr.String(), "")
}

func TestReopenHandoffGetsTheSessionItResumes(t *testing.T) {
	f := newFixture(t)
	b := f.make("[steps]\nhandoff = { shell = \"hand\" }\n", map[string][]run.Completed{"sh": ok("")})
	started(t, b)
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	must[*model.Task](t)(Reopen(b, "fix-auth", false, false, nil))
	eq(t, *calls(b)[0].Env["BARN_SESSION"], "f0001")
}

// The open step's prompt handler gets $BARN_ATTACH filled in.
func TestOpenPromptGetsAttach(t *testing.T) {
	f := newFixture(t)
	b := f.make("[steps]\nopen = { prompt = \"run $BARN_ATTACH for $BARN_SESSION\", account = \"fake:other\" }\n", nil)
	must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, true))
	prompts := strs(f.session("f0002").Get("prompts"))
	eq(t, prompts[0], "run "+shlexJoin(attachArgv("f0001"))+" for f0001")
}

// A prompt handler's session, on the task's session or a copy of it, isn't recorded as the task's.
func TestAPromptHandlerLeavesTheTasksSessionAsItIs(t *testing.T) {
	for session, want := range map[string]string{"task": "f0001", "fork": "f0002"} {
		t.Run(session, func(t *testing.T) {
			f := newFixture(t)
			b := f.make("[events]\n\"task.finished\" = { prompt = \"Sum up.\", session = \""+session+"\" }\n", nil)
			must[*model.Task](t)(Start(b, "fix-auth", "fake:other", "", nil, false))
			must[*model.Task](t)(Finish(b, "fix-auth", false, false))
			eq(t, f.stderr.String(), "")
			prompts := strs(f.session(want).Get("prompts"))
			eq(t, prompts[len(prompts)-1], "Sum up.")
			eq(t, f.session(want).Get("account"), any("other"))
			task := find(t, b, "fix-auth")
			eq(t, ids(task), "f0001")
			eq(t, task.State.Current().Ended, "stopped")
			if session == "fork" {
				eq(t, f.session("f0001").Get("state"), any("stopped"))
			}
		})
	}
}

func TestAPromptHandlerRunsOnTheTasksAccount(t *testing.T) {
	f := newFixture(t)
	b := f.make("[events]\n\"task.started\" = { prompt = \"look\" }\n\"task.switched\" = { prompt = \"look\" }\n", nil)
	must[*model.Task](t)(Start(b, "fix-auth", "fake:other", "", nil, false))
	eq(t, f.session("f0002").Get("account"), any("other"))
	must[*model.Task](t)(Switch(b, "fix-auth", "fake:work", false, nil))
	eq(t, f.session("f0004").Get("account"), any("work"))
}
