package codex

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

func probeScript(t *testing.T, login string) map[string][]run.Completed {
	f := fixtures(t)
	status := f.Get(login).(*model.Dict)
	return map[string][]run.Completed{
		"codex --version": ok(f.Get("version_stdout").(string)),
		"codex login status": fail(status.Get("stdout").(string), status.Get("stderr").(string),
			status.Get("exit").(int)),
	}
}

func TestProbeSignedIn(t *testing.T) {
	e := setup(t)
	r := newRecorder(probeScript(t, "login_status_signed_in"))
	p, err := e.adapter(r, nil).Probe(e.account)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Installed || p.SignedIn == nil || !*p.SignedIn || p.Version != "0.172.0" || p.Detail != "Logged in using ChatGPT" {
		t.Errorf("probe %s", model.Dumps(p.ToJSON()))
	}
	for _, c := range []string{"stop", "resume", "usage"} {
		if !p.Capabilities[c] {
			t.Errorf("no %s", c)
		}
	}
	if !p.EventKinds["harness.limit"] || !p.EventKinds["harness.reset"] || len(p.EventKinds) != 2 {
		t.Errorf("kinds %v", p.EventKinds)
	}
	dir := filepath.Join(e.home, ".codex")
	checkCalls(t, r,
		call([]string{"codex", "--version"}, homeEnv(dir), 30*time.Second),
		call([]string{"codex", "login", "status"}, homeEnv(dir), 30*time.Second))
}

func TestProbeSignedOut(t *testing.T) {
	e := setup(t)
	p, _ := e.adapter(newRecorder(probeScript(t, "login_status_signed_out")), nil).Probe(e.account)
	if !p.Installed || p.SignedIn == nil || *p.SignedIn || p.Detail != "" {
		t.Errorf("probe %s", model.Dumps(p.ToJSON()))
	}
}

func TestProbeCantTellOnAnotherExitCode(t *testing.T) {
	e := setup(t)
	script := probeScript(t, "login_status_signed_in")
	script["codex login status"] = fail("", "boom\n", 2)
	p, _ := e.adapter(newRecorder(script), nil).Probe(e.account)
	if !p.Installed || p.SignedIn != nil {
		t.Errorf("probe %s", model.Dumps(p.ToJSON()))
	}
}

func TestProbeNotInstalled(t *testing.T) {
	e := setup(t)
	r := newRecorder(map[string][]run.Completed{})
	p, _ := e.adapter(r, nil).Probe(e.account)
	if p.Installed || p.SignedIn != nil || p.Detail != "no scripted reply for ['codex', '--version']" {
		t.Errorf("probe %s", model.Dumps(p.ToJSON()))
	}
	r = newRecorder(map[string][]run.Completed{"codex --version": fail("", "", 127)})
	if p, _ = e.adapter(r, nil).Probe(e.account); p.Detail != "not installed" || len(r.Calls) != 1 {
		t.Errorf("probe %s", model.Dumps(p.ToJSON()))
	}
}

func TestProbeWithUsageOff(t *testing.T) {
	e := setup(t)
	h := e.adapter(newRecorder(probeScript(t, "login_status_signed_in")), map[string]any{"usage": "off"})
	p, _ := h.Probe(e.account)
	if !p.Capabilities["stop"] || !p.Capabilities["resume"] || p.Capabilities["usage"] {
		t.Errorf("capabilities %v", p.Capabilities)
	}
	if harness.Can(h, "usage", &p) || !harness.Can(h, "stop", &p) {
		t.Error("Can")
	}
}

func TestEnvExpandsTheHomeFolder(t *testing.T) {
	e := setup(t)
	h := e.adapter(newRecorder(nil), nil)
	got := h.EnvFor(model.Account{Harness: "codex", Name: "x", ConfigDir: "~/.config/codex-2"})
	if envStr(got) != "{CODEX_HOME="+filepath.Join(e.home, ".config", "codex-2")+"}" {
		t.Error(envStr(got))
	}
}

func launchSpec(e env, prompt string, args ...string) model.LaunchSpec {
	return model.LaunchSpec{Account: e.account, Folder: e.tmp, Prompt: prompt, Name: "fix-auth", Args: args,
		Env: map[string]string{"BARN_TASK": "fix-auth"}}
}

