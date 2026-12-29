// Package run is the only way Barn starts a subprocess: through a Runner, so tests replay recorded output instead.
package run

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/Aydin-ab/barn/internal/clock"
)

// Shell runs every shell command Barn runs, such as a handler's shell or a view's, whatever the user's own shell.
const Shell = "/bin/sh"

// Completed is a finished run: its argv, exit code and decoded output.
type Completed struct {
	Argv       []string
	Returncode int
	Stdout     string
	Stderr     string
}

// TimedOut reports whether the runner stopped the run at its timeout.
func (c Completed) TimedOut() bool {
	return c.Returncode == 124 && strings.HasPrefix(c.Stderr, "timed out after ")
}

// Options are a run's optional parts. Env adds variables, and a nil value removes one. A nil Stdin inherits
// Barn's stdin, and a zero Timeout waits for ever. Terminal keeps the run on Barn's terminal and in its process
// group, so the program can ask there, as git does for a password. Only Run reads Terminal.
type Options struct {
	Cwd      string
	Env      map[string]*string
	Stdin    *string
	Timeout  time.Duration
	Terminal bool
}

// Runner runs every subprocess Barn starts.
type Runner interface {
	// Run runs argv to completion and captures its output.
	Run(argv []string, opts Options) Completed
	// Exec runs argv in this terminal (attach, open) and returns its exit code. It uses Cwd and Env only.
	Exec(argv []string, opts Options) int
	// Detach starts argv in a new session and doesn't wait.
	Detach(argv []string, opts DetachOptions) (Detached, error)
	// Converse writes opts.Stdin, keeps stdin open, reads stdout lines until until(line) is true, the
	// process exits or opts.Timeout passes. Then it closes stdin and ends the process.
	Converse(argv []string, opts Options, until func(line string) bool) Completed
	// Signal is kill(2): a negative pid is a process group.
	Signal(pid int, sig syscall.Signal) error
	// Alive tells whether pid is a running process.
	Alive(pid int) bool
}

// isRunValue reports whether name is a variable a shell handler gets for its run (internal/hooks). No process
// inherits them: one that a handler started, such as a nested barn, would otherwise pass that run's values on
// to its own handlers and sessions.
func isRunValue(name string) bool {
	return IsValue(name, true) || strings.HasPrefix(name, "BARN_INPUT_")
}

// MergedEnv is the environment with env applied: a nil value removes the variable. A run's values aren't
// inherited: a process gets one only when env sets it.
func MergedEnv(env map[string]*string) []string {
	out := map[string]string{}
	var order []string
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		if isRunValue(k) {
			continue
		}
		if _, seen := out[k]; !seen {
			order = append(order, k)
		}
		out[k] = v
	}
	for k, v := range env {
		if v == nil {
			delete(out, k)
			continue
		}
		if _, seen := out[k]; !seen {
			order = append(order, k)
		}
		out[k] = *v
	}
	merged := make([]string, 0, len(out))
	for _, k := range order {
		if v, ok := out[k]; ok {
			merged = append(merged, k+"="+v)
		}
	}
	return merged
}

// SubprocessRunner runs real programs. Run puts the child in its own process group, writes its output to
// temp files (so a background grandchild can't hold a pipe open) and kills the whole group on a timeout
// or an interrupt. A Terminal run stays in Barn's group instead: a Ctrl-C reaches the child too, which then gets
// terminalGrace to clean up and exit before Barn kills it.
type SubprocessRunner struct{}

