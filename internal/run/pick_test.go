package run

import (
	"os"
	"syscall"
	"testing"
	"time"
)

func TestPick(t *testing.T) {
	in, sh := "one\ntwo\n", "/x/sh"
	for script, want := range map[string]Completed{
		`tail -n 1; echo "$SHELL"`:        {Stdout: "two\n/x/sh\n"},
		`exit 130`:                        {Returncode: 130}, // leaves its stdin unread
		`kill -INT $PPID; sleep 1; cat`:   {Stdout: in},      // Barn's own Ctrl-C is dropped
		`sleep 20 2>/dev/null & head -n1`: {Stdout: "one\n"}, // what it leaves running holds its output
	} {
		start := time.Now()
		got := SubprocessRunner{}.Pick([]string{"/bin/sh", "-c", script}, Options{Stdin: &in, Env: map[string]*string{"SHELL": &sh}})
		if got.Returncode != want.Returncode || got.Stdout != want.Stdout || got.Stderr != "" {
			t.Errorf("%s: got %+v", script, got)
		}
		if time.Since(start) > 10*time.Second {
			t.Errorf("%s: took %s", script, time.Since(start))
		}
	}
	if got := (SubprocessRunner{}).Pick([]string{"/no/such/fzf"}, Options{Stdin: &in}); got.Returncode != 127 || got.Stderr == "" {
		t.Errorf("got %+v", got)
	}
}

// Once the picker exits, a Ctrl-C does what it did before.
func TestPickHandsCtrlCBack(t *testing.T) {
	if os.Getenv("PICK_THEN_INTERRUPT") != "" {
		SubprocessRunner{}.Pick([]string{"/usr/bin/true"}, Options{})
		_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
		time.Sleep(10 * time.Second)
		os.Exit(0)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	on := "1"
	got := SubprocessRunner{}.Run([]string{self, "-test.run=^TestPickHandsCtrlCBack$"},
		Options{Env: map[string]*string{"PICK_THEN_INTERRUPT": &on}, Timeout: 30 * time.Second})
	if got.Returncode != -int(syscall.SIGINT) {
		t.Errorf("got %+v", got)
	}
}