func TestLaunchStartsCodexExecDetachedWithThePromptOnStdin(t *testing.T) {
	e := setup(t)
	r := newRecorder(nil)
	r.outputs = []output{{stdout: lines(t, "exec_json_stdout")}}
	h := e.adapter(r, nil)
	ref, err := h.Launch(launchSpec(e, "-Fix the login loop.", "--model", "gpt-5"))
	if err != nil {
		t.Fatal(err)
	}
	detaches := r.calls("Detach")
	if len(detaches) != 1 {
		t.Fatalf("detaches %v", detaches)
	}
	d := detaches[0]
	want := []string{"codex", "exec", "--json", "--skip-git-repo-check", "--model", "gpt-5", "-"}
	if !slices.Equal(d.Argv, want) {
		t.Errorf("argv %q", d.Argv)
	}
	if got := r.stdinOf(t, d); got != "-Fix the login loop." {
		t.Errorf("stdin %q", got)
	}
	dir := filepath.Join(e.home, ".codex")
	if d.Cwd != e.tmp || envStr(d.Env) != envStr(homeEnv(dir, "BARN_TASK", "fix-auth")) {
		t.Errorf("cwd %q env %s", d.Cwd, envStr(d.Env))
	}
	runs := filepath.Join(h.CacheDir, "sessions")
	for _, f := range []string{d.StdinFile, d.StdoutFile, d.StderrFile} {
		if filepath.Dir(filepath.Dir(f)) != runs {
			t.Errorf("%s isn't under %s", f, runs)
		}
	}
	if d.StdoutFile == d.StderrFile || d.StdinFile == d.StdoutFile {
		t.Error("stdout and stderr share a file")
	}
	wantExtra := model.NewDict("config_dir", dir, "pid", pid, "started", started)
	if ref.Harness != "codex" || ref.Account != "work" || ref.ID != threadID1 || !ref.StartedAt.Equal(clock.Now()) ||
		!model.Equal(ref.Extra, wantExtra) {
		t.Errorf("ref %s", model.Dumps(ref.ToDict()))
	}
	if len(r.calls("")) != 0 || len(r.signals()) != 0 {
		t.Errorf("calls %v", r.Calls)
	}
}

func TestLaunchFindsTheIdOfASessionThatAlreadyEnded(t *testing.T) {
	e := setup(t)
	r := newRecorder(nil)
	r.outputs = []output{{stdout: lines(t, "exec_stdin_prompt_json_stdout")}}
	ref, err := e.adapter(r, nil).Launch(launchSpec(e, "ok"))
	if err != nil || ref.ID != "01a28e88-ce3f-7fa3-9f97-b825033e8640" {
		t.Fatal(ref.ID, err)
	}
}

func TestLaunchWaitsForTheThreadStartedLine(t *testing.T) {
	e := setup(t)
	r := newRecorder(nil)
	r.Running[pid] = []bool{true}
	var slept []time.Duration
	sleep = func(d time.Duration) {
		slept = append(slept, d)
		if len(slept) == 3 {
			os.WriteFile(r.calls("Detach")[0].StdoutFile, []byte(lines(t, "exec_stopped_mid_turn_stdout")), 0o600)
			writeRollout(filepath.Join(e.home, ".codex"), "01a28e85-288a-7552-b3bc-f9d1d35ee71d")
		}
	}
	t.Cleanup(func() { sleep = time.Sleep })
	ref, err := e.adapter(r, nil).Launch(launchSpec(e, "ok"))
	if err != nil || ref.ID != "01a28e85-288a-7552-b3bc-f9d1d35ee71d" || len(slept) != 3 || slept[0] != pollEvery {
		t.Fatal(ref.ID, err, slept)
	}
}

func TestLaunchWaitsForTheSessionsRollout(t *testing.T) {
	e := setup(t)
	r := newRecorder(nil)
	r.outputs = []output{{stdout: lines(t, "exec_json_stdout")}}
	r.noRollout = true
	codexHome := filepath.Join(e.home, ".codex")
	os.MkdirAll(filepath.Join(codexHome, "sessions", "2026", "12", "18"), 0o700)
	os.WriteFile(filepath.Join(codexHome, "sessions", "2026", "12", "18", "rollout-2026-12-18T09-00-00-other.jsonl"), nil, 0o600)
	var slept []time.Duration
	sleep = func(d time.Duration) {
		slept = append(slept, d)
		if len(slept) == 4 {
			writeRollout(codexHome, threadID1)
		}
	}
	t.Cleanup(func() { sleep = time.Sleep })
	ref, err := e.adapter(r, nil).Launch(launchSpec(e, "ok"))
	if err != nil || ref.ID != threadID1 || len(slept) != 4 || slept[0] != pollEvery {
		t.Fatal(ref.ID, err, slept)
	}
}