func (SubprocessRunner) Run(argv []string, opts Options) Completed {
	sweepOnce.Do(func() { sweepTemps(os.TempDir(), clock.Now()) })
	argv = append([]string(nil), argv...)
	out, err := os.CreateTemp("", "barn-out-")
	if err != nil {
		return osError(argv, err)
	}
	defer closeAndRemove(out)
	errf, err := os.CreateTemp("", "barn-err-")
	if err != nil {
		return osError(argv, err)
	}
	defer closeAndRemove(errf)

	cmd := command(argv, opts)
	cmd.Stdout = out
	cmd.Stderr = errf
	var in *os.File
	if opts.Stdin != nil {
		in, err = os.CreateTemp("", "barn-in-")
		if err != nil {
			return osError(argv, err)
		}
		defer closeAndRemove(in)
		if _, err := io.WriteString(in, *opts.Stdin); err != nil {
			return osError(argv, err)
		}
		if _, err := in.Seek(0, io.SeekStart); err != nil {
			return osError(argv, err)
		}
		cmd.Stdin = in
	} else {
		cmd.Stdin = os.Stdin
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: !opts.Terminal}

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)

	err = cmd.Start()
	unlink(out, errf, in)
	if err != nil {
		return osError(argv, err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	var timer <-chan time.Time
	if opts.Timeout > 0 {
		t := time.NewTimer(opts.Timeout)
		defer t.Stop()
		timer = t.C
	}
	select {
	case err := <-done:
		if opts.Terminal {
			// A Ctrl-C on the terminal reached the program too, which may end first: it still stops Barn.
			select {
			case <-interrupt:
				reraise(interrupt, os.Interrupt)
			default:
			}
		}
		return Completed{argv, exitCode(cmd, err), readAll(out), readAll(errf)}
	case <-timer:
		killGroup(cmd)
		<-done
		return Completed{argv, 124, readAll(out), "timed out after " + seconds(opts.Timeout) + "s"}
	case <-interrupt:
		ended := false
		if opts.Terminal {
			select {
			case <-done:
				ended = true
			case <-time.After(terminalGrace):
			}
		}
		if !ended {
			killGroup(cmd)
			<-done
		}
		reraise(interrupt, os.Interrupt)
		return Completed{argv, 130, readAll(out), readAll(errf)}
	}
}

// terminalGrace is how long a Terminal run's program has, after a Ctrl-C, to clean up, as git removes a clone it
// didn't finish.
const terminalGrace = 5 * time.Second

func (SubprocessRunner) Exec(argv []string, opts Options) int {
	cmd := command(argv, opts)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)

	if err := cmd.Start(); err != nil {
		code, msg := describe(err)
		fmt.Fprintf(os.Stderr, "barn: %s\n", msg)
		return code
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return exitCode(cmd, err)
	case <-interrupt:
		select {
		case err := <-done:
			reraise(interrupt, os.Interrupt)
			return exitCode(cmd, err)
		case <-time.After(250 * time.Millisecond):
		}
		_ = cmd.Process.Kill()
		<-done
		reraise(interrupt, os.Interrupt)
		return 130
	}
}

// Pick runs argv, a picker such as fzf, in this terminal: it reads opts.Stdin, its output is captured, and it draws
// on the terminal and reads keys from it itself. It uses Cwd, Env and Stdin only.
//
// A Ctrl-C is the picker's to answer, since it may be meant for a command the picker runs: Barn drops its own copy.
// It catches the signal rather than ignoring it, which the picker and its commands would inherit.
func (SubprocessRunner) Pick(argv []string, opts Options) Completed {
	argv = append([]string(nil), argv...)
	cmd := command(argv, opts)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, os.Stderr
	if opts.Stdin != nil {
		cmd.Stdin = strings.NewReader(*opts.Stdin)
	}
	cmd.WaitDelay = pickDelay

	dropped := make(chan os.Signal, 1)
	signal.Notify(dropped, os.Interrupt)
	defer signal.Stop(dropped)

	if err := cmd.Start(); err != nil {
		return osError(argv, err)
	}
	err := cmd.Wait()
	return Completed{argv, exitCode(cmd, err), DecodeReplace(out.Bytes()), ""}
}

// pickDelay is how long after a picker exits its output may stay open, held by a command it left running.
const pickDelay = time.Second

func command(argv []string, opts Options) *exec.Cmd {
	cmd := exec.Command(argv[0], argv[1:]...)
	if errors.Is(cmd.Err, exec.ErrDot) {
		cmd.Path, cmd.Err = lookAbsolute(argv[0])
	}
	cmd.Dir = opts.Cwd
	cmd.Env = MergedEnv(opts.Env)
	return cmd
}

// lookAbsolute finds name in PATH's absolute folders only, so a program in the current folder or one
// relative to it never runs through PATH.
func lookAbsolute(name string) (string, error) {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		if path, err := exec.LookPath(filepath.Join(dir, name)); err == nil {
			return path, nil
		}
	}
	return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
}

// reraise hands the signal on, as Python's KeyboardInterrupt goes up to the caller: to whoever else is
// watching for it, or, when no one is, to the default action.
func reraise(interrupt chan os.Signal, sig os.Signal) {
	signal.Stop(interrupt)
	_ = syscall.Kill(os.Getpid(), sig.(syscall.Signal))
}

func killGroup(cmd *exec.Cmd) {
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
		_ = cmd.Process.Kill()
	}
}

func exitCode(cmd *exec.Cmd, err error) int {
	if cmd.ProcessState != nil {
		if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return -int(ws.Signal())
		}
		return cmd.ProcessState.ExitCode()
	}
	if err != nil {
		return 1
	}
	return 0
}

func osError(argv []string, err error) Completed {
	code, msg := describe(err)
	return Completed{argv, code, "", msg}
}

