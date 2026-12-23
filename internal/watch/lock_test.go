package watch

import (
	"fmt"
	"os"
	"testing"

	"github.com/Aydin-ab/barn/internal/model"
)

func mustAcquire(t *testing.T) (*Lock, func() (*Lock, error)) {
	t.Helper()
	b := makeBarn(t, "")
	lock, err := Acquire(b)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(lock.Release)
	return lock, func() (*Lock, error) { return Acquire(b) }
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
	lock, err := Acquire(b)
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
	lock, err := Acquire(b)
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