func TestLaunchReturnsTheRefWhenTheRolloutNeverComes(t *testing.T) {
	e := setup(t)
	r := newRecorder(nil)
	r.outputs = []output{{stdout: lines(t, "exec_json_stdout")}}
	r.noRollout = true
	var waited time.Duration
	sleep = func(d time.Duration) { waited += d }
	t.Cleanup(func() { sleep = time.Sleep })
	ref, err := e.adapter(r, nil).Launch(launchSpec(e, "ok"))
	if err != nil || ref.ID != threadID1 {
		t.Fatal(ref.ID, err)
	}
	if waited != 30*time.Second {
		t.Errorf("waited %v", waited)
	}
	if len(r.signals()) != 0 {
		t.Errorf("signals %v", r.signals())
	}
}

func TestLaunchWithoutAConfigDirWaitsForTheRolloutInTheDefaultHome(t *testing.T) {
	e := setup(t)
	e.account.ConfigDir = ""
	r := newRecorder(nil)
	r.outputs = []output{{stdout: lines(t, "exec_json_stdout")}}
	var slept []time.Duration
	sleep = func(d time.Duration) {
		slept = append(slept, d)
		writeRollout(filepath.Join(e.home, ".codex"), threadID1)
	}
	t.Cleanup(func() { sleep = time.Sleep })
	if ref, err := e.adapter(r, nil).Launch(launchSpec(e, "ok")); err != nil || ref.ID != threadID1 || len(slept) != 1 {
		t.Fatal(ref.ID, err, slept)
	}
}

func TestLaunchFailsWithStderrWhenCodexEndsFirst(t *testing.T) {
	e := setup(t)
	r := newRecorder(nil)
	r.outputs = []output{{stderr: "\nError: unexpected argument '--bad' found\n\nUsage: codex exec\n"}}
	_, err := e.adapter(r, nil).Launch(launchSpec(e, "ok", "--bad"))
	checkErr(t, err, "E014", "launch on codex:work failed: Error: unexpected argument '--bad' found")

	r = newRecorder(nil)
	_, err = e.adapter(r, nil).Launch(launchSpec(e, "ok"))
	checkErr(t, err, "E014", "launch on codex:work failed: no session id")
}

func TestLaunchFailsWhenDetachFails(t *testing.T) {
	e := setup(t)
	r := newRecorder(nil)
	r.Detaches = nil
	_, err := e.adapter(r, nil).Launch(launchSpec(e, "ok"))
	checkErr(t, err, "E014", "launch on codex:work failed: no scripted detach for ['codex', 'exec', '--json', '--skip-git-repo-check', '-']")
}

func TestLaunchGivesUpAfterSixtySecondsAndStopsTheProcess(t *testing.T) {
	e := setup(t)
	r := newRecorder(nil)
	r.outputs = []output{{stderr: "Reading additional input from stdin...\n"}}
	for range 301 {
		r.Running[pid] = append(r.Running[pid], true)
	}
	r.Running[pid] = append(r.Running[pid], false)
	var waited time.Duration
	sleep = func(d time.Duration) { waited += d }
	t.Cleanup(func() { sleep = time.Sleep })
	_, err := e.adapter(r, nil).Launch(launchSpec(e, "ok"))
	checkErr(t, err, "E014", "launch on codex:work failed: no session id after 60 s")
	var maybeSent *harness.MaybeSentError
	if !errors.As(err, &maybeSent) {
		t.Errorf("a timeout is %T", err)
	}
	if waited != 60*time.Second {
		t.Errorf("waited %v", waited)
	}
	if !slices.Equal(r.signals(), []string{"-4242 TERM", "-4242 KILL"}) {
		t.Errorf("signals %v", r.signals())
	}
}

