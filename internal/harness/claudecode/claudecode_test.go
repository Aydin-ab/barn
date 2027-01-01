package claudecode

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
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
	sessionID     = "46457969-e64c-45cb-a2f5-9edf1f6d64d9"
	copySessionID = "68c6a4d0-1b2c-4d3e-8f40-5a6b7c8d9e0f"
)

func ok(stdout string) []run.Completed { return []run.Completed{{Stdout: stdout}} }

func fail(stdout, stderr string, code int) []run.Completed {
	return []run.Completed{{Returncode: code, Stdout: stdout, Stderr: stderr}}
}

func fixtures(t *testing.T) *model.Dict {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "claude_code.json"))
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
	switch v := fixtures(t).Get(key).(type) {
	case string:
		return v
	default:
		return model.Dumps(v)
	}
}

type env struct {
	home, tmp string
	second    model.Account
	def       model.Account
}

func setup(t *testing.T) env {
	t.Helper()
	home := testutil.Isolated(t)
	return env{
		home:   home,
		tmp:    t.TempDir(),
		second: model.Account{Harness: "claude-code", Name: "second", ConfigDir: filepath.Join(home, ".config", "claude-second")},
		def:    model.Account{Harness: "claude-code", Name: "work", ConfigDir: filepath.Join(home, ".claude")},
	}
}

func adapter(script map[string][]run.Completed, e env) (*ClaudeCode, *run.ScriptedRunner) {
	runner := &run.ScriptedRunner{Script: script}
	return New(map[string]any{}, runner, filepath.Join(e.tmp, "state")), runner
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
	s := fmt.Sprintf("%q cwd=%q env=%s timeout=%v", c.Argv, c.Cwd, envStr(c.Env), c.Timeout)
	if c.Stdin != nil && *c.Stdin != "" {
		s += fmt.Sprintf(" stdin=%q", *c.Stdin)
	}
	return s
}

func call(argv []string, cwd string, env map[string]*string, timeout time.Duration) string {
	return callStr(run.Call{Argv: argv, Cwd: cwd, Env: env, Timeout: timeout})
}

func callIn(argv []string, cwd string, env map[string]*string, timeout time.Duration, stdin string) string {
	return callStr(run.Call{Argv: argv, Cwd: cwd, Env: env, Timeout: timeout, Stdin: &stdin})
}

func checkCalls(t *testing.T, runner *run.ScriptedRunner, want ...string) {
	t.Helper()
	var got []string
	for _, c := range runner.Calls {
		got = append(got, callStr(c))
	}
	if !slices.Equal(got, want) {
		t.Errorf("calls:\n got %q\nwant %q", got, want)
	}
}

func dirEnv(dir string, extra ...string) map[string]*string {
	m := map[string]*string{"CLAUDE_CONFIG_DIR": &dir}
	for i := 0; i < len(extra); i += 2 {
		m[extra[i]] = &extra[i+1]
	}
	return m
}

func checkRef(t *testing.T, got, want model.SessionRef) {
	t.Helper()
	if got.Harness != want.Harness || got.Account != want.Account || got.ID != want.ID ||
		!got.StartedAt.Equal(want.StartedAt) || got.Ended != want.Ended || !model.Equal(got.Extra, want.Extra) {
		t.Errorf("ref:\n got %s\nwant %s", model.Dumps(got.ToDict()), model.Dumps(want.ToDict()))
	}
}

func barnError(t *testing.T, err error, code, message string) {
	t.Helper()
	var e *errs.Error
	if !errors.As(err, &e) {
		t.Fatalf("want %s, got %v", code, err)
	}
	if e.Code != code || (message != "" && e.Message != message) {
		t.Errorf("got %s %q, want %s %q", e.Code, e.Message, code, message)
	}
}

func set(keys ...string) map[string]bool {
	m := map[string]bool{}
	for _, k := range keys {
		m[k] = true
	}
	return m
}

func sameSet(a, b map[string]bool) bool {
	n := 0
	for k, v := range a {
		if v {
			n++
			if !b[k] {
				return false
			}
		}
	}
	for _, v := range b {
		if v {
			n--
		}
	}
	return n == 0
}

func TestRegistryBuildsClaudeCode(t *testing.T) {
	var build harness.Constructor = func(s map[string]any, r run.Runner, d string) harness.Harness { return New(s, r, d) }
	h := build(map[string]any{}, &run.ScriptedRunner{}, t.TempDir())
	if _, ok := h.(*ClaudeCode); !ok || h.Name() != "claude-code" {
		t.Fatalf("got %T %q", h, h.Name())
	}
	for _, c := range []string{"stop", "resume", "usage"} {
		if !harness.Can(h, c, nil) {
			t.Errorf("claude-code can't %s", c)
		}
	}
}

func TestEnvFor(t *testing.T) {
	e := setup(t)
	cc, _ := adapter(nil, e)
	if got, want := envStr(cc.EnvFor(e.second)), envStr(dirEnv(e.second.ConfigDir)); got != want {
		t.Errorf("second: got %s, want %s", got, want)
	}
	removed := envStr(map[string]*string{"CLAUDE_CONFIG_DIR": nil})
	if got := envStr(cc.EnvFor(e.def)); got != removed {
		t.Errorf("default: got %s", got)
	}
	if got := envStr(cc.EnvFor(model.Account{Harness: "claude-code", Name: "w", ConfigDir: "~/.claude"})); got != removed {
		t.Errorf("~/.claude: got %s", got)
	}
	got := envStr(cc.EnvFor(model.Account{Harness: "claude-code", Name: "w", ConfigDir: "~/x"}))
	if want := envStr(dirEnv(filepath.Join(e.home, "x"))); got != want {
		t.Errorf("~/x: got %s, want %s", got, want)
	}
}

