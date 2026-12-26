package watch

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

func mustAcquire(t *testing.T) (*Lock, func() (*Lock, error)) {
	t.Helper()
	b := makeBarn(t, "")
	lock, err := Acquire(b, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(lock.Release)
	return lock, func() (*Lock, error) { return Acquire(b, false) }
}

func TestOneLockAtATime(t *testing.T) {
	lock, again := mustAcquire(t)
	want := fmt.Sprintf("E016 barn watch is already running (process %d, started by hand, so it has no log)", os.Getpid())
	if _, err := again(); err == nil || err.Error() != want {
		t.Fatalf("got %v, want %s", err, want)
	}
	lock.Release()
	second, err := again()
	if err != nil {
		t.Fatal(err)
	}
	second.Release()
}

// A watcher's lock names the formats of the files it reads, so that a newer Barn can tell one that can't read its own.
func TestALockNamesTheFormatsItsWatcherReads(t *testing.T) {
	b := makeBarn(t, "")
	lock, err := Acquire(b, true)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	text, _ := os.ReadFile(lockPath(b))
	data, err := model.LoadsDict(string(text))
	want := model.NewDict("sidecar", model.TaskStateSchemaVersion, "event", model.EventSchemaVersion)
	if err != nil || !model.Equal(data.Get("schemas"), want) || data.Get("log") != LogPath(b) {
		t.Fatalf("%v %s", err, text)
	}
	if h := readHolder(b); h.Older || h.Pid != os.Getpid() {
		t.Errorf("%+v", h)
	}
	for text, older := range map[string]bool{
		`{"pid": 4242, "log": null}`:                                          true,
		`{"pid": 4242, "log": null, "schemas": {"sidecar": 1, "event": 2}}`:   true,
		`{"pid": 4242, "log": null, "schemas": {"sidecar": 99, "event": 99}}`: false,
		`{"pid": 4242, "log": null, "schem`:                                   false,
	} {
		if err := os.WriteFile(lockPath(b), []byte(text+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if h := readHolder(b); h.Older != older {
			t.Errorf("%s: %+v", text, h)
		}
	}
}

// Replacing a watcher is for one an older Barn started: a current or newer one costs a command no wait.
func TestOnlyAnOlderWatcherIsReplaced(t *testing.T) {
	b := makeBarn(t, "")
	lock, err := Acquire(b, true)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	waits := 0
	saved := pause
	pause = func(time.Duration) { waits++ }
	t.Cleanup(func() { pause = saved })
	for _, text := range []string{"", `{"pid": 4242, "log": "/l", "schemas": {"sidecar": 99, "event": 99}}`} {
		if text != "" {
			if err := os.WriteFile(lockPath(b), []byte(text+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if got, err := replaceOlder(b); got != nil || err != nil || waits != 0 {
			t.Errorf("%q: %v %v, waited %d times", text, got, err, waits)
		}
	}
	if calls := b.Runner.(*run.ScriptedRunner).Calls; len(calls) != 0 {
		t.Errorf("ran %v", calls)
	}
}

func TestRunningSaysWhetherTheLockIsHeldAndMakesNoFile(t *testing.T) {
	b := makeBarn(t, "")
	check := func(want bool) {
		t.Helper()
		if got, err := Running(b); err != nil || got != want {
			t.Fatalf("got %v %v, want %v", got, err, want)
		}
	}
	check(false)
	if _, err := os.Stat(lockPath(b)); !os.IsNotExist(err) {
		t.Fatalf("watch.lock: %v", err)
	}
	lock, err := Acquire(b, false)
	if err != nil {
		t.Fatal(err)
	}
	check(true)
	lock.Release()
	check(false)
}

// A deleted state folder takes the lock with it, so the loop ends even with a task in progress.
func TestTheLoopEndsWhenItsLockIsLost(t *testing.T) {
	b := makeBarn(t, "")
	inProgress(t, b, "a", "fake:work")
	lock, err := Acquire(b, false)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	if err := os.RemoveAll(b.Config.StateDir); err != nil {
		t.Fatal(err)
	}
	if err := Loop(b, false, 5, func(model.Event) {}, lock); err != nil {
		t.Fatal(err)
	}
}

// Neither has a task in progress: the one in the background ends after its pass, and one started by hand goes on.
func TestOnlyTheBackgroundLoopEndsWithNoTaskInProgress(t *testing.T) {
	for _, background := range []bool{true, false} {
		t.Run(fmt.Sprintf("background %v", background), func(t *testing.T) {
			b := makeBarn(t, "")
			lock, err := Acquire(b, background)
			if err != nil {
				t.Fatal(err)
			}
			defer lock.Release()
			slept := false
			saved := Sleep
			Sleep = func(time.Duration) { slept = true; panic(stop{}) }
			t.Cleanup(func() { Sleep = saved })
			defer func() {
				if r := recover(); r != nil && r != (stop{}) {
					panic(r)
				}
				if slept == background {
					t.Errorf("went on to another pass: %v", slept)
				}
			}()
			if err := Loop(b, false, 5, func(model.Event) {}, lock); err != nil {
				t.Error(err)
			}
		})
	}
}