func TestResumeRunsExecResumeOnTheThread(t *testing.T) {
	e := setup(t)
	r := newRecorder(map[string][]run.Completed{"ps -o lstart= -p 4242": fail("", "", 1)})
	r.outputs = []output{{stdout: lines(t, "exec_json_stdout")}, {stdout: lines(t, "exec_resume_json_stdout")}}
	h := e.adapter(r, nil)
	ref, err := h.Launch(launchSpec(e, "ok"))
	if err != nil {
		t.Fatal(err)
	}
	r.noRollout = true
	sleep = func(time.Duration) { t.Error("resume waited for a rollout that exists") }
	t.Cleanup(func() { sleep = time.Sleep })
	resumed, err := h.Resume(ref, launchSpec(e, "Continue where the last session stopped.", "--model", "gpt-5"))
	if err != nil {
		t.Fatal(err)
	}
	detaches := r.calls("Detach")
	d := detaches[1]
	want := []string{"codex", "exec", "resume", threadID1, "--json", "--skip-git-repo-check", "--model", "gpt-5", "-"}
	if !slices.Equal(d.Argv, want) || r.stdinOf(t, d) != "Continue where the last session stopped." || d.Cwd != e.tmp {
		t.Errorf("argv %q cwd %q", d.Argv, d.Cwd)
	}
	if d.StdoutFile == detaches[0].StdoutFile {
		t.Error("resume reuses the launch's log")
	}
	if resumed.ID != threadID1 || resumed.Extra.Has("log") {
		t.Errorf("resumed %s", model.Dumps(resumed.ToDict()))
	}
}

func TestResumeRunsExecResumeWhenThePidIsReusedOrUnknown(t *testing.T) {
	e := setup(t)
	for _, ref := range []model.SessionRef{
		storedRef(t),
		stored(t, model.SessionRef{Harness: "codex", Account: "work", ID: threadID1, StartedAt: clock.Now(), Extra: model.NewDict("config_dir", "/x")}),
	} {
		r := newRecorder(map[string][]run.Completed{"ps -o lstart= -p": ok("Sat Dec 19 11:30:00 2026\n")})
		r.outputs = []output{{stdout: lines(t, "exec_resume_json_stdout")}}
		resumed, err := e.adapter(r, nil).Resume(ref, launchSpec(e, "again"))
		if err != nil || resumed.ID != threadID1 {
			t.Fatal(resumed.ID, err)
		}
		if argv := r.calls("Detach")[0].Argv; argv[2] != "resume" {
			t.Errorf("argv %q", argv)
		}
	}
}

func TestResumeForksASessionThatStillRuns(t *testing.T) {
	e := setup(t)
	r := newRecorder(nil)
	r.outputs = []output{{stdout: lines(t, "exec_json_stdout")}, {stdout: forkLines(t)}}
	h := e.adapter(r, nil)
	ref, err := h.Launch(launchSpec(e, "ok"))
	if err != nil {
		t.Fatal(err)
	}
	r.noRollout = true
	codexHome := filepath.Join(e.home, ".codex")
	var slept int
	sleep = func(time.Duration) {
		if slept++; slept == 2 {
			writeRollout(codexHome, threadID2)
		}
	}
	t.Cleanup(func() { sleep = time.Sleep })
	resumed, err := h.Resume(stored(t, ref), launchSpec(e, "Meanwhile, look at the tests.", "--model", "gpt-5"))
	if err != nil {
		t.Fatal(err)
	}
	d := r.calls("Detach")[1]
	want := []string{"codex", "exec", "fork", threadID1, "--json", "--skip-git-repo-check", "--model", "gpt-5", "-"}
	if !slices.Equal(d.Argv, want) || r.stdinOf(t, d) != "Meanwhile, look at the tests." || d.Cwd != e.tmp {
		t.Errorf("argv %q cwd %q", d.Argv, d.Cwd)
	}
	if resumed.ID != threadID2 || resumed.Extra.Has("log") || resumed.Extra.Get("pid") != pid {
		t.Errorf("resumed %s", model.Dumps(resumed.ToDict()))
	}
	if slept != 2 {
		t.Errorf("slept %d times for the fork's rollout", slept)
	}
	checkCalls(t, r, call([]string{"ps", "-o", "lstart=", "-p", "4242"}, map[string]*string{"LC_ALL": new("C"), "TZ": new("UTC")}, 10*time.Second))
}

func TestForkCopiesASessionThatHasEnded(t *testing.T) {
	e := setup(t)
	r := newRecorder(map[string][]run.Completed{"ps -o lstart= -p": fail("", "", 1)})
	r.outputs = []output{{stdout: forkLines(t)}}
	ref, err := e.adapter(r, nil).Fork(storedRef(t), launchSpec(e, "Review it.", "--model", "gpt-5"))
	if err != nil {
		t.Fatal(err)
	}
	d := r.calls("Detach")[0]
	want := []string{"codex", "exec", "fork", threadID1, "--json", "--skip-git-repo-check", "--model", "gpt-5", "-"}
	if !slices.Equal(d.Argv, want) || r.stdinOf(t, d) != "Review it." || ref.ID != threadID2 {
		t.Errorf("argv %q ref %s", d.Argv, model.Dumps(ref.ToDict()))
	}
	_, err = e.adapter(r, nil).Fork(model.SessionRef{Harness: "codex", Account: "work", Extra: &model.Dict{}}, launchSpec(e, "ok"))
	checkErr(t, err, "E010", "codex can't fork this session")
}

