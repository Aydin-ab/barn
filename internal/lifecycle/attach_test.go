package lifecycle

import (
	"slices"
	"testing"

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