// describe turns an OS error starting a program into its exit code (127: not found, 126: can't run) and a
// message: "claude isn't on PATH" for a program PATH lacks, else the file and the OS's reason, such as
// "/opt/x: permission denied".
func describe(err error) (int, string) {
	errno := syscall.EIO
	var name string
	var execErr *exec.Error
	var pathErr *fs.PathError
	if errors.As(err, &execErr) {
		name = execErr.Name
	} else if errors.As(err, &pathErr) {
		name = pathErr.Path
	}
	var no syscall.Errno
	switch {
	case errors.As(err, &no):
		errno = no
	case errors.Is(err, exec.ErrNotFound), errors.Is(err, fs.ErrNotExist):
		errno = syscall.ENOENT
	case errors.Is(err, fs.ErrPermission):
		errno = syscall.EACCES
	}
	code := 126
	if errno == syscall.ENOENT {
		code = 127
	}
	switch {
	case name == "":
		return code, errno.Error()
	case errors.Is(err, exec.ErrNotFound):
		return code, name + " isn't on PATH"
	}
	return code, name + ": " + errno.Error()
}

func pyQuote(s string) string {
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		return `"` + s + `"`
	}
	return "'" + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), "'", `\'`) + "'"
}

func seconds(d time.Duration) string {
	if d%time.Second == 0 {
		return strconv.FormatInt(int64(d/time.Second), 10)
	}
	return strconv.FormatFloat(d.Seconds(), 'f', -1, 64)
}

// unlink removes the temp files' names as soon as the child holds them open, so neither the prompt nor
// the output outlives the call, even when Barn is killed mid-call. Barn reads its own handles.
func unlink(files ...*os.File) {
	for _, f := range files {
		if f != nil {
			os.Remove(f.Name())
		}
	}
}

var sweepOnce sync.Once

// sweepTemps removes the barn-in-*, barn-out-* and barn-err-* files in dir that are the user's and older
// than an hour: a killed Barn left them.
func sweepTemps(dir string, now time.Time) {
	for _, pattern := range []string{"barn-in-*", "barn-out-*", "barn-err-*"} {
		found, _ := filepath.Glob(filepath.Join(dir, pattern))
		for _, path := range found {
			info, err := os.Lstat(path)
			if err != nil || !info.Mode().IsRegular() || now.Sub(info.ModTime()) <= time.Hour {
				continue
			}
			if st, ok := info.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != os.Getuid() {
				continue
			}
			os.Remove(path)
		}
	}
}

func closeAndRemove(f *os.File) {
	f.Close()
	os.Remove(f.Name())
}

func readAll(f *os.File) string {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return ""
	}
	b, _ := io.ReadAll(f)
	return DecodeReplace(b)
}

// DecodeReplace decodes UTF-8 as Python's errors="replace" does: one U+FFFD for each maximal invalid subpart.
func DecodeReplace(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	var sb strings.Builder
	for i := 0; i < len(b); {
		r, n := utf8.DecodeRune(b[i:])
		if r != utf8.RuneError || n > 1 {
			sb.Write(b[i : i+n])
			i += n
			continue
		}
		sb.WriteRune(utf8.RuneError)
		i += invalidLength(b[i:])
	}
	return sb.String()
}

func invalidLength(b []byte) int {
	lo, hi := byte(0x80), byte(0xBF)
	var need int
	switch c := b[0]; {
	case c >= 0xC2 && c <= 0xDF:
		need = 1
	case c == 0xE0:
		need, lo = 2, 0xA0
	case c == 0xED:
		need, hi = 2, 0x9F
	case c >= 0xE1 && c <= 0xEF:
		need = 2
	case c == 0xF0:
		need, lo = 3, 0x90
	case c == 0xF4:
		need, hi = 3, 0x8F
	case c >= 0xF1 && c <= 0xF3:
		need = 3
	default:
		return 1
	}
	i := 1
	for ; i <= need && i < len(b); i++ {
		l, h := byte(0x80), byte(0xBF)
		if i == 1 {
			l, h = lo, hi
		}
		if b[i] < l || b[i] > h {
			break
		}
	}
	return i
}

// Call is one call a ScriptedRunner recorded. Method is "Detach", "Converse", "Signal" or "Alive", and ""
// for Run and Exec, which Exec tells apart.
// Detach fills the three files, and Signal and Alive fill Pid (and Signal Sig) only.
type Call struct {
	Argv       []string
	Cwd        string
	Env        map[string]*string
	Stdin      *string
	Exec       bool
	Timeout    time.Duration
	Method     string
	StdinFile  string
	StdoutFile string
	StderrFile string
	Pid        int
	Sig        syscall.Signal
}