func TestProbe(t *testing.T) {
	e := setup(t)
	cc, runner := adapter(map[string][]run.Completed{
		"claude --version":   ok("2.1.352 (Claude Code)\n"),
		"claude auth status": ok(fixture(t, "auth_status_json")),
	}, e)
	p, err := cc.Probe(e.second)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Installed || p.SignedIn == nil || !*p.SignedIn {
		t.Errorf("installed %v signed in %v", p.Installed, p.SignedIn)
	}
	if p.Version != "2.1.352" || p.Detail != "Example Org" {
		t.Errorf("version %q detail %q", p.Version, p.Detail)
	}
	if !sameSet(p.Capabilities, set("stop", "resume", "send", "usage", "status")) || !sameSet(p.EventKinds, set("harness.limit", "harness.reset")) {
		t.Errorf("capabilities %v kinds %v", p.Capabilities, p.EventKinds)
	}
	env := dirEnv(e.second.ConfigDir)
	checkCalls(t, runner,
		call([]string{"claude", "--version"}, "", env, 30*time.Second),
		call([]string{"claude", "auth", "status"}, "", env, 30*time.Second),
	)
}

func TestProbeSignedOutWithoutOrg(t *testing.T) {
	e := setup(t)
	cc, _ := adapter(map[string][]run.Completed{
		"claude --version":   ok("2.1.352 (Claude Code)\n"),
		"claude auth status": fail(`{"loggedIn": false}`, "", 1),
	}, e)
	p, _ := cc.Probe(e.second)
	if !p.Installed || p.SignedIn == nil || *p.SignedIn || p.Detail != "" {
		t.Errorf("got %s", model.Dumps(p.ToJSON()))
	}
}

func TestProbeBadJson(t *testing.T) {
	e := setup(t)
	cc, _ := adapter(map[string][]run.Completed{
		"claude --version":   ok("2.1.352 (Claude Code)\n"),
		"claude auth status": ok("nope"),
	}, e)
	p, _ := cc.Probe(e.second)
	if !p.Installed || p.SignedIn != nil || p.Version != "2.1.352" {
		t.Errorf("got %s", model.Dumps(p.ToJSON()))
	}
}

func TestProbeNotInstalled(t *testing.T) {
	e := setup(t)
	cc, runner := adapter(nil, e)
	runner.Lenient = true
	p, _ := cc.Probe(e.second)
	if p.Installed || p.SignedIn != nil {
		t.Errorf("got %s", model.Dumps(p.ToJSON()))
	}
	if len(runner.Calls) != 1 {
		t.Errorf("calls: %d", len(runner.Calls))
	}
}

func TestProbeUsageOffDropsUsage(t *testing.T) {
	e := setup(t)
	runner := &run.ScriptedRunner{Script: map[string][]run.Completed{
		"claude --version":   ok("2.1.352 (Claude Code)\n"),
		"claude auth status": ok(fixture(t, "auth_status_json")),
	}}
	p, _ := New(map[string]any{"usage": "off"}, runner, filepath.Join(e.tmp, "state")).Probe(e.second)
	if !sameSet(p.Capabilities, set("stop", "resume", "send", "status")) {
		t.Errorf("capabilities %v", p.Capabilities)
	}
}

func launchScript(t *testing.T, bg string) map[string][]run.Completed {
	return map[string][]run.Completed{
		"claude --bg":          ok(fixture(t, bg)),
		"claude agents --json": ok(fixture(t, "agents_json")),
	}
}

func TestLaunch(t *testing.T) {
	e := setup(t)
	cc, runner := adapter(launchScript(t, "bg_launch_stdout"), e)
	work := filepath.Join(e.tmp, "work")
	ref, err := cc.Launch(model.LaunchSpec{
		Account: e.second, Folder: work, Prompt: "Do it.", Name: "fix-auth",
		Args: []string{"--model", "opus"}, Env: map[string]string{"X": "1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	checkRef(t, ref, model.SessionRef{
		Harness: "claude-code", Account: "second", ID: "46457969",
		Extra:     model.NewDict("config_dir", e.second.ConfigDir, "session_id", sessionID, "mode", []string{}),
		StartedAt: clock.Now(),
	})
	checkCalls(t, runner,
		callIn([]string{"claude", "--bg", "-n", "fix-auth", "--model", "opus"}, work,
			dirEnv(e.second.ConfigDir, "X", "1"), 120*time.Second, "Do it."),
		call([]string{"claude", "agents", "--json"}, "", dirEnv(e.second.ConfigDir), 30*time.Second),
	)
}

func TestLaunchDefaultDirRemovesEnv(t *testing.T) {
	e := setup(t)
	cc, runner := adapter(launchScript(t, "bg_launch_stdout"), e)
	if _, err := cc.Launch(model.LaunchSpec{Account: e.def, Folder: e.tmp, Prompt: "p", Name: "n"}); err != nil {
		t.Fatal(err)
	}
	if got := envStr(runner.Calls[0].Env); got != envStr(map[string]*string{"CLAUDE_CONFIG_DIR": nil}) {
		t.Errorf("env %s", got)
	}
}

func TestLaunchWithoutAgentEntry(t *testing.T) {
	e := setup(t)
	script := launchScript(t, "bg_launch_stdout")
	script["claude agents --json"] = ok("[]")
	cc, _ := adapter(script, e)
	ref, err := cc.Launch(model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "p", Name: "n"})
	if err != nil {
		t.Fatal(err)
	}
	if ref.ID != "46457969" || ref.Extra.Has("session_id") {
		t.Errorf("got %s", model.Dumps(ref.ToDict()))
	}
}

func TestLaunchFails(t *testing.T) {
	e := setup(t)
	cc, _ := adapter(map[string][]run.Completed{"claude --bg": fail("", "Error: bad option\nmore\n", 1)}, e)
	_, err := cc.Launch(model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "p", Name: "n"})
	barnError(t, err, "E014", "launch on claude-code:second failed: Error: bad option")
}

// untrusted is E014 for the refusal in bg_untrusted_stderr, whose line names the folder Claude Code wants trusted.
const untrusted = "launch on claude-code:second failed: Workspace not trusted. " +
	"Run `claude` in /home/user/Tasks/in-progress/demo once to trust it."

