package lifecycle

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// makeStarted is test_switch.py's make fixture: fix-auth started on fake:work without opening.
func (f *fixture) makeStarted(toml string, script map[string][]run.Completed) *app.Barn {
	f.t.Helper()
	b := f.make(toml, script)
	must[*model.Task](f.t)(Start(b, "fix-auth", "", "", nil, false))
	return b
}

func TestSwitchStopsLaunchesAndLogs(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("", nil)
	task := must[*model.Task](t)(Switch(b, "fix", "fake:other", true, nil))
	eq(t, task.Status, model.InProgress)
	eq(t, task.State.On, "fake:other")
	saved := find(t, b, "fix-auth").State
	eq(t, saved.On, "fake:other")
	got := []string{}
	for _, r := range saved.Sessions {
		got = append(got, r.ID+" "+r.On()+" "+r.Ended)
	}
	eqList(t, got, []string{"f0001 fake:work switched", "f0002 fake:other "})
	eq(t, f.session("f0001").Get("state"), any("stopped"))
	s := f.session("f0002")
	eq(t, s.Get("account"), any("other"))
	eq(t, s.Get("name"), any("fix-auth"))
	eq(t, s.Get("folder"), any(task.Path))
	eqList(t, strs(s.Get("prompts")), []string{
		"Do the task in TASK.md at " + task.Path + ". Continue where the last session stopped.",
	})
	eq(t, lastKind(t, b), event("task.switched", "fix-auth", "fake:other",
		"from", "fake:work", "to", "fake:other", "session_id", "f0002", "previous_session_id", "f0001", "path", task.Path))
	sameExecs(t, b, attachArgv("f0002"))
}

func TestSwitchKeepsTheFolderAndPassesArgs(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("[harness.fake]\nargs = [\"--model\", \"x\"]\n", nil)
	work := filepath.Join(f.tmp, "work")
	os.Mkdir(work, 0o755)
	task := find(t, b, "fix-auth")
	task.State.Folder = work
	if err := b.Store.SaveState(task); err != nil {
		t.Fatal(err)
	}
	must[*model.Task](t)(Switch(b, "fix-auth", "fake:other", false, []string{"-a"}))
	s := f.session("f0002")
	eq(t, s.Get("folder"), any(work))
	eqList(t, strs(s.Get("args")), []string{"--model", "x", "-a"})
	eq(t, find(t, b, "fix-auth").State.Folder, work)
}

// The commands package prints the text ("Session f0001 on fake:work is still running. Stop it there."); here, the
// stopped flag it reads.
func TestAdapterWithoutStop(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("", nil)
	f.patch.noStop = true
	task, stopped, err := SwitchStopped(b, "fix-auth", "fake:other", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, stopped, false)
	eq(t, f.stderr.String(), "barn: warning: E010 fake can't stop this session\n")
	eq(t, ids(task), "f0001 f0002")
	eq(t, f.session("f0001").Get("state"), any("running"))
	eq(t, find(t, b, "fix-auth").State.Sessions[0].Ended, "switched")
}

func TestStopFailureWarnsAndSwitches(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("", nil)
	f.patch.stop = func(model.SessionRef) error { return errs.New("E008", "fake:work", "not signed in") }
	_, stopped, err := SwitchStopped(b, "fix-auth", "fake:other", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, stopped, false)
	eq(t, f.stderr.String(), "barn: warning: E008 fake:work: not signed in\n")
	saved := find(t, b, "fix-auth")
	eq(t, saved.State.On, "fake:other")
	eq(t, endeds(saved), "f0001:switched f0002:None")
}

func TestLaunchFailureMovesNothing(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("", nil)
	f.patch.launch = func(model.LaunchSpec) (model.SessionRef, error) {
		return model.SessionRef{}, errors.New("no room")
	}
	_, err := Switch(b, "fix-auth", "fake:other", true, nil)
	e := code(t, err, "E014")
	eq(t, e.Message, "launch on fake:other failed: no room")
	task := find(t, b, "fix-auth")
	eq(t, task.Status, model.InProgress)
	eq(t, task.State.On, "fake:work")
	eq(t, endeds(task), "f0001:stopped")
	eqList(t, kindsOnly(t, b), []string{"task.started"})
	sameExecs(t, b)
}

