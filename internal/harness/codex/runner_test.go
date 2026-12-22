package codex

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

const (
	threadID1 = "01a28e84-88e5-7082-8259-5175de5a83da"
	threadID2 = "01a28e91-5b0c-7d21-9e4a-0c3f6e2b7a19"
	pid       = 4242
	started   = "Sat Dec 19 10:00:00 2026"
)

func ok(stdout string) []run.Completed { return []run.Completed{{Stdout: stdout}} }

func fail(stdout, stderr string, code int) []run.Completed {
	return []run.Completed{{Returncode: code, Stdout: stdout, Stderr: stderr}}
}

func fixtures(t *testing.T) *model.Dict {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "codex.json"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := model.LoadsDict(string(b))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// lines is a fixture's list of lines as one output, each ending in a newline.
func lines(t *testing.T, key string) string {
	t.Helper()
	var out strings.Builder
	for _, line := range fixtures(t).Get(key).([]any) {
		out.WriteString(line.(string) + "\n")
	}
	return out.String()
}

// forkLines is what `codex exec fork` prints: exec_json_stdout's shape, under a new thread id.
func forkLines(t *testing.T) string {
	t.Helper()
	return strings.ReplaceAll(lines(t, "exec_json_stdout"), threadID1, threadID2)
}

func result(t *testing.T, key string) *model.Dict {
	t.Helper()
	return fixtures(t).Get(key).(*model.Dict)
}

// output is what one detached codex process writes to its log files.
type output struct{ stdout, stderr string }

// recorder is a ScriptedRunner whose Detach also writes the recorded output to the process's log files,
// each in turn (the last one repeats) or, when outputFor is set, the one it gives for the argv, and, as
// Codex does, the session's rollout file under CODEX_HOME unless noRollout is set. A pid it SIGKILLed is
// gone, to ps, until a Detach starts it again.
type recorder struct {
	*run.ScriptedRunner
	outputs   []output
	outputFor func(argv []string) output
	noRollout bool
	killed    map[int]bool
	// stdins is what each process read on stdin, by its stdin file, and stdinModes that file's mode, both
	// taken when Detach starts it: Barn removes the file right after.
	stdins     map[string]string
	stdinModes map[string]os.FileMode
	// emptyCwd tells whether Converse's working folder was there and empty when it started.
	emptyCwd bool
}

func (r *recorder) Converse(argv []string, opts run.Options, until func(line string) bool) run.Completed {
	if opts.Cwd != "" {
		entries, err := os.ReadDir(opts.Cwd)
		r.emptyCwd = err == nil && len(entries) == 0
	}
	return r.ScriptedRunner.Converse(argv, opts, until)
}

func (r *recorder) Run(argv []string, opts run.Options) run.Completed {
	done := r.ScriptedRunner.Run(argv, opts)
	if len(argv) == 5 && strings.Join(argv[:4], " ") == "ps -o lstart= -p" && r.killed[atoi(argv[4])] {
		return run.Completed{Argv: argv, Returncode: 1}
	}
	return done
}

func (r *recorder) Signal(pid int, sig syscall.Signal) error {
	if sig == syscall.SIGKILL {
		if r.killed == nil {
			r.killed = map[int]bool{}
		}
		r.killed[max(pid, -pid)] = true
	}
	return r.ScriptedRunner.Signal(pid, sig)
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func newRecorder(script map[string][]run.Completed) *recorder {
	if script == nil {
		script = map[string][]run.Completed{}
	}
	if _, found := script["ps -o lstart= -p"]; !found {
		script["ps -o lstart= -p"] = ok(started + "\n")
	}
	if _, found := script["ps -o pid= -g"]; !found {
		script["ps -o pid= -g"] = fail("", "", 1)
	}
	return &recorder{ScriptedRunner: &run.ScriptedRunner{
		Script:   script,
		Detaches: []run.Detached{{Pid: pid, StartedAt: started}},
		Running:  map[int][]bool{},
	}}
}

func (r *recorder) Detach(argv []string, opts run.DetachOptions) (run.Detached, error) {
	d, err := r.ScriptedRunner.Detach(argv, opts)
	if err != nil {
		return d, err
	}
	delete(r.killed, d.Pid)
	if opts.StdinFile != "" {
		b, err := os.ReadFile(opts.StdinFile)
		info, serr := os.Stat(opts.StdinFile)
		if err != nil || serr != nil {
			return run.Detached{}, fmt.Errorf("stdin file: %v %v", err, serr)
		}
		if r.stdins == nil {
			r.stdins, r.stdinModes = map[string]string{}, map[string]os.FileMode{}
		}
		r.stdins[opts.StdinFile], r.stdinModes[opts.StdinFile] = string(b), info.Mode().Perm()
	}
	out := output{}
	if r.outputFor != nil {
		out = r.outputFor(argv)
	} else if len(r.outputs) > 0 {
		out = r.outputs[0]
		if len(r.outputs) > 1 {
			r.outputs = r.outputs[1:]
		}
	}
	for path, text := range map[string]string{opts.StdoutFile: out.stdout, opts.StderrFile: out.stderr} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			return run.Detached{}, err
		}
	}
	if id, _ := threadID(out.stdout); id != "" && !r.noRollout && opts.Env["CODEX_HOME"] != nil {
		if err := writeRollout(*opts.Env["CODEX_HOME"], id); err != nil {
			return run.Detached{}, err
		}
	}
	return d, nil
}