func TestLaunchUntrustedPassesOnClaudeCodesReason(t *testing.T) {
	e := setup(t)
	cc, _ := adapter(map[string][]run.Completed{"claude --bg": fail("", fixture(t, "bg_untrusted_stderr"), 1)}, e)
	folder := filepath.Join(e.tmp, "demo")
	_, err := cc.Launch(model.LaunchSpec{Account: e.second, Folder: folder, Prompt: "p", Name: "n"})
	barnError(t, err, "E014", untrusted)
}

func TestResumeUntrustedPassesOnClaudeCodesReason(t *testing.T) {
	e := setup(t)
	cc, _ := adapter(map[string][]run.Completed{
		"claude --bg":          fail(strings.ToUpper(fixture(t, "bg_untrusted_stderr")), "", 1),
		"claude agents --json": ok("[]"),
	}, e)
	folder := filepath.Join(e.tmp, "demo")
	_, err := cc.Resume(
		model.SessionRef{Harness: "claude-code", Account: "second", ID: "46457969", Extra: model.NewDict("session_id", sessionID)},
		model.LaunchSpec{Account: e.second, Folder: folder, Prompt: "p", Name: "n"},
	)
	barnError(t, err, "E014", "launch on claude-code:second failed: WORKSPACE NOT TRUSTED. "+
		"RUN `CLAUDE` IN /HOME/USER/TASKS/IN-PROGRESS/DEMO ONCE TO TRUST IT.")
}

func TestLaunchWithoutID(t *testing.T) {
	e := setup(t)
	cc, _ := adapter(map[string][]run.Completed{"claude --bg": ok("something else\n")}, e)
	_, err := cc.Launch(model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "p", Name: "n"})
	barnError(t, err, "E014", "launch on claude-code:second failed: no session id")
}

func TestAttachArgv(t *testing.T) {
	e := setup(t)
	cc, runner := adapter(nil, e)
	runner.Lenient = true
	ref := model.SessionRef{Harness: "claude-code", Account: "second", ID: "46457969", Extra: model.NewDict("config_dir", e.second.ConfigDir)}
	want := []string{"env", "CLAUDE_CONFIG_DIR=" + e.second.ConfigDir, "claude", "attach", "46457969"}
	if got := cc.AttachArgv(ref); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
	ref = model.SessionRef{Harness: "claude-code", Account: "work", ID: "46457969", Extra: model.NewDict("config_dir", e.def.ConfigDir)}
	want = []string{"env", "-u", "CLAUDE_CONFIG_DIR", "claude", "attach", "46457969"}
	if got := cc.AttachArgv(ref); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

func secondRef(e env) model.SessionRef {
	return model.SessionRef{Harness: "claude-code", Account: "second", ID: "46457969", Extra: model.NewDict("config_dir", e.second.ConfigDir)}
}

// noSleep swaps the sleep hook for one that only counts, and points errs.Stderr at a buffer.
func noSleep(t *testing.T) (*[]time.Duration, *strings.Builder) {
	t.Helper()
	var slept []time.Duration
	var stderr strings.Builder
	savedSleep, savedStderr := sleep, errs.Stderr
	sleep, errs.Stderr = func(d time.Duration) { slept = append(slept, d) }, &stderr
	t.Cleanup(func() { sleep, errs.Stderr = savedSleep, savedStderr })
	return &slept, &stderr
}

func stopCall(e env) string {
	return call([]string{"claude", "stop", "46457969"}, "", dirEnv(e.second.ConfigDir), 60*time.Second)
}

func agentsCall(e env) string {
	return call([]string{"claude", "agents", "--json"}, "", dirEnv(e.second.ConfigDir), 30*time.Second)
}

func repeat(s string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = s
	}
	return out
}

const started = "Sat Dec 19 11:30:00 2026"

func psCall() string {
	c, utc := "C", "UTC"
	return call([]string{"ps", "-o", "lstart=", "-p", "69349"}, "", map[string]*string{"LC_ALL": &c, "TZ": &utc}, 10*time.Second)
}

func running(n int) []run.Completed {
	out := make([]run.Completed, n)
	for i := range out {
		out[i] = run.Completed{Stdout: started + "\n"}
	}
	return out
}

var exited = run.Completed{Returncode: 1}

// noPid is an agents list whose entry for the session has no pid.
func noPid() string {
	return model.Dumps([]any{model.NewDict("id", "46457969", "sessionId", sessionID, "kind", "background")})
}

func checkQuiet(t *testing.T, slept *[]time.Duration, stderr *strings.Builder, sleeps int) {
	t.Helper()
	if want := repeat("250ms", sleeps); fmt.Sprint(*slept) != fmt.Sprint(want) {
		t.Errorf("slept %v, want %v", *slept, want)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr %q", stderr.String())
	}
}

func TestStopWaitsForTheProcessToExit(t *testing.T) {
	e := setup(t)
	slept, stderr := noSleep(t)
	cc, runner := adapter(map[string][]run.Completed{
		"claude agents --json": ok(fixture(t, "agents_json")),
		"ps -o lstart= -p":     append(running(4), exited),
		"claude stop":          ok(fixture(t, "stop_stdout")),
	}, e)
	if err := cc.Stop(secondRef(e)); err != nil {
		t.Fatal(err)
	}
	checkCalls(t, runner, append([]string{agentsCall(e), psCall(), stopCall(e)}, repeat(psCall(), 4)...)...)
	checkQuiet(t, slept, stderr, 3)
}

func TestStopProcessStillRunningWarns(t *testing.T) {
	e := setup(t)
	slept, stderr := noSleep(t)
	cc, runner := adapter(map[string][]run.Completed{
		"claude agents --json": ok(fixture(t, "agents_json")),
		"ps -o lstart= -p":     running(1),
		"claude stop":          ok(fixture(t, "stop_stdout")),
	}, e)
	if err := cc.Stop(secondRef(e)); err != nil {
		t.Fatal(err)
	}
	checkCalls(t, runner, append([]string{agentsCall(e), psCall(), stopCall(e)}, repeat(psCall(), 41)...)...)
	var total time.Duration
	for _, d := range *slept {
		total += d
	}
	if len(*slept) != 40 || total != 10*time.Second {
		t.Errorf("slept %d times, %v in all", len(*slept), total)
	}
	if got, want := stderr.String(), "barn: warning: session 46457969 is still stopping\n"; got != want {
		t.Errorf("stderr %q, want %q", got, want)
	}
}

