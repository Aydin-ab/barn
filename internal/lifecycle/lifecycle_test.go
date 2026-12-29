package lifecycle

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

func TestStartPlain(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	task := must[*model.Task](t)(Start(b, "fix", "", "", nil, true))
	path := filepath.Join(b.Store.Root, "fix-auth")
	eq(t, task.Status, model.InProgress)
	eq(t, task.Path, path)
	eq(t, task.State.On, "fake:work")
	eq(t, task.State.Folder, path)
	eq(t, task.State.StartedAt.Equal(now), true)
	eq(t, task.State.FinishedAt.IsZero(), true)
	eq(t, ids(task), "f0001")
	saved := find(t, b, "fix-auth").State
	eq(t, saved.On, "fake:work")
	eq(t, saved.Sessions[0].ID, "f0001")
	s := f.session("f0001")
	eqList(t, strs(s.Get("prompts")), []string{"Do the task in TASK.md at " + path + "."})
	eq(t, s.Get("folder"), any(path))
	eq(t, s.Get("name"), any("fix-auth"))
	eqList(t, strs(s.Get("args")), []string{})
	eqList(t, kinds(t, b), []string{
		event("task.started", "fix-auth", "fake:work", "work_dir", path, "session_id", "f0001", "path", path),
	})
	sameExecs(t, b, attachArgv("f0001"))
}

func TestStartWithOnInNoOpenAndArgs(t *testing.T) {
	f := newFixture(t)
	b := f.make("[harness.fake]\nargs = [\"--model\", \"x\"]\n[harness.codex]\nargs = [\"--never\"]\n", nil)
	work := filepath.Join(f.tmp, "work")
	os.Mkdir(work, 0o755)
	task := must[*model.Task](t)(Start(b, "fix-auth", "fake:other", work, []string{"--c"}, false))
	eq(t, task.State.On, "fake:other")
	eq(t, task.State.Folder, work)
	s := f.session("f0001")
	eq(t, s.Get("account"), any("other"))
	eq(t, s.Get("folder"), any(work))
	eqList(t, strs(s.Get("args")), []string{"--model", "x", "--c"})
	sameExecs(t, b)
}

func TestLaunchRefusalChangesNothing(t *testing.T) {
	f := newFixture(t)
	b := f.make("[steps]\ncheck_launch = { shell = \"busy\" }\n", map[string][]run.Completed{sh("busy"): fails(1, "too many running\n")})
	_, err := Start(b, "fix-auth", "", "", nil, true)
	e := code(t, err, "E009")
	eq(t, strings.Contains(e.Message, "too many running"), true)
	eq(t, find(t, b, "fix-auth").Status, model.Todo)
	eqList(t, kinds(t, b), []string{})
}

func TestChooseHandlerAndStepEvents(t *testing.T) {
	f := newFixture(t)
	b := f.make("[steps]\nchoose_account = { shell = \"pick\" }\nsetup_folder = { shell = \"where\" }\nstart_message = { shell = \"say\" }\n", map[string][]run.Completed{
		sh("pick"): ok("fake:other\n"), sh("where"): ok(""), sh("say"): ok("Go.\n"),
	})
	task := must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false))
	eq(t, task.State.On, "fake:other")
	eqList(t, strs(f.session("f0001").Get("prompts")), []string{"Go."})
	stdin := map[string]*model.Dict{}
	for _, c := range calls(b) {
		d, err := model.LoadsDict(*c.Stdin)
		if err != nil {
			t.Fatal(err)
		}
		stdin[c.Argv[2]] = d
	}
	todo := filepath.Join(b.Store.Root, "fix-auth")
	moved := task.Path
	choose := stdin["pick"]
	eq(t, choose.Get("kind"), any("step.choose_account"))
	eq(t, choose.Get("account"), nil)
	eq(t, model.Dumps(choose.Get("data")), model.Dumps(model.NewDict("path", todo, "session_id", nil)))
	setupEvent := stdin["where"]
	eq(t, setupEvent.Get("kind"), any("step.setup_folder"))
	eq(t, setupEvent.Get("account"), any("fake:other"))
	eq(t, model.Dumps(setupEvent.Get("data")), model.Dumps(model.NewDict("path", moved, "session_id", nil)))
	eq(t, model.Dumps(stdin["say"].Get("data")), model.Dumps(model.NewDict("path", moved, "work_dir", moved, "session_id", nil)))
	eqList(t, kindsOnly(t, b), []string{"task.started"})
}

