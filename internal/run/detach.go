package run

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
)

// DetachOptions are a detached process's parts. A "" StdinFile means /dev/null, and a "" StdoutFile or
// StderrFile discards that stream.
type DetachOptions struct {
	Cwd        string
	Env        map[string]*string
	StdinFile  string
	StdoutFile string
	StderrFile string
}

// Detached is a process started by Detach: its pid, which is also its process group, and its start time.
type Detached struct {
	Pid       int
	StartedAt string
}

// endGrace is how long Converse lets a process go after SIGTERM before it sends SIGKILL.
const endGrace = time.Second

// Detach starts argv in a new session and doesn't wait for it. Its output is appended to its files,
// created 0600. Barn reaps the child if it exits while Barn runs.
func (r SubprocessRunner) Detach(argv []string, opts DetachOptions) (Detached, error) {
	argv = append([]string(nil), argv...)
	stdinPath := opts.StdinFile
	if stdinPath == "" {
		stdinPath = os.DevNull
	}
	in, err := os.Open(stdinPath)
	if err != nil {
		return Detached{}, startError(err)
	}
	defer in.Close()
	out, err := appendTo(opts.StdoutFile)
	if err != nil {
		return Detached{}, startError(err)
	}
	defer out.Close()
	errf := out
	if opts.StderrFile != opts.StdoutFile {
		if errf, err = appendTo(opts.StderrFile); err != nil {
			return Detached{}, startError(err)
		}
		defer errf.Close()
	}

	cmd := command(argv, Options{Cwd: opts.Cwd, Env: opts.Env})
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, errf
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return Detached{}, startError(err)
	}
	pid := cmd.Process.Pid
	c := &child{done: make(chan struct{})}
	children.Store(pid, c)
	go func() {
		cmd.Wait()
		c.code = cmd.ProcessState.ExitCode()
		close(c.done)
	}()
	started, err := startTime(r, pid)
	if err != nil {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		return Detached{}, fmt.Errorf("stopped process %d: can't read its start time: %w", pid, err)
	}
	return Detached{Pid: pid, StartedAt: started}, nil
}

func appendTo(path string) (*os.File, error) {
	if path == "" {
		return os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	}
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
}

func startError(err error) error {
	_, msg := describe(err)
	return errors.New(msg)
}