func TestResumeWithoutAnIdIsE010(t *testing.T) {
	e := setup(t)
	r := newRecorder(nil)
	_, err := e.adapter(r, nil).Resume(model.SessionRef{Harness: "codex", Account: "work", Extra: &model.Dict{}}, launchSpec(e, "ok"))
	checkErr(t, err, "E010", "codex can't resume this session")
	if len(r.Calls) != 0 {
		t.Error(r.Calls)
	}
}

func TestAttachArgvResumesTheThreadOnTheAccountsHome(t *testing.T) {
	e := setup(t)
	h := e.adapter(newRecorder(nil), nil)
	ref := model.SessionRef{Harness: "codex", Account: "work", ID: threadID1, Extra: model.NewDict("config_dir", "/x/codex-2")}
	if got := h.AttachArgv(ref); !slices.Equal(got, []string{"env", "CODEX_HOME=/x/codex-2", "codex", "resume", threadID1}) {
		t.Error(got)
	}
	ref.Extra = &model.Dict{}
	if got := h.AttachArgv(ref); !slices.Equal(got, []string{"codex", "resume", threadID1}) {
		t.Error(got)
	}
}

// stored is ref after a trip through .barn.json, as Stop and Resume get it.
func stored(t *testing.T, ref model.SessionRef) model.SessionRef {
	t.Helper()
	d, err := model.LoadsDict(model.Dumps(ref.ToDict()))
	if err != nil {
		t.Fatal(err)
	}
	back, err := model.SessionRefFromDict(d)
	if err != nil {
		t.Fatal(err)
	}
	return back
}

func storedRef(t *testing.T) model.SessionRef {
	return stored(t, model.SessionRef{Harness: "codex", Account: "work", ID: threadID1, StartedAt: clock.Now(),
		Extra: model.NewDict("config_dir", "/x", "pid", pid, "started", started, "log", "/x/stdout.jsonl")})
}

func TestStopTermsTheProcessGroupItStarted(t *testing.T) {
	e := setup(t)
	r := newRecorder(nil)
	if err := e.adapter(r, nil).Stop(storedRef(t)); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.signals(), []string{"-4242 TERM", "-4242 KILL"}) {
		t.Errorf("signals %v", r.signals())
	}
	var runs []string
	for _, c := range r.calls("") {
		runs = append(runs, strings.Join(c.Argv, " "))
	}
	if !slices.Equal(runs, []string{"ps -o lstart= -p 4242", "ps -o pid= -g 4242", "ps -o lstart= -p 4242"}) {
		t.Errorf("calls %v", runs)
	}
}

func TestStopWhenPsCantTellIsE008(t *testing.T) {
	e := setup(t)
	r := newRecorder(map[string][]run.Completed{"ps -o lstart= -p": fail("", "ps: not found", 127)})
	err := e.adapter(r, nil).Stop(storedRef(t))
	checkErr(t, err, "E008", "codex:work: ps -o lstart= -p 4242 exited 127: ps: not found")
	if len(r.signals()) != 0 {
		t.Errorf("signals %v", r.signals())
	}
}

func TestStopSignalsNothingWhenThePidIsGoneOrReused(t *testing.T) {
	e := setup(t)
	for _, reply := range [][]run.Completed{fail("", "", 1), ok("Sat Dec 19 11:30:00 2026\n")} {
		r := newRecorder(map[string][]run.Completed{"ps -o lstart= -p": reply})
		if err := e.adapter(r, nil).Stop(storedRef(t)); err != nil {
			t.Fatal(err)
		}
		if len(r.signals()) != 0 {
			t.Errorf("signals %v", r.signals())
		}
	}
}

func TestStopWithoutAPidIsE010(t *testing.T) {
	e := setup(t)
	r := newRecorder(nil)
	err := e.adapter(r, nil).Stop(model.SessionRef{Harness: "codex", Account: "work", ID: threadID1, Extra: &model.Dict{}})
	checkErr(t, err, "E010", "codex can't stop this session")
}