func TestChooseWithoutAnAnswerUsesDefaultOn(t *testing.T) {
	f := newFixture(t)
	b := f.make("[steps]\nchoose_account = { shell = \"true\" }\n", map[string][]run.Completed{sh("true"): ok("")})
	eq(t, must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false)).State.On, "fake:work")
}

func TestNoAccountToChoose(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	b.Config.DefaultOn = ""
	_, err := Start(b, "fix-auth", "", "", nil, true)
	e := code(t, err, "E007")
	eq(t, strings.Contains(e.Message, "pass --account or set default_account"), true)
	_, err = Start(b, "fix-auth", "fake:nobody", "", nil, true)
	code(t, err, "E007")
	eq(t, find(t, b, "fix-auth").Status, model.Todo)
}

func TestSetupHandlerPrintsAFolder(t *testing.T) {
	f := newFixture(t)
	work := filepath.Join(f.tmp, "wt")
	os.Mkdir(work, 0o755)
	b := f.make("[steps]\nsetup_folder = { shell = \"mk\" }\n", map[string][]run.Completed{sh("mk"): ok(work + "\n")})
	eq(t, must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false)).State.Folder, work)
	eq(t, f.session("f0001").Get("folder"), any(work))
}

func TestSetupRelativeAnswerIsInsideTheTaskFolder(t *testing.T) {
	f := newFixture(t)
	b := f.make("[steps]\nsetup_folder = { shell = \"mk\" }\n", map[string][]run.Completed{sh("mk"): ok("work\n")})
	if err := os.Mkdir(filepath.Join(b.Store.Root, "fix-auth", "work"), 0o755); err != nil {
		t.Fatal(err)
	}
	task := must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false))
	eq(t, task.State.Folder, filepath.Join(task.Path, "work"))
}

func TestWorkDirKeyIsTheSetupDefault(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	work := filepath.Join(f.tmp, "repo")
	os.Mkdir(work, 0o755)
	text := "---\ntype: coding\ncreated: 2026-12-18\nwork_dir: " + work + "\n---\n"
	if err := os.WriteFile(filepath.Join(b.Store.Root, "fix-auth", "TASK.md"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	eq(t, must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false)).State.Folder, work)
}

func TestMissingFolderRollsBack(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	_, err := Start(b, "fix-auth", "", filepath.Join(f.tmp, "nope"), nil, true)
	e := code(t, err, "E009")
	eq(t, strings.Contains(e.Message, "setup_folder"), true)
	eq(t, find(t, b, "fix-auth").Status, model.Todo)
}

func TestLaunchFailureRollsBackToTodo(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	f.patch.launch = func(model.LaunchSpec) (model.SessionRef, error) {
		return model.SessionRef{}, errs.New("E014", "fake:work", "no room")
	}
	_, err := Start(b, "fix-auth", "", "", nil, true)
	code(t, err, "E014")
	task := find(t, b, "fix-auth")
	eq(t, task.Status, model.Todo)
	eq(t, len(task.State.Sessions), 0)
	eqList(t, kinds(t, b), []string{})
	sameExecs(t, b)
}

func TestFailingAgentRollsBack(t *testing.T) {
	f := newFixture(t)
	b := f.make("[steps]\nstart_message = { shell = \"bad\" }\n", map[string][]run.Completed{sh("bad"): fails(2, "oops\n")})
	_, err := Start(b, "fix-auth", "", "", nil, true)
	code(t, err, "E009")
	eq(t, find(t, b, "fix-auth").Status, model.Todo)
}

func TestProbeProblemsMoveNothing(t *testing.T) {
	for _, c := range []struct{ toml, problem string }{
		{"[harness.fake]\nsigned_out = [\"work\"]\n", "not signed in"},
		{"[harness.fake]\ninstalled = false\n", "not installed"},
	} {
		t.Run(c.problem, func(t *testing.T) {
			f := newFixture(t)
			b := f.make(c.toml, nil)
			_, err := Start(b, "fix-auth", "", "", nil, true)
			e := code(t, err, "E008")
			eq(t, e.Message, "fake:work: "+c.problem)
			eq(t, find(t, b, "fix-auth").Status, model.Todo)
			eq(t, f.sessionsExist(), false)
		})
	}
}

