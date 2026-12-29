package grok

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

const (
	sessionID = "e0d35343-951e-4cdd-848c-974ffa55f061"
	pid       = 4242
	started   = "Sat Dec 19 14:00:00 2026"
)

func ok(stdout string) []run.Completed { return []run.Completed{{Stdout: stdout}} }

func fixtures(t *testing.T) *model.Dict {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "grok.json"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := model.LoadsDict(string(b))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func fixture(t *testing.T, key string) string {
	t.Helper()
	f := fixtures(t)
	if strings.HasPrefix(key, "whoami_") {
		return f.Get(key).(*model.Dict).Get("stdout").(string)
	}
	return f.Get(key).(string)
}

// quick makes the early-exit watch one Alive call, and fixes the session id.
func quick(t *testing.T) {
	t.Helper()
	oldWait, oldPoll, oldID := earlyExit, poll, newID
	earlyExit, poll = 0, time.Millisecond
	newID = func() (string, error) { return sessionID, nil }
	t.Cleanup(func() { earlyExit, poll, newID = oldWait, oldPoll, oldID })
}

type env struct {
	home, folder, state string
	account             model.Account
}

func setup(t *testing.T) env {
	t.Helper()
	home := testutil.Isolated(t)
	quick(t)
	tmp := t.TempDir()
	return env{
		home:    home,
		folder:  filepath.Join(tmp, "task"),
		state:   filepath.Join(tmp, "state"),
		account: model.Account{Harness: "grok", Name: "work", ConfigDir: "~/.grok-work"},
	}
}

func adapter(e env, runner run.Runner) *Grok {
	return New(map[string]any{}, runner, e.state)
}

// logRunner is a ScriptedRunner whose Detach, as grok does, reads the prompt from its stdin file and writes
// the recorded output to the log files. stdins and stdinModes are each Detach's stdin text and file mode.
type logRunner struct {
	*run.ScriptedRunner
	stdout, stderr string
	stdins         []string
	stdinModes     []os.FileMode
}

func logged(r *run.ScriptedRunner, stdout, stderr string) *logRunner {
	return &logRunner{ScriptedRunner: r, stdout: stdout, stderr: stderr}
}

func (r *logRunner) Detach(argv []string, opts run.DetachOptions) (run.Detached, error) {
	d, err := r.ScriptedRunner.Detach(argv, opts)
	if err != nil {
		return d, err
	}
	if opts.StdinFile != "" {
		b, err := os.ReadFile(opts.StdinFile)
		if err != nil {
			return run.Detached{}, err
		}
		info, err := os.Stat(opts.StdinFile)
		if err != nil {
			return run.Detached{}, err
		}
		r.stdins, r.stdinModes = append(r.stdins, string(b)), append(r.stdinModes, info.Mode().Perm())
	}
	for path, text := range map[string]string{opts.StdoutFile: r.stdout, opts.StderrFile: r.stderr} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			return run.Detached{}, err
		}
	}
	return d, nil
}

// stateFiles are the files and folders left under the cache folder's sessions folder.
func stateFiles(e env) []string {
	var files []string
	sessions := filepath.Join(e.state, "sessions")
	filepath.WalkDir(e.state, func(path string, d fs.DirEntry, err error) error {
		if err == nil && path != e.state && path != sessions {
			files = append(files, path)
		}
		return nil
	})
	return files
}

func launchRunner(alive ...bool) *run.ScriptedRunner {
	return &run.ScriptedRunner{
		Script:   map[string][]run.Completed{"ps": ok(started + "\n")},
		Detaches: []run.Detached{{Pid: pid, StartedAt: started}},
		Running:  map[int][]bool{pid: alive},
	}
}

// ended ends the run Barn launched, so its session can resume, and gives the resume a process of its own.
func ended(r *run.ScriptedRunner) {
	r.Running[pid], r.Running[pid+1] = []bool{false}, []bool{true}
	r.Detaches = []run.Detached{{Pid: pid + 1, StartedAt: started}}
}