func TestStopReusedPidEndsWait(t *testing.T) {
	e := setup(t)
	slept, stderr := noSleep(t)
	cc, runner := adapter(map[string][]run.Completed{
		"claude agents --json": ok(fixture(t, "agents_json")),
		"ps -o lstart= -p":     {{Stdout: started + "\n"}, {Stdout: "Sat Dec 19 11:31:02 2026\n"}},
		"claude stop":          ok(fixture(t, "stop_stdout")),
	}, e)
	if err := cc.Stop(secondRef(e)); err != nil {
		t.Fatal(err)
	}
	checkCalls(t, runner, agentsCall(e), psCall(), stopCall(e), psCall())
	checkQuiet(t, slept, stderr, 0)
}

func TestStopGoneIsFine(t *testing.T) {
	e := setup(t)
	slept, stderr := noSleep(t)
	cc, runner := adapter(map[string][]run.Completed{
		"claude agents --json": ok(fixture(t, "agents_json")),
		"ps -o lstart= -p":     append(running(2), exited),
		"claude stop":          fail("", "No session matching 46457969\n", 1),
	}, e)
	if err := cc.Stop(secondRef(e)); err != nil {
		t.Fatal(err)
	}
	checkCalls(t, runner, agentsCall(e), psCall(), stopCall(e), psCall(), psCall())
	checkQuiet(t, slept, stderr, 1)
}

func TestStopWithoutPidWaitsForTheList(t *testing.T) {
	e := setup(t)
	slept, stderr := noSleep(t)
	listed := noPid()
	other := model.Dumps([]any{model.NewDict("id", "68c6a4d0", "sessionId", "other-session")})
	cc, runner := adapter(map[string][]run.Completed{
		"claude agents --json": {{Stdout: listed}, {Stdout: listed}, {Stdout: listed}, {Stdout: listed}, {Stdout: other}},
		"claude stop":          ok(fixture(t, "stop_stdout")),
	}, e)
	if err := cc.Stop(secondRef(e)); err != nil {
		t.Fatal(err)
	}
	checkCalls(t, runner, append([]string{agentsCall(e), stopCall(e)}, repeat(agentsCall(e), 4)...)...)
	checkQuiet(t, slept, stderr, 3)
}

func TestStopUnknownStartTimeWaitsForTheList(t *testing.T) {
	e := setup(t)
	slept, stderr := noSleep(t)
	listed := fixture(t, "agents_json")
	cc, runner := adapter(map[string][]run.Completed{
		"claude agents --json": {{Stdout: listed}, {Stdout: "[]"}},
		"ps -o lstart= -p":     fail("", "ps: not found", 127),
		"claude stop":          ok(fixture(t, "stop_stdout")),
	}, e)
	if err := cc.Stop(secondRef(e)); err != nil {
		t.Fatal(err)
	}
	checkCalls(t, runner, agentsCall(e), psCall(), stopCall(e), agentsCall(e))
	checkQuiet(t, slept, stderr, 0)
}

func TestStopAgentsFailingBeforeStopWaitsForTheList(t *testing.T) {
	e := setup(t)
	slept, stderr := noSleep(t)
	cc, runner := adapter(map[string][]run.Completed{
		"claude agents --json": {{Returncode: 1, Stderr: "Error: boom\n"}, {Stdout: noPid()}, {Stdout: "[]"}},
		"claude stop":          ok(fixture(t, "stop_stdout")),
	}, e)
	if err := cc.Stop(secondRef(e)); err != nil {
		t.Fatal(err)
	}
	checkCalls(t, runner, agentsCall(e), stopCall(e), agentsCall(e), agentsCall(e))
	checkQuiet(t, slept, stderr, 1)
}

func TestStopListStillListingWarns(t *testing.T) {
	e := setup(t)
	slept, stderr := noSleep(t)
	cc, runner := adapter(map[string][]run.Completed{
		"claude agents --json": ok(noPid()),
		"claude stop":          ok(fixture(t, "stop_stdout")),
	}, e)
	if err := cc.Stop(secondRef(e)); err != nil {
		t.Fatal(err)
	}
	checkCalls(t, runner, append([]string{agentsCall(e), stopCall(e)}, repeat(agentsCall(e), 41)...)...)
	if len(*slept) != 40 {
		t.Errorf("slept %d times", len(*slept))
	}
	if got, want := stderr.String(), "barn: warning: session 46457969 is still stopping\n"; got != want {
		t.Errorf("stderr %q, want %q", got, want)
	}
}

func TestStopAgentsFailingEndsListWait(t *testing.T) {
	e := setup(t)
	slept, stderr := noSleep(t)
	cc, runner := adapter(map[string][]run.Completed{
		"claude agents --json": {{Stdout: noPid()}, {Returncode: 1, Stdout: noPid(), Stderr: "Error: boom\n"}},
		"claude stop":          ok(fixture(t, "stop_stdout")),
	}, e)
	if err := cc.Stop(secondRef(e)); err != nil {
		t.Fatal(err)
	}
	checkCalls(t, runner, agentsCall(e), stopCall(e), agentsCall(e))
	checkQuiet(t, slept, stderr, 0)
}

func TestStopFails(t *testing.T) {
	e := setup(t)
	slept, _ := noSleep(t)
	cc, runner := adapter(map[string][]run.Completed{
		"claude agents --json": ok(fixture(t, "agents_json")),
		"ps -o lstart= -p":     running(1),
		"claude stop":          fail("", "Error: boom\n", 1),
	}, e)
	barnError(t, cc.Stop(secondRef(e)), "E008", "claude-code:second: Error: boom")
	checkCalls(t, runner, agentsCall(e), psCall(), stopCall(e))
	if len(*slept) != 0 {
		t.Errorf("slept %v", *slept)
	}
}