func TestOpenHandlerGetsTheAttachLine(t *testing.T) {
	f := newFixture(t)
	b := f.make("[steps]\nopen_session = { shell = 'tmux new-window \"$BARN_ATTACH\"' }\n", map[string][]run.Completed{"/bin/sh -c": {{}}})
	task := must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, true))
	line := shlexJoin(attachArgv("f0001"))
	all := calls(b)
	call := all[len(all)-1]
	eqList(t, call.Argv, []string{"/bin/sh", "-c", `tmux new-window "$BARN_ATTACH"`})
	eq(t, *call.Env["BARN_ATTACH"], line)
	eq(t, call.Exec, false)
	ev, err := model.LoadsDict(*call.Stdin)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, ev.Get("kind"), any("step.open_session"))
	eq(t, model.Dumps(ev.Get("data")), model.Dumps(model.NewDict("path", task.Path, "work_dir", task.Path, "attach", line, "session_id", "f0001")))
	sameExecs(t, b)
}

func TestAttach(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false))
	b.Runner.(*run.ScriptedRunner).Script["python3 -c"] = []run.Completed{{Returncode: 3}}
	eq(t, must[int](t)(Attach(b, "fix", "")), 3)
	sameExecs(t, b, attachArgv("f0001"))
}

func TestAttachWithoutASession(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	_, err := Attach(b, "fix-auth", "")
	code(t, err, "E013")
}

func started(t *testing.T, b *app.Barn) {
	t.Helper()
	must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false))
	clock.Set(now.Add(time.Hour))
}

func TestFinish(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	task := must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	eq(t, task.Status, model.Done)
	eq(t, task.State.FinishedAt.Equal(now.Add(time.Hour)), true)
	eq(t, find(t, b, "fix-auth").State.FinishedAt.Equal(now.Add(time.Hour)), true)
	eq(t, strings.Join(strings.Fields(lastKind(t, b))[:3], " "), "task.finished fix-auth fake:work")
}

func TestFinishStopsTheSession(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	task := must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	eq(t, f.session("f0001").Get("state"), any("stopped"))
	eq(t, endeds(task), "f0001:stopped")
	eq(t, endeds(find(t, b, "fix-auth")), "f0001:stopped")
	eq(t, lastKind(t, b), event("task.finished", "fix-auth", "fake:work", "path", task.Path, "stopped", true, "session_id", "f0001", "work_dir", task.Path))
	eq(t, f.stderr.String(), "")
}

func TestFinishKeepSession(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	task := must[*model.Task](t)(Finish(b, "fix-auth", false, true))
	eq(t, task.Status, model.Done)
	eq(t, f.session("f0001").Get("state"), any("running"))
	eq(t, endeds(find(t, b, "fix-auth")), "f0001:None")
	eq(t, lastKind(t, b), event("task.finished", "fix-auth", "fake:work", "path", task.Path, "stopped", false, "session_id", "f0001", "work_dir", task.Path))
}

func TestFinishAdapterWithoutStop(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	f.patch.noStop = true
	task := must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	eq(t, task.Status, model.Done)
	eq(t, f.session("f0001").Get("state"), any("running"))
	eq(t, endeds(task), "f0001:None")
	eq(t, strings.Contains(lastKind(t, b), `"stopped": false, "session_id": "f0001", "work_dir": `), true)
	eq(t, f.stderr.String(), "barn: warning: E010 fake can't stop this session\n")
}

func TestFinishStopFailureWarnsAndFinishes(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	f.patch.stop = func(model.SessionRef) error { return errs.New("E008", "fake:work", "not signed in") }
	task := must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	eq(t, task.Status, model.Done)
	eq(t, endeds(task), "f0001:None")
	eq(t, f.stderr.String(), "barn: warning: session f0001 on fake:work is still running: fake:work: not signed in\n")
	eq(t, strings.Contains(lastKind(t, b), `"stopped": false, "session_id": "f0001", "work_dir": `), true)
}

func TestFinishWithoutASession(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	move(t, b, "fix-auth", model.InProgress)
	task := must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	eq(t, task.Status, model.Done)
	eq(t, lastKind(t, b), event("task.finished", "fix-auth", "", "path", task.Path, "stopped", false, "session_id", nil, "work_dir", nil))
}

func TestFinishStopsAfterTheFinishStep(t *testing.T) {
	f := newFixture(t)
	b := f.make("[steps]\ncheck_finish = { shell = \"check\" }\n", map[string][]run.Completed{sh("check"): fails(1, "tests fail\n")})
	started(t, b)
	_, err := Finish(b, "fix-auth", false, false)
	if err == nil {
		t.Fatal("finish passed")
	}
	eq(t, f.session("f0001").Get("state"), any("running"))
}