// Converse starts argv in its own process group, writes opts.Stdin and keeps stdin open, and reads stdout
// lines until until(line) is true (the line without its newline), the process exits or opts.Timeout
// passes. Then it closes stdin and ends the process group. Stdout holds the lines read, up to and
// including the one that matched. A match is returncode 0, a timeout 124 and an interrupt 130.
func (SubprocessRunner) Converse(argv []string, opts Options, until func(line string) bool) Completed {
	sweepOnce.Do(func() { sweepTemps(os.TempDir(), clock.Now()) })
	argv = append([]string(nil), argv...)
	errf, err := os.CreateTemp("", "barn-err-")
	if err != nil {
		return osError(argv, err)
	}
	defer closeAndRemove(errf)
	inR, inW, err := os.Pipe()
	if err != nil {
		return osError(argv, err)
	}
	defer inW.Close()
	outR, outW, err := os.Pipe()
	if err != nil {
		inR.Close()
		return osError(argv, err)
	}
	defer outR.Close()

	cmd := command(argv, opts)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = inR, outW, errf
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(interrupt)

	err = cmd.Start()
	unlink(errf)
	inR.Close()
	outW.Close()
	if err != nil {
		return osError(argv, err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	if opts.Stdin != nil {
		go io.WriteString(inW, *opts.Stdin)
	}

	var stdout strings.Builder
	matched := make(chan struct{})
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		br := bufio.NewReader(outR)
		for {
			line, err := br.ReadString('\n')
			if line != "" {
				stdout.WriteString(line)
				if until != nil && until(strings.TrimSuffix(line, "\n")) {
					close(matched)
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	var timer <-chan time.Time
	if opts.Timeout > 0 {
		t := time.NewTimer(opts.Timeout)
		defer t.Stop()
		timer = t.C
	}
	finish := func() string {
		outR.Close()
		<-readDone
		return DecodeReplace([]byte(stdout.String()))
	}
	select {
	case <-matched:
		inW.Close()
		endGroup(cmd, done)
		return Completed{argv, 0, finish(), readAll(errf)}
	case err := <-done:
		code := exitCode(cmd, err)
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		select {
		case <-readDone:
		case <-time.After(endGrace):
		}
		out := finish()
		select {
		case <-matched:
			code = 0
		default:
		}
		return Completed{argv, code, out, readAll(errf)}
	case <-timer:
		inW.Close()
		killGroup(cmd)
		<-done
		return Completed{argv, 124, finish(), "timed out after " + seconds(opts.Timeout) + "s"}
	case sig := <-interrupt:
		killGroup(cmd)
		<-done
		reraise(interrupt, sig)
		return Completed{argv, 128 + int(sig.(syscall.Signal)), finish(), readAll(errf)}
	}
}

// endGroup sends SIGTERM to the group, waits up to endGrace for the process, then sends SIGKILL.
func endGroup(cmd *exec.Cmd, done <-chan error) {
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	select {
	case <-done:
	case <-time.After(endGrace):
		killGroup(cmd)
		<-done
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}

// Signal sends sig to pid with kill(2): a negative pid is a process group. It refuses -1, 0 and 1 (every
// process, Barn's own group, launchd) and anything outside the pid range, which the kernel would truncate.
func (SubprocessRunner) Signal(pid int, sig syscall.Signal) error {
	if pid >= -1 && pid <= 1 || pid > math.MaxInt32 || pid < -math.MaxInt32 {
		return syscall.EINVAL
	}
	return syscall.Kill(pid, sig)
}

// Alive tells whether pid is a running process.
func (SubprocessRunner) Alive(pid int) bool {
	if pid <= 0 || pid > math.MaxInt32 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// StartTime is pid's start time from `ps -o lstart= -p <pid>`, trimmed, or "" when the process is gone or
// ps can't tell.
func StartTime(r Runner, pid int) string {
	started, _ := startTime(r, pid)
	return started
}

// ProcessStart is pid's start time as StartTime gives it, or the error when ps can't tell.
func ProcessStart(r Runner, pid int) (string, error) {
	return startTime(r, pid)
}

// Runs tells whether pid runs, from ps, or an error when ps can't tell.
func Runs(r Runner, pid int) (bool, error) {
	started, err := startTime(r, pid)
	return started != "", err
}

// startTime is pid's start time, "" when the process is gone, or an error when ps can't tell. ps runs in
// the C locale and in UTC, so the time reads the same whatever Barn's locale and zone.
func startTime(r Runner, pid int) (string, error) {
	if pid <= 0 {
		return "", nil
	}
	return psList(r, []string{"ps", "-o", "lstart=", "-p", strconv.Itoa(pid)})
}

// groupRuns tells whether the process group pgid has members, from `ps -o pid= -g <pgid>`.
func groupRuns(r Runner, pgid int) (bool, error) {
	out, err := psList(r, []string{"ps", "-o", "pid=", "-g", strconv.Itoa(pgid)})
	return out != "", err
}

// psList runs ps and returns its trimmed output: "" when ps exits 1 having printed nothing (no such
// process), an error for any other failure.
func psList(r Runner, argv []string) (string, error) {
	c, utc := "C", "UTC"
	done := r.Run(argv, Options{Env: map[string]*string{"LC_ALL": &c, "TZ": &utc}, Stdin: new(string),
		Timeout: 10 * time.Second})
	out := strings.TrimSpace(done.Stdout)
	switch {
	case done.Returncode == 0 && out != "":
		return out, nil
	case done.Returncode == 1 && out == "":
		return "", nil
	}
	msg := strings.TrimSpace(done.Stderr)
	if msg == "" {
		msg = "no output"
	}
	return "", fmt.Errorf("%s exited %d: %s", strings.Join(argv, " "), done.Returncode, msg)
}

// pollEvery is how often StopGroup asks whether the group has gone.
const pollEvery = 50 * time.Millisecond

// ours tells whether d's process group still holds what Barn started: d.Pid runs with d's start time, or
// d.Pid is gone but its group has members (the kernel doesn't reuse a pid while a group has that id). A
// pid that runs with another start time is someone else's.
func ours(r Runner, d Detached) (bool, error) {
	now, err := startTime(r, d.Pid)
	if err != nil {
		return false, err
	}
	if now != "" {
		return now == d.StartedAt, nil
	}
	return groupRuns(r, d.Pid)
}

// StopGroup ends d's process group: SIGTERM, up to grace for the group to empty, then SIGKILL. It signals
// only what ours allows, and checks again before the SIGKILL. A group already gone, or whose processes have
// all exited, is stopped. It returns an error when ps can't tell, and refuses a pid of 1 or less.
func StopGroup(r Runner, d Detached, grace time.Duration) error {
	if d.Pid <= 1 {
		return fmt.Errorf("refusing to stop process group %d: %w", d.Pid, syscall.EINVAL)
	}
	if mine, err := ours(r, d); err != nil || !mine {
		return err
	}
	if err := r.Signal(-d.Pid, syscall.SIGTERM); err != nil {
		if ended(r, d.Pid, err) {
			return nil
		}
		return err
	}
	for waited := time.Duration(0); waited < grace; waited += pollEvery {
		if runs, err := groupRuns(r, d.Pid); err != nil || !runs {
			break
		}
		time.Sleep(min(pollEvery, grace-waited))
	}
	if mine, err := ours(r, d); err != nil || !mine {
		return err
	}
	if err := r.Signal(-d.Pid, syscall.SIGKILL); err != nil && !ended(r, d.Pid, err) {
		return err
	}
	return nil
}

// ended tells whether a failed signal found the group pgid already over: ESRCH, or the EPERM that macOS gives
// for a group whose processes have all exited but aren't reaped yet. It's false when ps can't tell.
func ended(r Runner, pgid int, err error) bool {
	if errors.Is(err, syscall.ESRCH) {
		return true
	}
	if !errors.Is(err, syscall.EPERM) {
		return false
	}
	out, perr := psList(r, []string{"ps", "-o", "stat=", "-g", strconv.Itoa(pgid)})
	if perr != nil {
		return false
	}
	for _, stat := range strings.Fields(out) {
		if !strings.HasPrefix(stat, "Z") {
			return false
		}
	}
	return true
}

// ExitCoder is a Runner that tells a detached child's exit code.
type ExitCoder interface {
	ExitCode(pid int) (int, bool)
}

// child is a process Detach started: done closes once it has exited and been reaped, and code is then its exit
// code, -1 when a signal ended it.
type child struct {
	done chan struct{}
	code int
}

// children are the processes Detach started in this run of Barn, by pid.
var children sync.Map

// ExitCode is the exit code of a child Detach started, once it has ended: -1 when a signal ended it. It's
// false while the child runs, and for a process Barn didn't start.
func (r SubprocessRunner) ExitCode(pid int) (int, bool) {
	v, ok := children.Load(pid)
	if !ok {
		return 0, false
	}
	c := v.(*child)
	select {
	case <-c.done:
		return c.code, true
	default:
	}
	if r.Alive(pid) {
		return 0, false
	}
	// Reaped, so Wait is returning.
	select {
	case <-c.done:
		return c.code, true
	case <-time.After(time.Second):
		return 0, false
	}
}