// ScriptedRunner is a Runner for tests: it answers each call from Script, matched on the argv's start, and
// records the calls.
//
// Script maps an argv prefix, its words joined by single spaces, to the replies used in turn (the last one
// repeats). An argv with no matching prefix gets returncode 127. Run, Exec and Converse use Script, and
// Converse keeps the stdout lines up to the first that until accepts.
//
// Detaches are Detach's replies in turn (the last one repeats), and Detach fails when there are none. Running
// maps a pid to Alive's answers in turn (the last one repeats), and a pid not in it isn't alive.
type ScriptedRunner struct {
	Script   map[string][]Completed
	Detaches []Detached
	Exits    map[int]int
	// Lenient answers a command with no scripted reply with exit 127, as a missing program would. Without it,
	// such a command panics, so the test that sent it fails.
	Lenient bool
	Running map[int][]bool
	Calls   []Call
	// SignalErr is what each Signal returns, nil by default.
	SignalErr error
	mu        sync.Mutex
}

func (r *ScriptedRunner) answer(argv []string) Completed {
	argv = append([]string(nil), argv...)
	best, bestLen := "", -1
	for key := range r.Script {
		prefix := strings.Split(key, " ")
		if key == "" {
			prefix = nil
		}
		if len(prefix) <= len(argv) && len(prefix) > bestLen && slices.Equal(argv[:len(prefix)], prefix) {
			best, bestLen = key, len(prefix)
		}
	}
	replies := r.Script[best]
	if bestLen < 0 || len(replies) == 0 {
		if !r.Lenient {
			panic(fmt.Sprintf("ScriptedRunner: no scripted reply for %s", pyList(argv)))
		}
		return Completed{argv, 127, "", fmt.Sprintf("no scripted reply for %s", pyList(argv))}
	}
	done := replies[0]
	if len(replies) > 1 {
		r.Script[best] = replies[1:]
	}
	return Completed{argv, done.Returncode, done.Stdout, done.Stderr}
}

func (r *ScriptedRunner) Run(argv []string, opts Options) Completed {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Calls = append(r.Calls, Call{Argv: append([]string(nil), argv...), Cwd: opts.Cwd, Env: copyEnv(opts.Env),
		Stdin: opts.Stdin, Timeout: opts.Timeout})
	return r.answer(argv)
}

func (r *ScriptedRunner) Exec(argv []string, opts Options) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Calls = append(r.Calls, Call{Argv: append([]string(nil), argv...), Cwd: opts.Cwd, Env: copyEnv(opts.Env),
		Exec: true})
	return r.answer(argv).Returncode
}

func (r *ScriptedRunner) Detach(argv []string, opts DetachOptions) (Detached, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Calls = append(r.Calls, Call{Argv: append([]string(nil), argv...), Cwd: opts.Cwd, Env: copyEnv(opts.Env),
		Method: "Detach", StdinFile: opts.StdinFile, StdoutFile: opts.StdoutFile, StderrFile: opts.StderrFile})
	if len(r.Detaches) == 0 {
		return Detached{}, fmt.Errorf("no scripted detach for %s", pyList(argv))
	}
	d := r.Detaches[0]
	if len(r.Detaches) > 1 {
		r.Detaches = r.Detaches[1:]
	}
	return d, nil
}

func (r *ScriptedRunner) Converse(argv []string, opts Options, until func(line string) bool) Completed {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Calls = append(r.Calls, Call{Argv: append([]string(nil), argv...), Cwd: opts.Cwd, Env: copyEnv(opts.Env),
		Stdin: opts.Stdin, Timeout: opts.Timeout, Method: "Converse"})
	done := r.answer(argv)
	if until == nil {
		return done
	}
	var kept strings.Builder
	for _, line := range strings.SplitAfter(done.Stdout, "\n") {
		kept.WriteString(line)
		if line != "" && until(strings.TrimSuffix(line, "\n")) {
			return Completed{done.Argv, 0, kept.String(), done.Stderr}
		}
	}
	return done
}

func (r *ScriptedRunner) Signal(pid int, sig syscall.Signal) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Calls = append(r.Calls, Call{Method: "Signal", Pid: pid, Sig: sig})
	return r.SignalErr
}

func (r *ScriptedRunner) Alive(pid int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Calls = append(r.Calls, Call{Method: "Alive", Pid: pid})
	answers := r.Running[pid]
	if len(answers) == 0 {
		return false
	}
	alive := answers[0]
	if len(answers) > 1 {
		r.Running[pid] = answers[1:]
	}
	return alive
}

func copyEnv(env map[string]*string) map[string]*string {
	out := make(map[string]*string, len(env))
	for k, v := range env {
		out[k] = v
	}
	return out
}

func pyList(argv []string) string {
	quoted := make([]string, len(argv))
	for i, a := range argv {
		quoted[i] = pyQuote(a)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// ExitCode is the scripted exit code of pid, from Exits.
func (r *ScriptedRunner) ExitCode(pid int) (int, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	code, ok := r.Exits[pid]
	return code, ok
}