func TestReopenAfterFinishResumesTheStoppedSession(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	task := must[*model.Task](t)(Reopen(b, "fix-auth", false, false, nil))
	eq(t, endeds(task), "f0001:None")
	s := f.session("f0001")
	eq(t, s.Get("state"), any("running"))
	prompts := strs(s.Get("prompts"))
	eq(t, prompts[len(prompts)-1], "Do the task in TASK.md at "+task.Path+". Continue where the last session stopped.")
}

func TestFailingFinishStep(t *testing.T) {
	f := newFixture(t)
	b := f.make("[steps]\ncheck_finish = { shell = \"check\" }\n", map[string][]run.Completed{sh("check"): fails(1, "tests fail\n")})
	started(t, b)
	_, err := Finish(b, "fix-auth", false, false)
	code(t, err, "E009")
	eq(t, find(t, b, "fix-auth").Status, model.InProgress)
	task := must[*model.Task](t)(Finish(b, "fix-auth", true, false))
	eq(t, task.Status, model.Done)
	eq(t, strings.Contains(f.stderr.String(), "warning"), true)
	eqList(t, kindsOnly(t, b), []string{"task.started", "task.finished"})
}

func TestReopenResumes(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	h := must[any](t)(func() (any, error) { return b.Harness("fake") }())
	if err := h.(*patchedFake).Stop(*find(t, b, "fix-auth").State.Current()); err != nil {
		t.Fatal(err)
	}
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	task := must[*model.Task](t)(Reopen(b, "fix-auth", false, false, nil))
	eq(t, task.Status, model.InProgress)
	eq(t, ids(task), "f0001")
	eq(t, task.State.StartedAt.Equal(now.Add(time.Hour)), true)
	eq(t, task.State.FinishedAt.IsZero(), true)
	s := f.session("f0001")
	prompts := strs(s.Get("prompts"))
	eq(t, prompts[len(prompts)-1], "Do the task in TASK.md at "+task.Path+". Continue where the last session stopped.")
	eq(t, s.Get("folder"), any(task.Path))
	eq(t, s.Get("state"), any("running"))
	eq(t, strings.Join(strings.Fields(lastKind(t, b))[:3], " "), "task.reopened fix-auth fake:work")
	sameExecs(t, b)
}

// Reopening a task whose session was kept running sends the handoff into that session, never into a copy.
func TestReopenSendsTheHandoffToASessionKeptRunning(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	must[*model.Task](t)(Finish(b, "fix-auth", false, true))
	task := must[*model.Task](t)(Reopen(b, "fix-auth", false, true, nil))
	eq(t, ids(task), "f0001")
	eq(t, task.Status, model.InProgress)
	messages := strs(f.session("f0001").Get("messages"))
	eq(t, messages[len(messages)-1], "Do the task in TASK.md at "+task.Path+". Continue where the last session stopped.")
	sameExecs(t, b, attachArgv("f0001"))
}

// reopen --fresh stops a session kept running at finish before it launches the new one, as switch does, so two
// agents never work in the task's folder at once.
func TestReopenFreshStopsASessionKeptRunning(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	must[*model.Task](t)(Finish(b, "fix-auth", false, true))
	task := must[*model.Task](t)(Reopen(b, "fix-auth", true, false, nil))
	eq(t, ids(task), "f0001 f0002")
	eq(t, f.session("f0001").Get("state"), any("stopped"))
	eq(t, endeds(find(t, b, "fix-auth")), "f0001:stopped f0002:None")
	eq(t, f.stderr.String(), "")
}

// A harness that can't take a message mid-run, like Codex or Grok Build, makes reopen refuse while the kept session
// still runs. The refusal says what to do, and the task stays done.
func TestReopenSaysWhatToDoWhenTheKeptSessionCantTakeAMessage(t *testing.T) {
	f := newFixture(t)
	f.patch.noSend = true
	b := f.make("", nil)
	started(t, b)
	must[*model.Task](t)(Finish(b, "fix-auth", false, true))
	_, err := Reopen(b, "fix-auth", false, false, nil)
	if err == nil || err.Error() != "E010 fake can't send a prompt to a session that's still running: try again once its turn ends, or add --fresh" {
		t.Fatalf("got %v", err)
	}
	eq(t, find(t, b, "fix-auth").Status, model.Done)
	eq(t, f.session("f0001").Get("state"), any("running"))
}