func TestLaunchFailureKeepsAnE014AndWrapsOtherCodes(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("", nil)
	f.patch.launch = func(model.LaunchSpec) (model.SessionRef, error) {
		return model.SessionRef{}, errs.New("E014", "fake:other", "full")
	}
	_, err := Switch(b, "fix-auth", "fake:other", true, nil)
	eq(t, code(t, err, "E014").Message, "launch on fake:other failed: full")
	f.patch.launch = func(model.LaunchSpec) (model.SessionRef, error) {
		return model.SessionRef{}, errs.New("E008", "fake:other", "not signed in")
	}
	_, err = Switch(b, "fix-auth", "fake:other", true, nil)
	eq(t, code(t, err, "E014").Message, "launch on fake:other failed: fake:other: not signed in")
}

func TestTargetNotSignedIn(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("[harness.fake]\nsigned_out = [\"other\"]\n", nil)
	_, err := Switch(b, "fix-auth", "fake:other", true, nil)
	eq(t, code(t, err, "E008").Message, "fake:other: not signed in")
	eq(t, f.session("f0001").Get("state"), any("running"))
	eq(t, find(t, b, "fix-auth").State.On, "fake:work")
}

func TestUnknownTargetAccount(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("", nil)
	_, err := Switch(b, "fix-auth", "fake:nobody", true, nil)
	code(t, err, "E007")
}

func TestSwitchToTheSameAccount(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("", nil)
	_, err := Switch(b, "fix-auth", "fake:work", true, nil)
	eq(t, code(t, err, "E004").Message, "fix-auth is in progress, but this needs another harness:account")
	eq(t, f.session("f0001").Get("state"), any("running"))
}

func TestSwitchNeedsInProgress(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("", nil)
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	_, err := Switch(b, "fix-auth", "fake:other", true, nil)
	eq(t, code(t, err, "E004").Message, "fix-auth is done, but this needs in progress")
}

func TestHandoffHandler(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("[steps]\ncontinue_message = { shell = \"hand\" }\n", map[string][]run.Completed{sh("hand"): ok("Pick it up.\n")})
	task := must[*model.Task](t)(Switch(b, "fix-auth", "fake:other", false, nil))
	eqList(t, strs(f.session("f0002").Get("prompts")), []string{"Pick it up."})
	var ev *model.Dict
	for _, c := range calls(b) {
		if len(c.Argv) == 3 && c.Argv[2] == "hand" {
			ev = must[*model.Dict](t)(model.LoadsDict(*c.Stdin))
			break
		}
	}
	eq(t, ev.Get("kind"), any("step.continue_message"))
	eq(t, ev.Get("account"), any("fake:other"))
	eq(t, model.Dumps(ev.Get("data")), model.Dumps(model.NewDict("path", task.Path, "work_dir", task.Path, "session_id", "f0001")))
}

// The commands package builds the --json reply; here, what it reads, with nothing opened.
func TestNoOpenAndJSON(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("", nil)
	task := must[*model.Task](t)(Switch(b, "fix", "fake:other", false, nil))
	data := task.ToJSON()
	eq(t, data.Get("account"), any("fake:other"))
	eq(t, data.Get("session_id"), any("f0002"))
	sameExecs(t, b)
}

// The commands package prints the text reply; here, the switch it reports, stopped, and the open.
func TestSwitchText(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("", nil)
	task, stopped, err := SwitchStopped(b, "fix", "fake:other", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, task.Name, "fix-auth")
	eq(t, stopped, true)
	eq(t, f.stderr.String(), "")
	sameExecs(t, b, attachArgv("f0002"))
}

func TestFailingHandoffChangesNothing(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("[steps]\ncontinue_message = { shell = \"hand\" }\n", map[string][]run.Completed{sh("hand"): fails(1, "no\n")})
	_, err := Switch(b, "fix-auth", "fake:other", true, nil)
	code(t, err, "E009")
	eq(t, f.session("f0001").Get("state"), any("running"))
	task := find(t, b, "fix-auth")
	eq(t, task.State.On, "fake:work")
	eq(t, endeds(task), "f0001:None")
	eqList(t, kindsOnly(t, b), []string{"task.started"})
}

func TestSwitchArgsReachTheLaunch(t *testing.T) {
	f := newFixture(t)
	b := f.makeStarted("", nil)
	must[*model.Task](t)(Switch(b, "fix-auth", "fake:other", false, []string{"--model", "y"}))
	eqList(t, strs(f.session("f0002").Get("args")), []string{"--model", "y"})
	must[*model.Task](t)(Switch(b, "fix-auth", "fake:work", false, []string{"--z"}))
	eqList(t, strs(f.session("f0003").Get("args")), []string{"--z"})
}