func spec(e env, prompt string) model.LaunchSpec {
	return model.LaunchSpec{Account: e.account, Folder: e.folder, Prompt: prompt, Name: "fix-auth"}
}

func code(t *testing.T, err error) string {
	t.Helper()
	e, ok := err.(*errs.Error)
	if !ok {
		t.Fatalf("not a barn error: %v", err)
	}
	return e.Code
}

func detaches(r *run.ScriptedRunner) []run.Call {
	var out []run.Call
	for _, c := range r.Calls {
		if c.Method == "Detach" {
			out = append(out, c)
		}
	}
	return out
}

func grokHome(t *testing.T, c run.Call, want string) {
	t.Helper()
	if v := c.Env["GROK_HOME"]; v == nil || *v != want {
		t.Fatalf("GROK_HOME %v, want %s", v, want)
	}
}

func TestProbeSignedIn(t *testing.T) {
	e := setup(t)
	r := &run.ScriptedRunner{Script: map[string][]run.Completed{
		"grok --version": ok(fixture(t, "version_stdout")),
		"grok whoami":    ok(fixture(t, "whoami_signed_in")),
	}}
	p, err := adapter(e, r).Probe(e.account)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Installed || p.SignedIn == nil || !*p.SignedIn || p.Version != "2.0.15" || p.Detail != "" {
		t.Fatalf("%+v", p)
	}
	if !p.Capabilities["stop"] || !p.Capabilities["resume"] || p.Capabilities["usage"] || p.Capabilities["events"] || len(p.EventKinds) != 0 {
		t.Fatalf("%+v", p)
	}
	if len(r.Calls) != 2 || !slices.Equal(r.Calls[1].Argv, []string{"grok", "whoami", "--format", "json"}) {
		t.Fatalf("%+v", r.Calls)
	}
	for _, c := range r.Calls {
		grokHome(t, c, filepath.Join(e.home, ".grok-work"))
		if c.Timeout != 30*time.Second {
			t.Fatal(c.Timeout)
		}
	}
}

func TestProbeSignedOutExitsZeroSoStatusDecides(t *testing.T) {
	e := setup(t)
	r := &run.ScriptedRunner{Script: map[string][]run.Completed{
		"grok --version": ok(fixture(t, "version_stdout")),
		"grok whoami":    ok(fixture(t, "whoami_signed_out")),
	}}
	p, _ := adapter(e, r).Probe(e.account)
	if !p.Installed || p.SignedIn == nil || *p.SignedIn {
		t.Fatalf("%+v", p)
	}
}

func TestProbeUnreadableWhoamiCantTell(t *testing.T) {
	e := setup(t)
	r := &run.ScriptedRunner{Script: map[string][]run.Completed{
		"grok --version": ok(fixture(t, "version_stdout")),
		"grok whoami":    {{Returncode: 1, Stderr: "boom"}},
	}}
	p, _ := adapter(e, r).Probe(e.account)
	if !p.Installed || p.SignedIn != nil {
		t.Fatalf("%+v", p)
	}
}

func TestProbeNotInstalled(t *testing.T) {
	e := setup(t)
	for stderr, detail := range map[string]string{"": "not installed", "\n  grok: broken\nmore": "grok: broken"} {
		r := &run.ScriptedRunner{Script: map[string][]run.Completed{"grok --version": {{Returncode: 127, Stderr: stderr}}}}
		p, _ := adapter(e, r).Probe(e.account)
		if p.Installed || p.SignedIn != nil || p.Detail != detail || !p.Capabilities["stop"] {
			t.Fatalf("%+v", p)
		}
		if len(r.Calls) != 1 {
			t.Fatal(r.Calls)
		}
	}
}