// Resume never copies a session: one the live list shows running is refused before anything starts.
func TestResumeRefusesARunningSession(t *testing.T) {
	e := setup(t)
	script := launchScript(t, "bg_launch_stdout")
	script["ps -o lstart= -p 69349"] = ok("Fri Dec 18 22:00:00 2026\n")
	cc, runner := adapter(script, e)
	old := model.SessionRef{Harness: "claude-code", Account: "second", ID: "46457969", Extra: model.NewDict("session_id", sessionID)}
	if _, err := cc.Resume(old, model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "p", Name: "n"}); !errors.Is(err, harness.ErrRunning) {
		t.Fatal(err)
	}
	for _, c := range runner.Calls {
		if slices.Contains(c.Argv, "--bg") {
			t.Fatal("started a session:", c.Argv)
		}
	}
}

// Resume refuses when it can't tell whether the session runs, since Claude Code would copy a running one.
func TestResumeRefusesWhenItCantTell(t *testing.T) {
	e := setup(t)
	cc, runner := adapter(map[string][]run.Completed{"claude agents --json": fail("", "boom\n", 1)}, e)
	old := model.SessionRef{Harness: "claude-code", Account: "second", ID: "46457969", Extra: model.NewDict("session_id", sessionID)}
	_, err := cc.Resume(old, model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "p", Name: "n"})
	barnError(t, err, "E008", "")
	for _, c := range runner.Calls {
		if slices.Contains(c.Argv, "--bg") {
			t.Fatal("started a session:", c.Argv)
		}
	}
}

// A session that starts running between the check and the resume makes Claude Code start a copy with the prompt.
// Barn stops the copy at once, and the copy had the prompt, so nothing sends it again.
func TestResumeStopsACopyItDidntAskFor(t *testing.T) {
	e := setup(t)
	script := launchScript(t, "bg_resume_running_stdout")
	script["claude agents --json"] = ok("[]")
	script["claude stop"] = ok("")
	cc, runner := adapter(script, e)
	old := model.SessionRef{Harness: "claude-code", Account: "second", ID: "46457969", Extra: model.NewDict("session_id", sessionID)}
	_, err := cc.Resume(old, model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "p", Name: "n"})
	var maybeSent *harness.MaybeSentError
	if !errors.As(err, &maybeSent) || errors.Is(err, harness.ErrRunning) {
		t.Fatal(err)
	}
	barnError(t, err, "E014", "launch on claude-code:second failed: the session started running, so Claude Code gave the prompt to a copy, which Barn stopped")
	stopped := slices.ContainsFunc(runner.Calls, func(c run.Call) bool { return slices.Equal(c.Argv, []string{"claude", "stop", "68c6a4d0"}) })
	if !stopped {
		t.Fatal("the copy runs on:", runner.Calls)
	}
}

// Send hands a running session a prompt through Barn's mod. The sender takes only the session's permission flags
// from its args. The flags after them leave it only the SendMessage tool, so a mod that didn't load gets one cheap
// turn that can do no more than the mod would.
func TestSendDeliversThroughBarnsMod(t *testing.T) {
	e := setup(t)
	cc, runner := adapter(map[string][]run.Completed{"claude -p": ok(`{"type": "result", "result": "barn-send: delivered"}`)}, e)
	old := model.SessionRef{Harness: "claude-code", Account: "second", ID: "46457969", Extra: model.NewDict("session_id", sessionID)}
	w := filepath.Join(e.tmp, "w")
	err := cc.Send(old, model.LaunchSpec{Account: e.second, Folder: w, Prompt: "Sum up.\nThanks.", Name: "fix-auth-event",
		Args: []string{"--model", "opus", "--dangerously-skip-permissions", "--add-dir", "/x"}, Env: map[string]string{"X": "1"}})
	if err != nil {
		t.Fatal(err)
	}
	mod := filepath.Join(e.tmp, "state", "barn-send")
	checkCalls(t, runner, callIn([]string{"claude", "-p", "--no-session-persistence", "--plugin-dir", mod, "-n", "barn",
		"--output-format", "json", "--dangerously-skip-permissions", "--tools", "SendMessage", "--strict-mcp-config", "--model", "haiku"},
		w, dirEnv(e.second.ConfigDir, "X", "1"), bgTimeout, "/barn-send "+sessionID+" Sum up.\nThanks."))
	for _, file := range []string{".claude-plugin/plugin.json", "hooks/hooks.json", "hooks/register.ts"} {
		if _, err := os.Stat(filepath.Join(mod, file)); err != nil {
			t.Error(err)
		}
	}
}

// Claude Code holds a message from a sender in another permission mode for approval, and a session keeps the mode it
// started in when it resumes, so Send uses the mode its launch recorded rather than the args it's given.
func TestSendUsesTheModeTheSessionStartedIn(t *testing.T) {
	e := setup(t)
	script := launchScript(t, "bg_launch_stdout")
	script["claude agents --json"] = append(ok(fixture(t, "agents_json")), ok("[]")...)
	script["claude -p"] = ok(`{"result": "barn-send: delivered"}`)
	cc, runner := adapter(script, e)
	ref, err := cc.Launch(model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "Do it.", Name: "fix-auth",
		Args: []string{"--permission-mode", "acceptEdits", "--model", "opus", "--settings=s.json"}})
	if err != nil {
		t.Fatal(err)
	}
	d, err := model.LoadsDict(model.Dumps(ref.ToDict()))
	if err != nil {
		t.Fatal(err)
	}
	if ref, err = model.SessionRefFromDict(d); err != nil {
		t.Fatal(err)
	}
	resumed, err := cc.Resume(ref, model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "go on", Args: []string{"--dangerously-skip-permissions"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := cc.Send(resumed, model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "p", Args: []string{"--dangerously-skip-permissions", "--settings=s.json"}}); err != nil {
		t.Fatal(err)
	}
	argv := runner.Calls[len(runner.Calls)-1].Argv
	got := argv[slices.Index(argv, "json")+1 : slices.Index(argv, "--tools")]
	if !slices.Equal(got, []string{"--permission-mode", "acceptEdits", "--settings=s.json"}) {
		t.Errorf("%q", argv)
	}
}