func TestReopenFreshLaunches(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	task := must[*model.Task](t)(Reopen(b, "fix-auth", true, false, nil))
	eq(t, ids(task), "f0001 f0002")
	eq(t, len(strs(f.session("f0002").Get("prompts"))), 1)
}

func TestReopenFallsBackToLaunchOnE010(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	f.patch.resume = func(model.SessionRef, model.LaunchSpec) (model.SessionRef, error) {
		return model.SessionRef{}, errs.New("E010", "fake", "resume")
	}
	started(t, b)
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	task := must[*model.Task](t)(Reopen(b, "fix-auth", false, false, nil))
	eq(t, ids(task), "f0001 f0002")
	eq(t, f.stderr.String(), "barn: warning: E010 fake can't resume\n")
}

// Reopen without --fresh on an adapter that declares no resume warns E010 and launches anew.
func TestReopenAdapterWithoutResumeWarnsE010(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	f.patch.noResume = true
	task := must[*model.Task](t)(Reopen(b, "fix-auth", false, false, nil))
	eq(t, task.Status, model.InProgress)
	eq(t, ids(task), "f0001 f0002")
	eq(t, f.stderr.String(), "barn: warning: E010 fake can't resume this session\n")
}

// --fresh asks for a new session, so a missing resume isn't worth a warning.
func TestReopenFreshAdapterWithoutResumeIsQuiet(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	f.patch.noResume = true
	task := must[*model.Task](t)(Reopen(b, "fix-auth", true, false, nil))
	eq(t, ids(task), "f0001 f0002")
	eq(t, f.stderr.String(), "")
}

func TestReopenFailureMovesBackToDone(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	f.patch.resume = func(model.SessionRef, model.LaunchSpec) (model.SessionRef, error) {
		return model.SessionRef{}, errs.New("E014", "fake:work", "gone")
	}
	started(t, b)
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	if _, err := Reopen(b, "fix-auth", false, true, nil); err == nil {
		t.Fatal("reopen passed")
	}
	task := find(t, b, "fix-auth")
	eq(t, task.Status, model.Done)
	eq(t, ids(task), "f0001")
	eq(t, strings.Fields(lastKind(t, b))[0], "task.finished")
}

func TestReopenWithoutASessionChooses(t *testing.T) {
	f := newFixture(t)
	b := f.make("[steps]\nchoose_account = { shell = \"pick\" }\ncontinue_message = { shell = \"hand\" }\n", map[string][]run.Completed{
		sh("pick"): ok("fake:other"), sh("hand"): ok("Again."),
	})
	move(t, b, "fix-auth", model.Done)
	task := must[*model.Task](t)(Reopen(b, "fix-auth", false, false, nil))
	eq(t, task.State.On, "fake:other")
	eqList(t, strs(f.session("f0001").Get("prompts")), []string{"Again."})
}

func TestReset(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	task := must[*model.Task](t)(Reset(b, "fix-auth", false))
	eq(t, task.Status, model.Todo)
	saved := find(t, b, "fix-auth").State
	eq(t, saved.On, "")
	eq(t, saved.Folder, "")
	eq(t, saved.StartedAt.IsZero(), true)
	eq(t, ids(find(t, b, "fix-auth")), "f0001")
	eq(t, strings.Join(strings.Fields(lastKind(t, b))[:3], " "), "task.reset fix-auth fake:work")
}

func TestResetStopsTheSession(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	task := must[*model.Task](t)(Reset(b, "fix-auth", false))
	eq(t, f.session("f0001").Get("state"), any("stopped"))
	eq(t, endeds(task), "f0001:stopped")
	eq(t, endeds(find(t, b, "fix-auth")), "f0001:stopped")
	eq(t, lastKind(t, b), event("task.reset", "fix-auth", "fake:work", "path", task.Path, "stopped", true, "session_id", "f0001", "work_dir", task.Path))
	eq(t, f.stderr.String(), "")
}

func TestResetKeepSession(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	task := must[*model.Task](t)(Reset(b, "fix-auth", true))
	eq(t, task.Status, model.Todo)
	eq(t, f.session("f0001").Get("state"), any("running"))
	eq(t, endeds(find(t, b, "fix-auth")), "f0001:None")
	eq(t, lastKind(t, b), event("task.reset", "fix-auth", "fake:work", "path", task.Path, "stopped", false, "session_id", "f0001", "work_dir", task.Path))
}