func TestLaunchDetachesGrokWithThePromptOnStdinAndAChosenID(t *testing.T) {
	e := setup(t)
	r := logged(launchRunner(true), "", "")
	s := spec(e, "-starts with a dash")
	s.Args = []string{"--model", "grok-4.7"}
	s.Env = map[string]string{"BARN_TASK": "fix-auth"}
	ref, err := adapter(e, r).Launch(s)
	if err != nil {
		t.Fatal(err)
	}
	d := detaches(r.ScriptedRunner)
	if len(d) != 1 {
		t.Fatal(r.Calls)
	}
	want := []string{"grok", "--prompt-file", "/dev/stdin", "--output-format", "json", "-s", sessionID, "--cwd", e.folder, "--model", "grok-4.7"}
	if !slices.Equal(d[0].Argv, want) {
		t.Fatalf("%q", d[0].Argv)
	}
	dir := filepath.Dir(d[0].StdinFile)
	if filepath.Dir(dir) != filepath.Join(e.state, "sessions") || d[0].Cwd != e.folder ||
		d[0].StdoutFile != filepath.Join(dir, "stdout.log") || d[0].StderrFile != filepath.Join(dir, "stderr.log") {
		t.Fatalf("%+v", d[0])
	}
	grokHome(t, d[0], filepath.Join(e.home, ".grok-work"))
	if v := d[0].Env["BARN_TASK"]; v == nil || *v != "fix-auth" {
		t.Fatal(d[0].Env)
	}
	if !slices.Equal(r.stdins, []string{"-starts with a dash"}) || r.stdinModes[0] != 0o600 {
		t.Fatalf("%q %v", r.stdins, r.stdinModes)
	}
	if ref.Harness != "grok" || ref.Account != "work" || ref.ID != sessionID || !ref.StartedAt.Equal(clock.Now()) {
		t.Fatalf("%s", model.Dumps(ref.ToDict()))
	}
	wantExtra := `{"config_dir": "~/.grok-work", "pid": 4242, "started": "Sat Dec 19 14:00:00 2026"}`
	if got := model.Dumps(ref.Extra); got != wantExtra {
		t.Fatal(got)
	}
	for _, c := range r.Calls {
		if c.Method == "" {
			t.Fatalf("argv in a Run: %q", c.Argv)
		}
		if slices.Contains(c.Argv, s.Prompt) {
			t.Fatal("prompt in argv")
		}
	}
}

func TestLaunchChoosesANewUUID4(t *testing.T) {
	seen := map[string]bool{}
	re := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	for range 50 {
		id, err := uuid4()
		if err != nil || !re.MatchString(id) || seen[id] {
			t.Fatal(id, err)
		}
		seen[id] = true
	}
}

func TestLaunchWatchesForAnEarlyExit(t *testing.T) {
	e := setup(t)
	earlyExit, poll = 3*time.Millisecond, time.Millisecond
	r := launchRunner(true, true, true, true, false)
	if _, err := adapter(e, r).Launch(spec(e, "go")); err != nil {
		t.Fatal(err)
	}
	alive := 0
	for _, c := range r.Calls {
		if c.Method == "Alive" {
			alive++
			if c.Pid != pid {
				t.Fatal(c.Pid)
			}
		}
	}
	if alive != 4 {
		t.Fatal(alive)
	}
}

func TestLaunchThatEndsAtOnceIsE014WithGroksStderr(t *testing.T) {
	e := setup(t)
	earlyExit, poll = 5*time.Millisecond, time.Millisecond
	r := logged(launchRunner(true, false), fixture(t, "stopped_before_first_turn_stdout"), "\nError: not logged in\nrun grok login\n")
	_, err := adapter(e, r).Launch(spec(e, "go"))
	if code(t, err) != "E014" || err.(*errs.Error).Message != "launch on grok:work failed: Error: not logged in" {
		t.Fatal(err)
	}
}

func TestLaunchThatEndsAtOnceWithNoStderr(t *testing.T) {
	e := setup(t)
	_, err := adapter(e, launchRunner(false)).Launch(spec(e, "go"))
	if code(t, err) != "E014" || err.(*errs.Error).Message != "launch on grok:work failed: grok exited at once" {
		t.Fatal(err)
	}
}