// writeRollout writes the rollout file Codex keeps for the session id under codexHome.
func writeRollout(codexHome, id string) error {
	dir := filepath.Join(codexHome, "sessions", "2026", "12", "19")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "rollout-2026-12-19T10-00-00-"+id+".jsonl"), []byte("{}\n"), 0o600)
}

// calls are the recorded calls of one method: "" for Run.
func (r *recorder) calls(method string) []run.Call {
	var out []run.Call
	for _, c := range r.Calls {
		if c.Method == method && !c.Exec {
			out = append(out, c)
		}
	}
	return out
}

func (r *recorder) signals() []string {
	var out []string
	for _, c := range r.calls("Signal") {
		out = append(out, fmt.Sprintf("%d %s", c.Pid, sigName(c.Sig)))
	}
	return out
}

func (r *recorder) stdinOf(t *testing.T, c run.Call) string {
	t.Helper()
	text, ok := r.stdins[c.StdinFile]
	if !ok {
		t.Fatalf("no stdin file for %q", c.Argv)
	}
	return text
}

func sigName(sig syscall.Signal) string {
	switch sig {
	case syscall.SIGTERM:
		return "TERM"
	case syscall.SIGKILL:
		return "KILL"
	}
	return sig.String()
}

type env struct {
	home, tmp string
	account   model.Account
}

func setup(t *testing.T) env {
	t.Helper()
	home := testutil.Isolated(t)
	return env{
		home:    home,
		tmp:     t.TempDir(),
		account: model.Account{Harness: "codex", Name: "work", ConfigDir: filepath.Join(home, ".codex")},
	}
}

func (e env) adapter(r *recorder, settings map[string]any) *Codex {
	if settings == nil {
		settings = map[string]any{}
	}
	return New(settings, r, filepath.Join(e.tmp, "state"))
}

func envStr(m map[string]*string) string {
	var parts []string
	for k, v := range m {
		if v == nil {
			parts = append(parts, k+"=<removed>")
		} else {
			parts = append(parts, k+"="+*v)
		}
	}
	sort.Strings(parts)
	return "{" + strings.Join(parts, ", ") + "}"
}

func callStr(c run.Call) string {
	return fmt.Sprintf("%q env=%s timeout=%v", c.Argv, envStr(c.Env), c.Timeout)
}

func call(argv []string, env map[string]*string, timeout time.Duration) string {
	return callStr(run.Call{Argv: argv, Env: env, Timeout: timeout})
}

func checkCalls(t *testing.T, r *recorder, want ...string) {
	t.Helper()
	var got []string
	for _, c := range r.calls("") {
		got = append(got, callStr(c))
	}
	if !slices.Equal(got, want) {
		t.Errorf("calls:\n got %q\nwant %q", got, want)
	}
}

func homeEnv(dir string, extra ...string) map[string]*string {
	m := map[string]*string{"CODEX_HOME": &dir}
	for i := 0; i < len(extra); i += 2 {
		m[extra[i]] = &extra[i+1]
	}
	return m
}

func checkErr(t *testing.T, err error, code, message string) {
	t.Helper()
	var e *errs.Error
	if !errors.As(err, &e) || e.Code != code || e.Message != message {
		t.Errorf("error %v, want %s %s", err, code, message)
	}
}