func TestResetAdapterWithoutStop(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	f.patch.noStop = true
	task := must[*model.Task](t)(Reset(b, "fix-auth", false))
	eq(t, task.Status, model.Todo)
	eq(t, f.session("f0001").Get("state"), any("running"))
	eq(t, endeds(task), "f0001:None")
	eq(t, lastKind(t, b), event("task.reset", "fix-auth", "fake:work", "path", task.Path, "stopped", false, "session_id", "f0001", "work_dir", task.Path))
	eq(t, f.stderr.String(), "barn: warning: E010 fake can't stop this session\n")
}

func TestResetStopFailureWarnsAndResets(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	f.patch.stop = func(model.SessionRef) error { return errs.New("E008", "fake:work", "not signed in") }
	task := must[*model.Task](t)(Reset(b, "fix-auth", false))
	eq(t, task.Status, model.Todo)
	eq(t, endeds(task), "f0001:None")
	eq(t, f.stderr.String(), "barn: warning: session f0001 on fake:work is still running: fake:work: not signed in\n")
	eq(t, lastKind(t, b), event("task.reset", "fix-auth", "fake:work", "path", task.Path, "stopped", false, "session_id", "f0001", "work_dir", task.Path))
}

func TestResetStopErrorKeepsTheTaskInProgress(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	f.patch.stop = func(model.SessionRef) error { return errs.New("E014", "fake:work", "full") }
	_, err := Reset(b, "fix-auth", false)
	code(t, err, "E014")
	task := find(t, b, "fix-auth")
	eq(t, task.Status, model.InProgress)
	eq(t, task.State.On, "fake:work")
	eq(t, endeds(task), "f0001:None")
	eqList(t, kindsOnly(t, b), []string{"task.started"})
}

func TestResetWithoutASession(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	move(t, b, "fix-auth", model.InProgress)
	task := must[*model.Task](t)(Reset(b, "fix-auth", false))
	eq(t, task.Status, model.Todo)
	eq(t, lastKind(t, b), event("task.reset", "fix-auth", "", "path", task.Path, "stopped", false, "session_id", nil, "work_dir", nil))
}

func TestResetThenStartAgain(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	must[*model.Task](t)(Reset(b, "fix-auth", false))
	task := must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false))
	eq(t, ids(task), "f0001 f0002")
}

func TestWrongStatusIsE004(t *testing.T) {
	start := func(b *app.Barn) error { _, err := Start(b, "fix-auth", "", "", nil, true); return err }
	finish := func(b *app.Barn) error { _, err := Finish(b, "fix-auth", false, false); return err }
	reopen := func(b *app.Barn) error { _, err := Reopen(b, "fix-auth", false, true, nil); return err }
	reset := func(b *app.Barn) error { _, err := Reset(b, "fix-auth", false); return err }
	for i, c := range []struct {
		status model.Status
		call   func(*app.Barn) error
		needs  string
	}{
		{model.InProgress, start, "to do"},
		{model.Done, start, "to do"},
		{model.Todo, finish, "in progress"},
		{model.Done, finish, "in progress"},
		{model.Todo, reopen, "done"},
		{model.InProgress, reopen, "done"},
		{model.Todo, reset, "in progress"},
		{model.Done, reset, "in progress"},
	} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			f := newFixture(t)
			b := f.make("", nil)
			if c.status != model.Todo {
				move(t, b, "fix-auth", c.status)
			}
			e := code(t, c.call(b), "E004")
			eq(t, e.Message, "fix-auth is "+c.status.Label()+", but this needs "+c.needs)
			eq(t, find(t, b, "fix-auth").Status, c.status)
			eqList(t, kinds(t, b), []string{})
		})
	}
}

func TestReopenPassesArgs(t *testing.T) {
	f := newFixture(t)
	b := f.make("[harness.fake]\nargs = [\"--model\", \"x\"]\n", nil)
	started(t, b)
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	must[*model.Task](t)(Reopen(b, "fix-auth", true, false, []string{"--c"}))
	eqList(t, strs(f.session("f0002").Get("args")), []string{"--model", "x", "--c"})
}

func TestReopenRunsSetupWhenTheFolderIsGone(t *testing.T) {
	f := newFixture(t)
	work := filepath.Join(f.tmp, "wt")
	os.Mkdir(work, 0o755)
	again := filepath.Join(f.tmp, "again")
	b := f.make("[steps]\nsetup_folder = { shell = \"mk\" }\n", map[string][]run.Completed{sh("mk"): ok(again + "\n")})
	must[*model.Task](t)(Start(b, "fix-auth", "", work, nil, false))
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	os.Remove(work)
	os.Mkdir(again, 0o755)
	task := must[*model.Task](t)(Reopen(b, "fix-auth", true, false, nil))
	eq(t, task.State.Folder, again)
	eq(t, f.session("f0002").Get("folder"), any(again))
	eq(t, find(t, b, "fix-auth").State.Folder, again)
}