func TestLaunchThatEndsAtOnceGivesItsExitCode(t *testing.T) {
	e := setup(t)
	r := launchRunner(false)
	r.Exits = map[int]int{pid: 3}
	_, err := adapter(e, r).Launch(spec(e, "go"))
	if code(t, err) != "E014" || err.(*errs.Error).Message != "launch on grok:work failed: grok exited with code 3" {
		t.Fatal(err)
	}
}

// A run that wrote a successful final JSON but exited non-zero failed all the same.
func TestAFinishedTurnThatExitsNonZeroFails(t *testing.T) {
	e := setup(t)
	r := launchRunner(false)
	r.Exits = map[int]int{pid: 1}
	_, err := adapter(e, logged(r, fixture(t, "single_turn_json_stdout"), "")).Launch(spec(e, "go"))
	if code(t, err) != "E014" || err.(*errs.Error).Message != "launch on grok:work failed: grok exited with code 1" {
		t.Fatal(err)
	}
	r = launchRunner(false)
	r.Exits = map[int]int{pid: 0}
	if _, err := adapter(e, logged(r, fixture(t, "single_turn_json_stdout"), "")).Launch(spec(e, "go")); err != nil {
		t.Fatal(err)
	}
}

func TestLaunchThatAlreadyFinishedItsTurnIsFine(t *testing.T) {
	e := setup(t)
	ref, err := adapter(e, logged(launchRunner(false), fixture(t, "single_turn_json_stdout"), "some warning\n")).Launch(spec(e, "go"))
	if err != nil || ref.ID != sessionID {
		t.Fatal(err)
	}
}

func TestLaunchThatCantStartIsE014(t *testing.T) {
	e := setup(t)
	r := &run.ScriptedRunner{}
	_, err := adapter(e, r).Launch(spec(e, "go"))
	if code(t, err) != "E014" || !strings.HasPrefix(err.(*errs.Error).Message, "launch on grok:work failed: no scripted detach for ['grok', '--prompt-file'") {
		t.Fatal(err)
	}
}

func TestAttachArgvSetsTheAccountsGrokHome(t *testing.T) {
	e := setup(t)
	g := adapter(e, &run.ScriptedRunner{})
	ref := model.SessionRef{Harness: "grok", Account: "work", ID: sessionID, Extra: model.NewDict("config_dir", "~/.grok")}
	want := []string{"env", "GROK_HOME=" + filepath.Join(e.home, ".grok"), "grok", "-r", sessionID}
	if got := g.AttachArgv(ref); !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
	ref.Extra = model.NewDict()
	if got := g.AttachArgv(ref); !slices.Equal(got, []string{"grok", "-r", sessionID}) {
		t.Fatalf("%q", got)
	}
}

func roundTrip(t *testing.T, ref model.SessionRef) model.SessionRef {
	t.Helper()
	d, err := model.LoadsDict(model.Dumps(ref.Extra))
	if err != nil {
		t.Fatal(err)
	}
	ref.Extra = d
	return ref
}

func signals(r *run.ScriptedRunner) []run.Call {
	var out []run.Call
	for _, c := range r.Calls {
		if c.Method == "Signal" {
			out = append(out, c)
		}
	}
	return out
}

func TestStopEndsTheProcessGroupItStarted(t *testing.T) {
	e := setup(t)
	r := launchRunner(true, false)
	g := adapter(e, r)
	ref, err := g.Launch(spec(e, "go"))
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Stop(roundTrip(t, ref)); err != nil {
		t.Fatal(err)
	}
	sig := signals(r)
	if len(sig) != 2 || sig[0].Pid != -pid || sig[0].Sig != syscall.SIGTERM || sig[1].Pid != -pid || sig[1].Sig != syscall.SIGKILL {
		t.Fatalf("%+v", sig)
	}
	var ps []string
	for _, c := range r.Calls {
		if c.Method == "" {
			ps = c.Argv
		}
	}
	if !slices.Equal(ps, []string{"ps", "-o", "lstart=", "-p", "4242"}) {
		t.Fatal(ps)
	}
}

