package run

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const at42 = "Sat Dec 19 10:00:00 2026"

// calls is r's calls, one word per call: ps's selector and pid, or the signal sent.
func calls(r *ScriptedRunner) string {
	var got []string
	for _, c := range r.Calls {
		if c.Method == "" {
			got = append(got, strings.Join(c.Argv[len(c.Argv)-2:], ""))
		} else {
			got = append(got, c.Method+strconv.Itoa(c.Pid)+"/"+strconv.Itoa(int(c.Sig)))
		}
	}
	return strings.Join(got, ",")
}

func TestStopGroupScripted(t *testing.T) {
	r := &ScriptedRunner{Script: map[string][]Completed{
		"ps -o lstart= -p 42": {{Stdout: at42 + "\n"}, {Stdout: at42 + "\n"}},
		"ps -o pid= -g 42":    {{Stdout: "42\n43\n"}, {Returncode: 1}},
	}}
	if err := StopGroup(r, Detached{Pid: 42, StartedAt: at42}, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if got := calls(r); got != "-p42,Signal-42/15,-g42,-g42,-p42,Signal-42/9" {
		t.Fatalf("got %v", got)
	}
}

// macOS refuses to signal (EPERM) a group whose processes have all exited but aren't reaped yet, as when another
// command stopped it a moment before: that group is stopped. A refused signal to a live group stays an error.
func TestStopGroupWhenTheSignalIsRefused(t *testing.T) {
	for _, c := range []struct {
		name, stat string
		code       int
		wantErr    bool
	}{
		{"exited", "Z\n", 0, false},
		{"gone", "", 1, false},
		{"alive", "S\nZ\n", 0, true},
	} {
		r := &ScriptedRunner{Script: map[string][]Completed{
			"ps -o lstart= -p 42": {{Stdout: at42 + "\n"}},
			"ps -o stat= -g 42":   {{Stdout: c.stat, Returncode: c.code}},
		}, SignalErr: syscall.EPERM}
		err := StopGroup(r, Detached{Pid: 42, StartedAt: at42}, 5*time.Second)
		if (err != nil) != c.wantErr || c.wantErr && !errors.Is(err, syscall.EPERM) {
			t.Errorf("%s: got %v", c.name, err)
		}
		if got := calls(r); got != "-p42,Signal-42/15,-g42" {
			t.Errorf("%s: calls %v", c.name, got)
		}
	}
}

// The real state behind a refused signal: a group whose only process has exited and isn't reaped yet. Stopping
// it is a no-op on every system.
func TestStopGroupOfAnExitedUnreapedGroupIsStopped(t *testing.T) {
	cmd := exec.Command("sh", "-c", "exit 0")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Wait() })
	pid := cmd.Process.Pid
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		out, _ := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
		if strings.HasPrefix(strings.TrimSpace(string(out)), "Z") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("process %d didn't exit: %q", pid, out)
		}
	}
	r := SubprocessRunner{}
	if err := StopGroup(r, Detached{Pid: pid, StartedAt: StartTime(r, pid)}, 300*time.Millisecond); err != nil {
		t.Fatal(err)
	}
}