func TestReopenSetupDefaultIsTheTaskFolder(t *testing.T) {
	f := newFixture(t)
	work := filepath.Join(f.tmp, "wt")
	os.Mkdir(work, 0o755)
	b := f.make("", nil)
	must[*model.Task](t)(Start(b, "fix-auth", "", work, nil, false))
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	os.Remove(work)
	task := must[*model.Task](t)(Reopen(b, "fix-auth", true, false, nil))
	eq(t, task.State.Folder, task.Path)
}

func TestShlexJoin(t *testing.T) {
	eq(t, shlexJoin([]string{"a", "", "b c", "it's", "x@y%+=:,./-_1"}), `a '' 'b c' 'it'"'"'s' x@y%+=:,./-_1`)
}

// New and Remove are tested through barn new and barn remove in the commands' tests. These check them directly.

func TestNewDefaultIntake(t *testing.T) {
	f := newFixture(t)
	b := f.barn("", nil)
	task := must[*model.Task](t)(New(b, "fix-auth", "Fix the login"))
	eq(t, task.Name, "fix-auth")
	text := string(must[[]byte](t)(os.ReadFile(filepath.Join(b.Store.Root, "fix-auth", "TASK.md"))))
	eq(t, text, "# fix-auth\n\nFix the login\n")
	if !task.State.CreatedAt.Equal(clock.Now()) {
		t.Fatal(task.State.CreatedAt)
	}
	eqList(t, kinds(t, b), []string{event("task.created", "fix-auth", "", "path", task.Path, "session_id", nil)})
	task = must[*model.Task](t)(New(b, "read-paper", ""))
	eq(t, task.Body, "# read-paper\n")
}

func TestNameFrom(t *testing.T) {
	for text, want := range map[string]string{
		"fix the typo in README":                                   "fix-the-typo-in-readme",
		"Don't break the café's e2e tests, please now":             "dont-break-the-cafes-e2e-tests",
		"Écrire les notes de version":                              "ecrire-les-notes-de-version",
		"Straße bauen, naïve façade":                               "strasse-bauen-naive-facade",
		"one two three four five six seven":                        "one-two-three-four-five-six",
		"internationalization localization globalization":          "internationalization-localization",
		"supercalifragilisticexpialidocious-and-even-longer-words": "supercalifragilisticexpialidocious-and-e",
		"Bad_Name":                             "badname",
		"re-run the --flaky-- tests - now -x-": "re-run-the-flaky-tests-now-x",
		"--- a -- b":                           "a-b",
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa-bbb": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"!! ?? ¿": "",
		"":        "",
	} {
		eq(t, NameFrom(text), want)
	}
}

// An intake handler names the task itself: text with no valid name is still E011.
func TestIntakeHandlerKeepsTheNameGiven(t *testing.T) {
	f := newFixture(t)
	b := f.barn("[steps]\nwrite_task = { shell = \"make-task\" }\n", nil)
	_, err := New(b, "fix the typo", "")
	code(t, err, "E011")
	eq(t, len(calls(b)), 0)
}

// With no intake handler, text with no valid name names the task; a taken name gets -2, -3.
func TestNewNamesATaskFromItsText(t *testing.T) {
	f := newFixture(t)
	b := f.barn("", nil)
	task := must[*model.Task](t)(New(b, "Fix the typo", "in README"))
	eq(t, task.Name, "fix-the-typo-in-readme")
	eq(t, task.Body, "# fix-the-typo-in-readme\n\nFix the typo in README\n")
	eqList(t, kinds(t, b), []string{event("task.created", "fix-the-typo-in-readme", "", "path", task.Path, "session_id", nil)})
	eq(t, must[*model.Task](t)(New(b, "fix the typo in README", "")).Name, "fix-the-typo-in-readme-2")
	eq(t, must[*model.Task](t)(New(b, "Fix the typo in README!", "")).Name, "fix-the-typo-in-readme-3")
	_, err := New(b, "fix-the-typo-in-readme", "")
	code(t, err, "E003")
	_, err = New(b, "?! ??", "")
	eq(t, strings.Contains(code(t, err, "E011").Message, "a task name is lowercase letters, digits and dashes"), true)
}