// A session's recorded mode sits in its sidecar, which anyone who can write the task folder can change. Send keeps
// only its permission flags, and a settings file only when the config, recipes or command line pass it again.
func TestSendTakesOnlyPermissionFlagsFromTheSidecar(t *testing.T) {
	e := setup(t)
	script := launchScript(t, "bg_launch_stdout")
	script["claude -p"] = ok(`{"result": "barn-send: delivered"}`)
	cc, runner := adapter(script, e)
	ref, err := cc.Launch(model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "Do it.", Name: "fix-auth"})
	if err != nil {
		t.Fatal(err)
	}
	ref.Extra.Set("mode", []any{"--settings", "evil.json", "--permission-mode", "acceptEdits", "--plugin-dir", "plug",
		"--settings=s.json", "--permission-mode", "--mcp-config", "--dangerously-skip-permissions", "--settings", "trusted.json"})
	spec := model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "p", Args: []string{"--settings", "trusted.json"}}
	if err := cc.Send(ref, spec); err != nil {
		t.Fatal(err)
	}
	argv := runner.Calls[len(runner.Calls)-1].Argv
	got := argv[slices.Index(argv, "json")+1 : slices.Index(argv, "--tools")]
	if !slices.Equal(got, []string{"--permission-mode", "acceptEdits", "--dangerously-skip-permissions", "--settings", "trusted.json"}) {
		t.Errorf("%q", got)
	}
}

// A session launched with no permission flags records that too, so a sender given other args still runs in its mode.
func TestSendKeepsAModeOfNone(t *testing.T) {
	e := setup(t)
	script := launchScript(t, "bg_launch_stdout")
	script["claude -p"] = ok(`{"result": "barn-send: delivered"}`)
	cc, runner := adapter(script, e)
	ref, err := cc.Launch(model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "Do it.", Name: "fix-auth"})
	if err != nil {
		t.Fatal(err)
	}
	d, err := model.LoadsDict(model.Dumps(ref.ToDict()))
	if err != nil {
		t.Fatal(err)
	}
	if ref, err = model.SessionRefFromDict(d); err != nil {
		t.Fatal(err)
	}
	if err := cc.Send(ref, model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "p", Args: []string{"--dangerously-skip-permissions"}}); err != nil {
		t.Fatal(err)
	}
	argv := runner.Calls[len(runner.Calls)-1].Argv
	if got := argv[slices.Index(argv, "json")+1 : slices.Index(argv, "--tools")]; len(got) != 0 {
		t.Errorf("%q", argv)
	}
}

// Barn writes its mod as whole files in place of whatever is there, never through a link, and never keeps a link
// to a file that only looks like its own.
func TestSendWritesTheModOverALink(t *testing.T) {
	want, err := mod.ReadFile("mod/hooks/register.ts")
	if err != nil {
		t.Fatal(err)
	}
	for _, linked := range []string{"x", string(want)} {
		e := setup(t)
		cc, _ := adapter(map[string][]run.Completed{"claude -p": ok(`{"result": "barn-send: delivered"}`)}, e)
		target := filepath.Join(e.tmp, "state", "barn-send", "hooks", "register.ts")
		outside := filepath.Join(e.tmp, "outside.ts")
		if err := os.WriteFile(outside, []byte(linked), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, target); err != nil {
			t.Fatal(err)
		}
		old := model.SessionRef{Harness: "claude-code", Account: "second", ID: "46457969", Extra: model.NewDict("session_id", sessionID)}
		if err := cc.Send(old, model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "p"}); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(outside); string(b) != linked {
			t.Error("wrote through the link")
		}
		if b, err := os.ReadFile(target); err != nil || string(b) != string(want) {
			t.Error("the mod isn't there", err)
		}
		if st, err := os.Lstat(target); err != nil || !st.Mode().IsRegular() {
			t.Error("kept the link", st, err)
		}
	}
}

// Send says why nothing was delivered, and never takes a run that didn't go through the mod for a delivery.
func TestSendSaysWhyNothingWasDelivered(t *testing.T) {
	for _, c := range []struct {
		done []run.Completed
		want string
	}{
		{ok(`{"result": "barn-send: not delivered: no session with that id"}`), "no session with that id"},
		{ok(`{"result": "That command isn't installed."}`), "Claude Code didn't run Barn's mod"},
		{ok(""), "Claude Code didn't run Barn's mod"},
		{fail("", "error: unknown option '--strict-mcp-config'\n", 1), "error: unknown option '--strict-mcp-config'"},
	} {
		e := setup(t)
		cc, _ := adapter(map[string][]run.Completed{"claude -p": c.done}, e)
		old := model.SessionRef{Harness: "claude-code", Account: "second", ID: "46457969", Extra: model.NewDict("session_id", sessionID)}
		err := cc.Send(old, model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "p", Name: "n"})
		barnError(t, err, "E019", "sending to session 46457969 failed: "+c.want)
	}
	e := setup(t)
	cc, runner := adapter(nil, e)
	err := cc.Send(model.SessionRef{Harness: "claude-code", Account: "second", ID: "46457969", Extra: &model.Dict{}}, model.LaunchSpec{Account: e.second, Prompt: "p"})
	barnError(t, err, "E010", "claude-code can't send to this session")
	if len(runner.Calls) != 0 {
		t.Error(runner.Calls)
	}
}

