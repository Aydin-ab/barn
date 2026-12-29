package run

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// started detaches argv and, at cleanup, kills the group it started, by its pid only.
func started(t *testing.T, argv []string, opts DetachOptions) Detached {
	t.Helper()
	d, err := SubprocessRunner{}.Detach(argv, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Kill(-d.Pid, syscall.SIGKILL) })
	return d
}

func waitGone(t *testing.T, pid int, within time.Duration) {
	t.Helper()
	for deadline := time.Now().Add(within); (SubprocessRunner{}).Alive(pid); {
		if time.Now().After(deadline) {
			t.Fatalf("process %d still runs", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func readPid(t *testing.T, path string) int {
	t.Helper()
	for i := 0; i < 100; i++ {
		b, _ := os.ReadFile(path)
		if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
			return pid
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no pid in %s", path)
	return 0
}

func TestDetachWritesItsFilesAndIsReaped(t *testing.T) {
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	in, out, errPath := filepath.Join(dir, "in"), filepath.Join(dir, "out.log"), filepath.Join(dir, "err.log")
	os.WriteFile(in, []byte("prompt"), 0o600)
	os.WriteFile(out, []byte("before\n"), 0o600)
	d := started(t, []string{"sh", "-c", `cat; echo; printf "$X "; pwd; echo oops >&2`},
		DetachOptions{Cwd: dir, Env: map[string]*string{"X": str("x")}, StdinFile: in, StdoutFile: out, StderrFile: errPath})
	if d.Pid <= 0 {
		t.Fatalf("got %+v", d)
	}
	waitGone(t, d.Pid, 3*time.Second)
	if b, _ := os.ReadFile(out); string(b) != "before\nprompt\nx "+dir+"\n" {
		t.Fatalf("stdout %q", b)
	}
	if b, _ := os.ReadFile(errPath); string(b) != "oops\n" {
		t.Fatalf("stderr %q", b)
	}
	if info, err := os.Stat(errPath); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("stderr file %v %v", info, err)
	}
}

func TestDetachStdinIsDevNullAndOneFileCanTakeBoth(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	d := started(t, []string{"sh", "-c", "cat; echo out; echo err >&2"}, DetachOptions{StdoutFile: log, StderrFile: log})
	waitGone(t, d.Pid, 3*time.Second)
	if b, _ := os.ReadFile(log); string(b) != "out\nerr\n" {
		t.Fatalf("log %q", b)
	}
}

func TestDetachStartsANewSessionAndRecordsTheStartTime(t *testing.T) {
	d := started(t, []string{"sleep", "30"}, DetachOptions{})
	if pgid, err := syscall.Getpgid(d.Pid); err != nil || pgid != d.Pid {
		t.Fatalf("pgid %d %v, pid %d", pgid, err, d.Pid)
	}
	if sid, err := sessionOf(d.Pid); err != nil || sid != d.Pid {
		t.Fatalf("sid %d %v, pid %d", sid, err, d.Pid)
	}
	if d.StartedAt == "" || d.StartedAt != StartTime(SubprocessRunner{}, d.Pid) {
		t.Fatalf("started %q, now %q", d.StartedAt, StartTime(SubprocessRunner{}, d.Pid))
	}
}

func TestDetachMissingProgram(t *testing.T) {
	_, err := SubprocessRunner{}.Detach([]string{"/no/such/program"}, DetachOptions{})
	if err == nil || err.Error() != "/no/such/program: no such file or directory" {
		t.Fatalf("got %v", err)
	}
}

func TestStartTimeOfAGoneProcessIsEmpty(t *testing.T) {
	d := started(t, []string{"true"}, DetachOptions{})
	waitGone(t, d.Pid, 3*time.Second)
	if got := StartTime(SubprocessRunner{}, d.Pid); got != "" {
		t.Fatalf("got %q", got)
	}
	if got := StartTime(SubprocessRunner{}, 0); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestStartTimeRunsPsInTheCLocale(t *testing.T) {
	r := &ScriptedRunner{Script: map[string][]Completed{"ps -o lstart= -p 42": {{Stdout: "  Sat Dec 19 10:00:00 2026\n"}}}}
	if got := StartTime(r, 42); got != "Sat Dec 19 10:00:00 2026" {
		t.Fatalf("got %q", got)
	}
	if c := r.Calls[0]; *c.Env["LC_ALL"] != "C" || *c.Env["TZ"] != "UTC" || c.Timeout == 0 {
		t.Fatalf("got %+v", c)
	}
}

func TestStopGroupEndsTheGroup(t *testing.T) {
	pidfile := filepath.Join(t.TempDir(), "pid")
	d := started(t, []string{"sh", "-c", "sleep 30 & echo $! > " + pidfile + "; wait"}, DetachOptions{})
	child := readPid(t, pidfile)
	start := time.Now()
	if err := StopGroup(SubprocessRunner{}, d, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) >= 3*time.Second {
		t.Fatalf("took %v", time.Since(start))
	}
	waitGone(t, d.Pid, time.Second)
	waitGone(t, child, time.Second)
}

func TestStopGroupKillsAfterTheGrace(t *testing.T) {
	d := started(t, []string{"sh", "-c", `trap "" TERM; sleep 30; sleep 30`}, DetachOptions{})
	time.Sleep(100 * time.Millisecond)
	start := time.Now()
	if err := StopGroup(SubprocessRunner{}, d, 300*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took < 300*time.Millisecond || took >= 3*time.Second {
		t.Fatalf("took %v", took)
	}
	waitGone(t, d.Pid, time.Second)
}

// signals is a SubprocessRunner that records the signals instead of sending them.
type signals struct {
	SubprocessRunner
	sent []int
}

func (s *signals) Signal(pid int, sig syscall.Signal) error {
	s.sent = append(s.sent, pid)
	return nil
}

func TestStopGroupLeavesAnotherProcessAlone(t *testing.T) {
	d := started(t, []string{"sleep", "30"}, DetachOptions{})
	r := &signals{}
	if err := StopGroup(r, Detached{Pid: d.Pid, StartedAt: "Thu Jan  1 00:00:00 1970"}, time.Second); err != nil {
		t.Fatal(err)
	}
	if len(r.sent) != 0 || !(SubprocessRunner{}).Alive(d.Pid) {
		t.Fatalf("sent %v", r.sent)
	}
}

func TestStopGroupOfAGoneProcessIsANoOp(t *testing.T) {
	d := started(t, []string{"true"}, DetachOptions{})
	waitGone(t, d.Pid, 3*time.Second)
	r := &signals{}
	if err := StopGroup(r, d, time.Second); err != nil || len(r.sent) != 0 {
		t.Fatalf("got %v, sent %v", err, r.sent)
	}
}

func TestAlive(t *testing.T) {
	if !(SubprocessRunner{}).Alive(os.Getpid()) || (SubprocessRunner{}).Alive(0) || (SubprocessRunner{}).Alive(-1) {
		t.Fatal("wrong")
	}
}

func TestSignalAGroup(t *testing.T) {
	d := started(t, []string{"sleep", "30"}, DetachOptions{})
	if err := (SubprocessRunner{}).Signal(-d.Pid, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	waitGone(t, d.Pid, 3*time.Second)
	if err := (SubprocessRunner{}).Signal(-d.Pid, syscall.SIGTERM); err != syscall.ESRCH {
		t.Fatalf("got %v", err)
	}
}

func is(want string) func(string) bool { return func(line string) bool { return line == want } }

func TestConverseStopsAtTheLineAndEndsTheGroup(t *testing.T) {
	pidfile := filepath.Join(t.TempDir(), "pid")
	start := time.Now()
	done := SubprocessRunner{}.Converse([]string{"sh", "-c", "sleep 30 & echo $! > " + pidfile + "; read a; echo got $a; echo two; echo three; wait"},
		Options{Stdin: str("hello\n"), Timeout: 10 * time.Second}, is("two"))
	if time.Since(start) >= 3*time.Second {
		t.Fatalf("took %v", time.Since(start))
	}
	if done.Returncode != 0 || done.Stdout != "got hello\ntwo\n" {
		t.Fatalf("got %+v", done)
	}
	waitGone(t, readPid(t, pidfile), time.Second)
}

func TestConverseKeepsStdinOpenUntilTheEnd(t *testing.T) {
	done := SubprocessRunner{}.Converse([]string{"sh", "-c", "cat; echo closed"},
		Options{Stdin: str("a\n"), Timeout: 500 * time.Millisecond}, is("never"))
	if done.Returncode != 124 || done.Stdout != "a\n" || done.Stderr != "timed out after 0.5s" {
		t.Fatalf("got %+v", done)
	}
}

func TestConverseReturnsWhenTheProcessExits(t *testing.T) {
	done := SubprocessRunner{}.Converse([]string{"sh", "-c", "echo one; printf two; echo bad >&2; exit 3"}, Options{Cwd: t.TempDir()}, is("never"))
	if done.Returncode != 3 || done.Stdout != "one\ntwo" || done.Stderr != "bad\n" {
		t.Fatalf("got %+v", done)
	}
	done = SubprocessRunner{}.Converse([]string{"sh", "-c", "printf last"}, Options{}, is("last"))
	if done.Returncode != 0 || done.Stdout != "last" {
		t.Fatalf("got %+v", done)
	}
}

func TestConverseAGrandchildInAnotherSessionDoesNotHang(t *testing.T) {
	pidfile := filepath.Join(t.TempDir(), "pid")
	// The parent exits only once the child has left the group, which Converse kills when the parent exits.
	script := `use POSIX; if (fork) { for (1..250) { last if -s $ARGV[0]; select(undef, undef, undef, 0.02) } print "hi\n"; exit 0 } ` +
		`POSIX::setsid(); open(my $f, ">", "$ARGV[0].tmp"); print $f "$$\n"; close $f; rename "$ARGV[0].tmp", $ARGV[0]; sleep 30`
	start := time.Now()
	done := SubprocessRunner{}.Converse([]string{"perl", "-e", script, pidfile}, Options{}, is("never"))
	grandchild := readPid(t, pidfile)
	defer syscall.Kill(grandchild, syscall.SIGKILL)
	if time.Since(start) >= 3*time.Second {
		t.Fatalf("took %v", time.Since(start))
	}
	if done.Returncode != 0 || done.Stdout != "hi\n" {
		t.Fatalf("got %+v", done)
	}
}

func TestConverseMissingProgramIs127(t *testing.T) {
	if done := (SubprocessRunner{}).Converse([]string{"/no/such/program"}, Options{}, nil); done.Returncode != 127 {
		t.Fatalf("got %+v", done)
	}
}

func TestScriptedDetachConverseSignalAlive(t *testing.T) {
	r := &ScriptedRunner{
		Script:   map[string][]Completed{"codex app-server": {{Stdout: "a\nb\nc\n", Stderr: "e"}}},
		Detaches: []Detached{{Pid: 7, StartedAt: "t7"}, {Pid: 8, StartedAt: "t8"}},
		Running:  map[int][]bool{7: {true}},
	}
	var ds []Detached
	for range 3 {
		d, err := r.Detach([]string{"codex", "exec"}, DetachOptions{Cwd: "/w", StdoutFile: "o", StderrFile: "e", StdinFile: "i"})
		if err != nil {
			t.Fatal(err)
		}
		ds = append(ds, d)
	}
	if ds[0].Pid != 7 || ds[1].Pid != 8 || ds[2].StartedAt != "t8" {
		t.Fatalf("got %+v", ds)
	}
	done := r.Converse([]string{"codex", "app-server"}, Options{Stdin: str("in"), Timeout: time.Second}, is("b"))
	if done.Returncode != 0 || done.Stdout != "a\nb\n" || done.Stderr != "e" {
		t.Fatalf("got %+v", done)
	}
	r.Lenient = true
	if done := r.Converse([]string{"grok"}, Options{}, is("b")); done.Returncode != 127 {
		t.Fatalf("got %+v", done)
	}
	if !r.Alive(7) || !r.Alive(7) || r.Alive(8) {
		t.Fatal("alive")
	}
	r.Signal(-7, syscall.SIGTERM)
	c := r.Calls
	if c[0].Method != "Detach" || c[0].Cwd != "/w" || c[0].StdinFile != "i" || c[0].StdoutFile != "o" || c[0].StderrFile != "e" {
		t.Fatalf("got %+v", c[0])
	}
	if c[3].Method != "Converse" || *c[3].Stdin != "in" || c[3].Timeout != time.Second || c[3].Exec {
		t.Fatalf("got %+v", c[3])
	}
	if last := c[len(c)-1]; last.Method != "Signal" || last.Pid != -7 || last.Sig != syscall.SIGTERM {
		t.Fatalf("got %+v", last)
	}
	if _, err := (&ScriptedRunner{}).Detach([]string{"x"}, DetachOptions{}); err == nil {
		t.Fatal("no error")
	}
}

// The runner tells a detached child's exit code once it has ended: -1 for a signal, and none while it runs.
func TestDetachReportsTheExitCode(t *testing.T) {
	dir := t.TempDir()
	opts := DetachOptions{StdoutFile: filepath.Join(dir, "out"), StderrFile: filepath.Join(dir, "out")}
	r := SubprocessRunner{}
	quick := started(t, []string{"sh", "-c", "exit 3"}, opts)
	waitGone(t, quick.Pid, 3*time.Second)
	if code, ok := r.ExitCode(quick.Pid); !ok || code != 3 {
		t.Errorf("exit 3: %d %v", code, ok)
	}
	slow := started(t, []string{"sleep", "30"}, opts)
	if code, ok := r.ExitCode(slow.Pid); ok {
		t.Errorf("a running child: %d", code)
	}
	syscall.Kill(slow.Pid, syscall.SIGKILL)
	waitGone(t, slow.Pid, 3*time.Second)
	if code, ok := r.ExitCode(slow.Pid); !ok || code != -1 {
		t.Errorf("killed: %d %v", code, ok)
	}
	if _, ok := r.ExitCode(1); ok {
		t.Error("a process Barn didn't start")
	}
}