func TestStopLeavesAReusedPidAlone(t *testing.T) {
	e := setup(t)
	for _, now := range []string{"Sat Dec 19 15:00:00 2026\n", ""} {
		r := &run.ScriptedRunner{Script: map[string][]run.Completed{"ps": {{Stdout: now, Returncode: map[bool]int{true: 1, false: 0}[now == ""]}}}}
		ref := model.SessionRef{Harness: "grok", Account: "work", ID: sessionID, Extra: model.NewDict("config_dir", "~/.grok", "pid", pid, "started", started)}
		if err := adapter(e, r).Stop(ref); err != nil {
			t.Fatal(err)
		}
		if len(signals(r)) != 0 {
			t.Fatal(r.Calls)
		}
	}
}

func TestStopWithNoPidIsAlreadyStopped(t *testing.T) {
	e := setup(t)
	r := &run.ScriptedRunner{}
	ref := model.SessionRef{Harness: "grok", Account: "work", ID: sessionID, Extra: model.NewDict("config_dir", "~/.grok")}
	if err := adapter(e, r).Stop(ref); err != nil || len(r.Calls) != 0 {
		t.Fatal(err, r.Calls)
	}
}

// Resume never copies a session or doubles up on one: a session whose process still runs is refused before
// anything starts.
func TestResumeRefusesASessionThatStillRuns(t *testing.T) {
	e := setup(t)
	r := logged(launchRunner(true), "", "")
	g := adapter(e, r)
	ref, err := g.Launch(spec(e, "first"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.Resume(roundTrip(t, ref), spec(e, "go on")); !errors.Is(err, harness.ErrRunning) {
		t.Fatal(err)
	}
	if d := detaches(r.ScriptedRunner); len(d) != 1 {
		t.Fatalf("%d sessions started", len(d))
	}
}

// Resume refuses when ps can't tell whether the session's process still runs.
func TestResumeRefusesWhenPsFails(t *testing.T) {
	e := setup(t)
	r := logged(launchRunner(true), "", "")
	g := adapter(e, r)
	ref, err := g.Launch(spec(e, "first"))
	if err != nil {
		t.Fatal(err)
	}
	r.Script["ps"] = []run.Completed{{Returncode: 2, Stderr: "ps: boom"}}
	_, err = g.Resume(roundTrip(t, ref), spec(e, "go on"))
	if code(t, err) != "E008" {
		t.Fatal(err)
	}
	if d := detaches(r.ScriptedRunner); len(d) != 1 {
		t.Fatalf("%d sessions started", len(d))
	}
}

func TestResumeKeepsTheIDAndUsesANewRunFolder(t *testing.T) {
	e := setup(t)
	r := logged(launchRunner(true), "", "")
	r.Detaches = []run.Detached{{Pid: pid, StartedAt: started}, {Pid: pid + 1, StartedAt: "Sat Dec 19 14:05:00 2026"}}
	r.Running[pid+1] = []bool{true}
	g := adapter(e, r)
	ref, err := g.Launch(spec(e, "first"))
	if err != nil {
		t.Fatal(err)
	}
	r.Running[pid] = []bool{false}
	s := spec(e, "Continue where the last session stopped.")
	s.Args = []string{"--model", "grok-4.7"}
	resumed, err := g.Resume(roundTrip(t, ref), s)
	if err != nil {
		t.Fatal(err)
	}
	d := detaches(r.ScriptedRunner)
	want := []string{"grok", "-r", sessionID, "--prompt-file", "/dev/stdin", "--output-format", "json", "--cwd", e.folder, "--model", "grok-4.7"}
	if len(d) != 2 || !slices.Equal(d[1].Argv, want) {
		t.Fatalf("%q", d[len(d)-1].Argv)
	}
	if d[1].StdoutFile == d[0].StdoutFile || d[1].Cwd != e.folder {
		t.Fatalf("%+v", d[1])
	}
	grokHome(t, d[1], filepath.Join(e.home, ".grok-work"))
	if !slices.Equal(r.stdins, []string{"first", s.Prompt}) {
		t.Fatalf("%q", r.stdins)
	}
	if resumed.ID != sessionID || resumed.Harness != "grok" || resumed.Account != "work" {
		t.Fatalf("%s", model.Dumps(resumed.ToDict()))
	}
	if resumed.Extra.Get("pid") != pid+1 || resumed.Extra.Get("started") != "Sat Dec 19 14:05:00 2026" || resumed.Extra.Has("log") {
		t.Fatal(model.Dumps(resumed.Extra))
	}
}

func TestResumeFromAnotherFolderReadsJSONFromTheFirstBrace(t *testing.T) {
	e := setup(t)
	ref := model.SessionRef{Harness: "grok", Account: "work", ID: sessionID, Extra: model.NewDict()}
	resumed, err := adapter(e, logged(launchRunner(false), fixture(t, "resume_from_other_folder_stdout"), "")).Resume(ref, spec(e, "here"))
	if err != nil || resumed.ID != sessionID {
		t.Fatal(err)
	}
	if d := jsonFrom(fixture(t, "resume_from_other_folder_stdout")); d == nil || d.Get("sessionId") != sessionID {
		t.Fatal(d)
	}
}

func TestResumeKeepsTheIDEvenWhenGrokStartsANewSession(t *testing.T) {
	e := setup(t)
	ref := model.SessionRef{Harness: "grok", Account: "work", ID: sessionID, Extra: model.NewDict()}
	resumed, err := adapter(e, logged(launchRunner(false), fixture(t, "resume_of_unfinished_session_stdout"), "")).Resume(ref, spec(e, "resumed"))
	if err != nil || resumed.ID != sessionID {
		t.Fatal(resumed.ID, err)
	}
}

func TestResumeThatEndsAtOnceIsE014(t *testing.T) {
	e := setup(t)
	ref := model.SessionRef{Harness: "grok", Account: "work", ID: sessionID, Extra: model.NewDict()}
	_, err := adapter(e, logged(launchRunner(false), "", "Error: no such session\n")).Resume(ref, spec(e, "again"))
	if code(t, err) != "E014" || err.(*errs.Error).Message != "launch on grok:work failed: Error: no such session" {
		t.Fatal(err)
	}
}

func TestResumeWithoutAnIDIsE010(t *testing.T) {
	e := setup(t)
	_, err := adapter(e, launchRunner(true)).Resume(model.SessionRef{Harness: "grok", Account: "work", Extra: model.NewDict()}, spec(e, "x"))
	if code(t, err) != "E010" || err.(*errs.Error).Message != "grok can't resume this session" {
		t.Fatal(err)
	}
}

func TestJSONFrom(t *testing.T) {
	for text, want := range map[string]bool{
		"":                      false,
		"notice only\n":         false,
		"notice\n{\"a\": 1}\n":  true,
		"{\"a\": 1}":            true,
		"{broken\n":             false,
		"  {\"indented\": 1}\n": false,
	} {
		if got := jsonFrom(text) != nil; got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}

func TestGrokIsAHarnessWithStopAndResume(t *testing.T) {
	var h harness.Harness = New(nil, &run.ScriptedRunner{}, t.TempDir())
	p := &model.Probe{Capabilities: map[string]bool{"stop": true, "resume": true}}
	if h.Name() != "grok" || !harness.Can(h, "stop", p) || !harness.Can(h, "resume", p) || harness.Can(h, "send", nil) || harness.Can(h, "usage", nil) || harness.Can(h, "events", nil) {
		t.Fatal("capabilities")
	}
}