func TestStopGroupWhenPsCantTellIsAnError(t *testing.T) {
	for name, script := range map[string]map[string][]Completed{
		"no ps":      {},
		"timeout":    {"ps": {{Returncode: 124, Stderr: "timed out after 10s"}}},
		"exit 1 out": {"ps": {{Returncode: 1, Stdout: "junk"}}},
		"empty":      {"ps": {{Returncode: 0}}},
		"group":      {"ps -o lstart=": {{Returncode: 1}}, "ps -o pid=": {{Returncode: 2, Stderr: "bad"}}},
	} {
		r := &ScriptedRunner{Script: script, Lenient: true}
		if err := StopGroup(r, Detached{Pid: 42, StartedAt: at42}, time.Second); err == nil || strings.Contains(calls(r), "Signal") {
			t.Fatalf("%s: got %v, calls %v", name, err, calls(r))
		}
	}
	if got := StartTime(&ScriptedRunner{Lenient: true}, 42); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestStopGroupWhenPsFailsAfterTheGraceIsAnError(t *testing.T) {
	r := &ScriptedRunner{Script: map[string][]Completed{
		"ps -o lstart= -p 42": {{Stdout: at42}, {Returncode: 127, Stderr: "no ps"}},
		"ps -o pid= -g 42":    {{Stdout: "42"}},
	}}
	err := StopGroup(r, Detached{Pid: 42, StartedAt: at42}, 120*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "no ps") || strings.Contains(calls(r), "/9") {
		t.Fatalf("got %v, calls %v", err, calls(r))
	}
}

func TestStopGroupChecksAgainBeforeTheKill(t *testing.T) {
	r := &ScriptedRunner{Script: map[string][]Completed{
		"ps -o lstart= -p 42": {{Stdout: at42}, {Stdout: "Sun Dec 20 10:00:00 2026"}},
		"ps -o pid= -g 42":    {{Stdout: "42"}},
	}}
	if err := StopGroup(r, Detached{Pid: 42, StartedAt: at42}, 120*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if got := calls(r); strings.Contains(got, "/9") || !strings.HasPrefix(got, "-p42,Signal-42/15,-g42") {
		t.Fatalf("got %v", got)
	}
}

func TestStopGroupOfAnOrphanGroupScripted(t *testing.T) {
	r := &ScriptedRunner{Script: map[string][]Completed{
		"ps -o lstart= -p 42": {{Returncode: 1}},
		"ps -o pid= -g 42":    {{Stdout: "43"}, {Stdout: "43"}, {Returncode: 1}},
	}}
	if err := StopGroup(r, Detached{Pid: 42, StartedAt: at42}, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if got := calls(r); got != "-p42,-g42,Signal-42/15,-g42,-g42,-p42,-g42" {
		t.Fatalf("got %v", got)
	}
}

func TestStopGroupRefusesASmallPid(t *testing.T) {
	for _, pid := range []int{1, 0, -1, -42} {
		r := &ScriptedRunner{Script: map[string][]Completed{"ps": {{Stdout: at42}}}}
		if err := StopGroup(r, Detached{Pid: pid, StartedAt: at42}, time.Second); !errors.Is(err, syscall.EINVAL) || len(r.Calls) != 0 {
			t.Fatalf("%d: got %v, calls %v", pid, err, calls(r))
		}
	}
}

// TestSignalRefusesPidsOutOfRange sends the null signal to the refused pids, so nothing is delivered even
// where the floor is missing. The one real signal goes to the test's own child.
func TestSignalRefusesPidsOutOfRange(t *testing.T) {
	d := started(t, []string{"sleep", "30"}, DetachOptions{})
	for _, pid := range []int{0, 1, -1, 1<<32 + 1, -(1 << 32) - 1, 1<<32 + d.Pid, -(1<<32 + d.Pid)} {
		if err := (SubprocessRunner{}).Signal(pid, 0); err != syscall.EINVAL {
			t.Fatalf("%d: got %v", pid, err)
		}
	}
	if err := (SubprocessRunner{}).Signal(1<<32+d.Pid, syscall.SIGTERM); err != syscall.EINVAL {
		t.Fatalf("got %v", err)
	}
	if (SubprocessRunner{}).Alive(1<<32 + d.Pid) {
		t.Fatal("alive above the pid range")
	}
	time.Sleep(50 * time.Millisecond)
	if !(SubprocessRunner{}).Alive(d.Pid) {
		t.Fatal("the child was signalled")
	}
}

func TestStopGroupAfterAZoneChange(t *testing.T) {
	t.Setenv("TZ", "Europe/Paris")
	d := started(t, []string{"sleep", "30"}, DetachOptions{})
	t.Setenv("TZ", "America/Los_Angeles")
	if err := StopGroup(SubprocessRunner{}, d, time.Second); err != nil {
		t.Fatal(err)
	}
	waitGone(t, d.Pid, time.Second)
}

func TestDetachFailsAndStopsTheChildWhenPsCantRun(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, err := SubprocessRunner{}.Detach([]string{"/bin/sleep", "30"}, DetachOptions{})
	if err == nil {
		t.Fatal("no error")
	}
	var pid int
	if _, serr := fmt.Sscanf(err.Error(), "stopped process %d:", &pid); serr != nil || pid <= 1 {
		t.Fatalf("got %v", err)
	}
	t.Cleanup(func() { syscall.Kill(-pid, syscall.SIGKILL) })
	waitGone(t, pid, 3*time.Second)
}

func TestStopGroupEndsAGroupWhoseLeaderHasGone(t *testing.T) {
	pidfile := filepath.Join(t.TempDir(), "pid")
	d := started(t, []string{"sh", "-c", "sleep 30 & echo $! > " + pidfile + "; exit 0"}, DetachOptions{})
	member := readPid(t, pidfile)
	t.Cleanup(func() { syscall.Kill(member, syscall.SIGKILL) })
	waitGone(t, d.Pid, 3*time.Second)
	if err := StopGroup(SubprocessRunner{}, d, time.Second); err != nil {
		t.Fatal(err)
	}
	waitGone(t, member, time.Second)
}

func TestStopGroupWaitsForTheWholeGroup(t *testing.T) {
	dir := t.TempDir()
	marker, pidfile, member := filepath.Join(dir, "cleaned"), filepath.Join(dir, "pid"), filepath.Join(dir, "member.sh")
	script := "trap 'sleep 1; touch " + marker + "; exit 0' TERM\necho $$ > " + pidfile + "\nwhile :; do sleep 0.1; done\n"
	if err := os.WriteFile(member, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	d := started(t, []string{"sh", "-c", "sh " + member + " & wait"}, DetachOptions{})
	m := readPid(t, pidfile)
	t.Cleanup(func() { syscall.Kill(m, syscall.SIGKILL) })
	start := time.Now()
	if err := StopGroup(SubprocessRunner{}, d, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took < time.Second || took >= 4*time.Second {
		t.Fatalf("took %v", took)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("the member was killed before it cleaned up")
	}
}

// helperEnv names the variable that turns TestConverseHelper into the helper process.
const helperEnv = "RUN_TEST_CONVERSE_HELPER"

func TestConverseHelper(t *testing.T) {
	pidfile := os.Getenv(helperEnv)
	if pidfile == "" {
		t.Skip("only as a helper")
	}
	SubprocessRunner{}.Converse([]string{"sh", "-c", "sleep 30 & echo $! > " + pidfile + "; wait"}, Options{}, is("never"))
	// Converse re-raised the signal, and the runtime ends the process on another thread: wait for that rather than
	// exit 0 first.
	time.Sleep(5 * time.Second)
}

func TestConverseEndsTheGroupOnTermAndHup(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP} {
		pidfile := filepath.Join(t.TempDir(), "pid")
		helper := exec.Command(os.Args[0], "-test.run=^TestConverseHelper$")
		helper.Env = append(os.Environ(), helperEnv+"="+pidfile)
		if err := helper.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { helper.Process.Kill() })
		member := readPid(t, pidfile)
		t.Cleanup(func() { syscall.Kill(member, syscall.SIGKILL) })
		helper.Process.Signal(sig)
		err := helper.Wait()
		if ws, ok := helper.ProcessState.Sys().(syscall.WaitStatus); !ok || !ws.Signaled() || ws.Signal() != sig {
			t.Fatalf("%v: helper ended with %v", sig, err)
		}
		waitGone(t, member, time.Second)
	}
}