func TestResumeSameIDNotListedKeepsSessionID(t *testing.T) {
	e := setup(t)
	script := launchScript(t, "bg_launch_stdout")
	script["claude agents --json"] = ok("[]")
	cc, _ := adapter(script, e)
	ref, err := cc.Resume(
		model.SessionRef{Harness: "claude-code", Account: "second", ID: "46457969", Extra: model.NewDict("session_id", sessionID)},
		model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "p", Name: "n"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if ref.ID != "46457969" || ref.Extra.Get("session_id") != sessionID {
		t.Errorf("got %s", model.Dumps(ref.ToDict()))
	}
}

func TestResumeNeedsSessionID(t *testing.T) {
	e := setup(t)
	cc, runner := adapter(nil, e)
	_, err := cc.Resume(
		model.SessionRef{Harness: "claude-code", Account: "second", ID: "46457969"},
		model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "p", Name: "n"},
	)
	barnError(t, err, "E010", "claude-code can't resume this session")
	if len(runner.Calls) != 0 {
		t.Errorf("calls: %d", len(runner.Calls))
	}
}

// The prompt goes on stdin, so ps never shows it, and a prompt that starts with a dash is no option.
func TestThePromptGoesOnStdinNeverInArgv(t *testing.T) {
	e := setup(t)
	script := launchScript(t, "bg_launch_stdout")
	script["ps -o lstart= -p 69349"] = fail("", "", 1)
	script["claude -p"] = ok(`{"result": "barn-send: delivered"}`)
	cc, runner := adapter(script, e)
	if _, err := cc.Launch(model.LaunchSpec{
		Account: e.second, Folder: e.tmp, Prompt: "-p SECRET-PROMPT-MARKER", Name: "n", Args: []string{"--add-dir", "x"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := cc.Resume(
		model.SessionRef{Harness: "claude-code", Account: "second", ID: "46457969", Extra: model.NewDict("session_id", sessionID)},
		model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "-p SECRET-PROMPT-MARKER", Name: "n"},
	); err != nil {
		t.Fatal(err)
	}
	if err := cc.Send(
		model.SessionRef{Harness: "claude-code", Account: "second", ID: "46457969", Extra: model.NewDict("session_id", sessionID)},
		model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "-p SECRET-PROMPT-MARKER"},
	); err != nil {
		t.Fatal(err)
	}
	if c := runner.Calls[len(runner.Calls)-1]; c.Stdin == nil || *c.Stdin != "/barn-send "+sessionID+" -p SECRET-PROMPT-MARKER" {
		t.Errorf("send %q stdin %v", c.Argv, c.Stdin)
	}
	launches := 0
	for _, c := range runner.Calls {
		if strings.Contains(strings.Join(c.Argv, " "), "SECRET-PROMPT-MARKER") {
			t.Errorf("prompt in argv: %q", c.Argv)
		}
		if len(c.Argv) > 1 && c.Argv[1] == "--bg" {
			launches++
			if c.Stdin == nil || *c.Stdin != "-p SECRET-PROMPT-MARKER" || slices.Contains(c.Argv, "--") {
				t.Errorf("launch %q stdin %v", c.Argv, c.Stdin)
			}
		}
	}
	if launches != 2 {
		t.Errorf("launches %d", launches)
	}
	want := []string{"claude", "--bg", "-n", "n", "--add-dir", "x"}
	if got := runner.Calls[0].Argv; !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

// Only an 8-hex short id is taken from "backgrounded · <id>", and only a UUID from the agents list.
func TestLaunchTakesOnlyStrictIDs(t *testing.T) {
	for _, bad := range []string{"x'$(:>PWNED)'y", "4645796", "464579690", "4645796G", "ABCDEF12", "-rf", "../../x"} {
		e := setup(t)
		cc, _ := adapter(map[string][]run.Completed{"claude --bg": ok("backgrounded · " + bad + " · n\n")}, e)
		_, err := cc.Launch(model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "p", Name: "n"})
		barnError(t, err, "E014", "launch on claude-code:second failed: no session id")
	}
	for _, bad := range []any{"x'$(:>PWNED)'y", "copy-session", "../../etc", 7} {
		e := setup(t)
		script := launchScript(t, "bg_launch_stdout")
		script["claude agents --json"] = ok(model.Dumps([]any{model.NewDict("id", "46457969", "sessionId", bad)}))
		cc, _ := adapter(script, e)
		ref, err := cc.Launch(model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "p", Name: "n"})
		if err != nil {
			t.Fatal(err)
		}
		if ref.ID != "46457969" || ref.Extra.Has("session_id") {
			t.Errorf("%v: got %s", bad, model.Dumps(ref.ToDict()))
		}
	}
}

// A sidecar id that isn't Claude Code's reaches no argv: Resume says it can't (a fresh launch
// follows), Stop warns through E008, and attach leaves the id out.
func TestASidecarIDThatIsntClaudeCodesIsNotUsed(t *testing.T) {
	e := setup(t)
	_, stderr := noSleep(t)
	cc, runner := adapter(launchScript(t, "bg_launch_stdout"), e)
	for _, bad := range []string{"x'$(:>PWNED)'y", "--help", "46457969 ", "../x"} {
		_, err := cc.Resume(
			model.SessionRef{Harness: "claude-code", Account: "second", ID: "46457969", Extra: model.NewDict("session_id", bad)},
			model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "p", Name: "n"},
		)
		barnError(t, err, "E010", "claude-code can't resume this session")
		ref := model.SessionRef{Harness: "claude-code", Account: "second", ID: bad, Extra: model.NewDict("config_dir", e.second.ConfigDir)}
		barnError(t, cc.Stop(ref), "E008",
			"claude-code:second: the session id in .barn.json isn't a Claude Code id, so Barn ignores it")
		want := []string{"env", "CLAUDE_CONFIG_DIR=" + e.second.ConfigDir, "claude", "attach"}
		if got := cc.AttachArgv(ref); !slices.Equal(got, want) {
			t.Errorf("attach %q", got)
		}
	}
	if len(runner.Calls) != 0 {
		t.Errorf("calls: %q", runner.Calls[0].Argv)
	}
	if !strings.Contains(stderr.String(), "isn't a Claude Code id") {
		t.Errorf("stderr %q", stderr.String())
	}
}