// A single token that isn't a valid name is E011, even with text after it.
func TestNewKeepsASingleBadTokenE011(t *testing.T) {
	f := newFixture(t)
	b := f.barn("", nil)
	for name, text := range map[string]string{"Bad_Name": "", "../x": "", "Fix_it": "the typo in README"} {
		_, err := New(b, name, text)
		code(t, err, "E011")
	}
	eq(t, len(kinds(t, b)), 0)
}

// A derived name with its -2, -3 suffix is at most 40 characters, without a dash before the suffix.
func TestDerivedNameWithSuffixIsAtMost40(t *testing.T) {
	f := newFixture(t)
	b := f.barn("", nil)
	text := "internationalization localization of the app"
	eq(t, must[*model.Task](t)(New(b, text, "")).Name, "internationalization-localization-of-the")
	eq(t, must[*model.Task](t)(New(b, text, "")).Name, "internationalization-localization-of-t-2")
	eq(t, must[*model.Task](t)(New(b, text, "")).Name, "internationalization-localization-of-t-3")
	long := "abcdefghijabcdefghijabcdefghijabcdefghijklm more"
	eq(t, must[*model.Task](t)(New(b, long, "")).Name, "abcdefghijabcdefghijabcdefghijabcdefghij")
	eq(t, must[*model.Task](t)(New(b, long, "")).Name, "abcdefghijabcdefghijabcdefghijabcdefgh-2")
	keep := "re-run the flaky tests"
	eq(t, must[*model.Task](t)(New(b, keep, "")).Name, "re-run-the-flaky-tests")
}

func TestNewWithAnIntakeHandler(t *testing.T) {
	f := newFixture(t)
	b := f.barn("[steps]\nwrite_task = { shell = \"make-task\" }\n", map[string][]run.Completed{sh("make-task"): ok("")})
	task, err := New(b, "later", "Some idea")
	if err != nil || task != nil {
		t.Fatal(task, err)
	}
	path := filepath.Join(b.Store.Root, "later")
	ev := must[*model.Dict](t)(model.LoadsDict(*calls(b)[0].Stdin))
	eq(t, ev.Get("kind"), any("step.write_task"))
	eq(t, ev.Get("task"), any("later"))
	eq(t, model.Dumps(ev.Get("data")), model.Dumps(model.NewDict("text", "Some idea", "path", path, "session_id", nil)))
	eq(t, isDir(path), true)
	eq(t, isDir(filepath.Join(path, "refs")), false)
	eq(t, isFile(filepath.Join(path, "TASK.md")), false)
	eqList(t, kinds(t, b), []string{})
}

func TestFailedIntakeSaysHowToClearIt(t *testing.T) {
	f := newFixture(t)
	b := f.barn("[steps]\nwrite_task = { shell = \"false\" }\n", map[string][]run.Completed{sh("false"): fails(1, "")})
	_, err := New(b, "later", "")
	e := code(t, err, "E009")
	eq(t, strings.HasPrefix(e.Message, "step write_task failed: "), true)
	eq(t, strings.HasSuffix(e.Message, "; barn remove later clears it"), true)
	eq(t, isDir(filepath.Join(b.Store.Root, "later")), true)
	if made := b.Store.Load(filepath.Join(b.Store.Root, "later")).State.CreatedAt; !made.Equal(clock.Now()) {
		t.Fatal(made)
	}
	eqList(t, kinds(t, b), []string{})
	must[*model.Task](t)(Remove(b, "later"))
	eq(t, isDir(filepath.Join(b.Store.Root, "later")), false)
}

func TestRmRefusals(t *testing.T) {
	f := newFixture(t)
	b := f.barn("", nil)
	day := model.Date{Year: 2026, Month: 12, Day: 18}
	for _, name := range []string{"base", "api"} {
		must[*model.Task](t)(b.Store.Create(name, model.NewDict("type", "coding", "created", day), ""))
	}
	must[*model.Task](t)(b.Store.Create("ui", model.NewDict("type", "coding", "depends_on", []any{"api", "base"}), ""))
	move(t, b, "api", model.InProgress)
	_, err := Remove(b, "api")
	eq(t, code(t, err, "E004").Message, "api is in progress, but this needs to do or done")
	_, err = Remove(b, "bas")
	code(t, err, "E001")
	task := must[*model.Task](t)(Remove(b, "base"))
	eqList(t, kinds(t, b), []string{event("task.removed", "base", "", "path", task.Path, "session_id", nil, "work_dir", nil)})
}