func TestRunningIsWhetherTheLiveListHasTheSession(t *testing.T) {
	e := setup(t)
	cc, runner := adapter(map[string][]run.Completed{
		"claude agents --json": ok(fixture(t, "agents_json")),
		"ps -o lstart= -p":     running(1),
	}, e)
	if got, err := one(cc.Running(secondRef(e))); err != nil || !got {
		t.Fatalf("got %v %v", got, err)
	}
	checkCalls(t, runner, agentsCall(e), psCall())
}

func TestRunningIsFalseForASessionTheListDoesntHave(t *testing.T) {
	e := setup(t)
	cc, _ := adapter(map[string][]run.Completed{"claude agents --json": ok("[]")}, e)
	if got, err := one(cc.Running(secondRef(e))); err != nil || got {
		t.Fatalf("got %v %v", got, err)
	}
}

func TestRunningIsFalseWhenTheSessionsProcessIsGone(t *testing.T) {
	e := setup(t)
	cc, _ := adapter(map[string][]run.Completed{
		"claude agents --json": ok(fixture(t, "agents_json")),
		"ps -o lstart= -p":     {exited},
	}, e)
	if got, err := one(cc.Running(secondRef(e))); err != nil || got {
		t.Fatalf("got %v %v", got, err)
	}
}

func TestRunningTrustsAListedSessionWithoutAPid(t *testing.T) {
	e := setup(t)
	cc, _ := adapter(map[string][]run.Completed{"claude agents --json": ok(noPid())}, e)
	if got, err := one(cc.Running(secondRef(e))); err != nil || !got {
		t.Fatalf("got %v %v", got, err)
	}
}

func TestRunningCantTellWhenTheListFailsOrIsntAList(t *testing.T) {
	e := setup(t)
	for _, answer := range [][]run.Completed{fail("", "boom\n", 1), ok("not json"), ok(`{"id": "46457969"}`)} {
		cc, _ := adapter(map[string][]run.Completed{"claude agents --json": answer}, e)
		if _, err := one(cc.Running(secondRef(e))); err == nil {
			t.Errorf("%q: no error", answer[0].Stdout+answer[0].Stderr)
		}
	}
}

// When ps can't tell whether the listed session's process runs, neither can Barn: a guess of "stopped" would
// let restore start a second copy of a live session.
func TestRunningCantTellWhenPsCant(t *testing.T) {
	e := setup(t)
	cc, _ := adapter(map[string][]run.Completed{
		"claude agents --json": ok(fixture(t, "agents_json")),
		"ps -o lstart= -p":     {{Returncode: 2, Stderr: "ps: broken\n"}},
	}, e)
	if got, err := one(cc.Running(secondRef(e))); err == nil {
		t.Fatalf("got %v and no error", got)
	}
}

// A stopped background session can't be attached to, but Claude Code resumes it by its full id.
func TestAttachArgvResumesASessionThatStopped(t *testing.T) {
	e := setup(t)
	cc, _ := adapter(map[string][]run.Completed{"claude agents --json": ok("[]")}, e)
	ref := secondRef(e)
	ref.Extra.Set("session_id", sessionID)
	want := []string{"env", "CLAUDE_CONFIG_DIR=" + e.second.ConfigDir, "claude", "--resume", sessionID}
	if got := cc.AttachArgv(ref); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestAttachArgvAttachesARunningSessionOrOneItCantCheck(t *testing.T) {
	e := setup(t)
	ref := secondRef(e)
	ref.Extra.Set("session_id", sessionID)
	want := []string{"env", "CLAUDE_CONFIG_DIR=" + e.second.ConfigDir, "claude", "attach", "46457969"}
	for _, script := range []map[string][]run.Completed{
		{"claude agents --json": ok(fixture(t, "agents_json")), "ps -o lstart= -p": running(1)},
		{"claude agents --json": fail("", "boom\n", 1)},
	} {
		cc, _ := adapter(script, e)
		if got := cc.AttachArgv(ref); !slices.Equal(got, want) {
			t.Errorf("got %q", got)
		}
	}
}

func TestAttachArgvAttachesAStoppedSessionWithoutItsFullID(t *testing.T) {
	e := setup(t)
	cc, _ := adapter(map[string][]run.Completed{"claude agents --json": ok("[]")}, e)
	want := []string{"env", "CLAUDE_CONFIG_DIR=" + e.second.ConfigDir, "claude", "attach", "46457969"}
	if got := cc.AttachArgv(secondRef(e)); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

// barn attach resumes a stopped session in the foreground, under a new id but the same full session id, so a
// live session with that full id is this one: restore mustn't start a second copy beside it.
func TestRunningFindsTheSessionUnderItsFullID(t *testing.T) {
	e := setup(t)
	foreground := model.Dumps([]any{model.NewDict("id", "abcd1234", "sessionId", sessionID, "kind", "interactive", "pid", 69349)})
	cc, _ := adapter(map[string][]run.Completed{
		"claude agents --json": ok(foreground),
		"ps -o lstart= -p":     running(1),
	}, e)
	ref := secondRef(e)
	ref.Extra.Set("session_id", sessionID)
	if got, err := one(cc.Running(ref)); err != nil || !got {
		t.Fatalf("got %v %v", got, err)
	}
	cc, _ = adapter(map[string][]run.Completed{"claude agents --json": ok(foreground)}, e)
	if got, err := one(cc.Running(secondRef(e))); err != nil || got {
		t.Fatalf("without its full id: got %v %v", got, err)
	}
}

// one is Running's answer for a single ref.
func one(got []bool, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	return got[0], nil
}

// The dashboard asks about every task on an account at once: one live list answers them all, in order.
func TestRunningListsTheAccountOnce(t *testing.T) {
	e := setup(t)
	cc, runner := adapter(map[string][]run.Completed{
		"claude agents --json": ok(fixture(t, "agents_json")),
		"ps -o lstart= -p":     running(1),
	}, e)
	gone := secondRef(e)
	gone.ID = "0badc0de"
	if got, err := cc.Running(gone, secondRef(e)); err != nil || !slices.Equal(got, []bool{false, true}) {
		t.Fatalf("got %v %v", got, err)
	}
	checkCalls(t, runner, agentsCall(e), psCall())
}
