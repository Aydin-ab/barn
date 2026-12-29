package commands_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/commands"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/harness/fake"
	"github.com/Aydin-ab/barn/internal/harness/registry"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

// stopPatch changes the fake harness: a nil stop keeps the fake's own, and noStop drops "stop" from the probe's
// capabilities.
type stopPatch struct {
	stop   func(model.SessionRef) error
	noStop bool
}

type patchedFake struct {
	*fake.FakeHarness
	p *stopPatch
}

func (h *patchedFake) Probe(account model.Account) (model.Probe, error) {
	probe, err := h.FakeHarness.Probe(account)
	if err == nil && h.p.noStop {
		caps := map[string]bool{}
		for k, v := range probe.Capabilities {
			caps[k] = v
		}
		delete(caps, "stop")
		probe.Capabilities = caps
	}
	return probe, err
}

func (h *patchedFake) Stop(ref model.SessionRef) error {
	if h.p.stop != nil {
		return h.p.stop(ref)
	}
	return h.FakeHarness.Stop(ref)
}

func patchFake(t *testing.T) *stopPatch {
	t.Helper()
	p := &stopPatch{}
	real := registry.Builtins["fake"]
	registry.Builtins["fake"] = func(settings map[string]any, runner run.Runner, cacheDir string) harness.Harness {
		return &patchedFake{real(settings, runner, cacheDir).(*fake.FakeHarness), p}
	}
	t.Cleanup(func() { registry.Builtins["fake"] = real })
	return p
}

// lifecycleBarn is the fake on tmp with the task fix-auth to do. It returns the Barn and tmp.
func lifecycleBarn(t *testing.T) (*app.Barn, string) {
	t.Helper()
	return lifecycleBarnWith(t, "")
}

// lifecycleBarnWith is lifecycleBarn with more config, such as accounts on other harnesses.
func lifecycleBarnWith(t *testing.T, more string) (*app.Barn, string) {
	t.Helper()
	home := testutil.Isolated(t)
	tmp := t.TempDir()
	t.Setenv("BARN_FAKE_DIR", filepath.Join(tmp, "fake"))
	path := filepath.Join(tmp, "config.toml")
	write(t, path, `tasks_dir = "`+filepath.Join(home, "Tasks")+`"`+"\ndefault_account = \"fake:work\"\n[accounts.fake]\nwork = \""+tmp+"\"\n"+more)
	cfg, err := config.LoadConfig(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Attach runs each harness's attach command.
	b := app.FromConfig(cfg, &run.ScriptedRunner{Script: map[string][]run.Completed{"python3 -c": {{}}, "env": {{}}, "claude": {{}}, "codex": {{}}, "grok": {{}}}})
	meta := model.NewDict("type", "coding", "created", model.Date{Year: 2026, Month: 12, Day: 18})
	if _, err := b.Store.Create("fix-auth", meta, "# fix-auth\n"); err != nil {
		t.Fatal(err)
	}
	commands.SetLoad(t, b)
	return b, tmp
}

func runner(b *app.Barn) *run.ScriptedRunner { return b.Runner.(*run.ScriptedRunner) }

func execs(b *app.Barn) [][]string {
	out := [][]string{}
	for _, c := range runner(b).Calls {
		if c.Exec {
			out = append(out, c.Argv)
		}
	}
	return out
}

func fakeArgs(t *testing.T, tmp, id string) []any {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(tmp, "fake", "sessions", id+".json"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := model.LoadsDict(string(text))
	if err != nil {
		t.Fatal(err)
	}
	args, _ := data.Get("args").([]any)
	return args
}

func move(t *testing.T, b *app.Barn, name string, to model.Status) {
	t.Helper()
	task, err := b.Store.Find(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Store.SetStatus(task, to); err != nil {
		t.Fatal(err)
	}
}

func expect(t *testing.T, argv []string, wantCode int, wantOut, wantErr string) {
	t.Helper()
	code, out, errOut := barn(t, argv...)
	if code != wantCode || out != wantOut || errOut != wantErr {
		t.Errorf("%v: got %d %q %q, want %d %q %q", argv, code, out, errOut, wantCode, wantOut, wantErr)
	}
}

func TestStartText(t *testing.T) {
	b, _ := lifecycleBarn(t)
	expect(t, []string{"start", "fix", "--no-open"}, 0, "Started fix-auth on fake:work in ~/Tasks/fix-auth (session f0001).\n", "")
	if got := execs(b); len(got) != 0 {
		t.Errorf("execs: %v", got)
	}
}

func TestStartJSONDoesNotOpenAndPassesArgs(t *testing.T) {
	b, tmp := lifecycleBarn(t)
	code, out, _ := barn(t, "start", "fix-auth", "--work-dir", tmp, "--json", "--", "--model", "x")
	data, err := model.LoadsDict(out)
	if err != nil {
		t.Fatalf("%q: %v", out, err)
	}
	task := data.Get("task").(*model.Dict)
	if code != 0 || data.Get("api_version") != 1 || task.Get("status") != "in_progress" || task.Get("work_dir") != tmp {
		t.Errorf("got %d %s", code, model.Dumps(data))
	}
	if task.Get("session_id") != "f0001" || task.Get("account") != "fake:work" {
		t.Errorf("got %s", model.Dumps(data))
	}
	if got := fakeArgs(t, tmp, "f0001"); !reflect.DeepEqual(got, []any{"--model", "x"}) {
		t.Errorf("args: %v", got)
	}
	if got := execs(b); len(got) != 0 {
		t.Errorf("execs: %v", got)
	}
}

func TestStartError(t *testing.T) {
	lifecycleBarn(t)
	expect(t, []string{"start", "fix-auth", "--account", "fake:nobody"}, 1, "", "barn: E007 no account fake:nobody in config\n")
}

func TestAttachReturnsTheExitCode(t *testing.T) {
	b, _ := lifecycleBarn(t)
	barn(t, "start", "fix-auth", "--no-open")
	task, err := b.Store.Find("fix-auth")
	if err != nil {
		t.Fatal(err)
	}
	h, err := b.Harness("fake")
	if err != nil {
		t.Fatal(err)
	}
	argv := h.AttachArgv(*task.State.Current())
	runner(b).Script[strings.Join(argv[:2], " ")] = []run.Completed{{Returncode: 4}}
	if code, _, _ := barn(t, "attach", "fix-auth"); code != 4 {
		t.Errorf("code %d", code)
	}
	if got := execs(b); !reflect.DeepEqual(got, [][]string{argv}) {
		t.Errorf("execs: %v", got)
	}
}

func TestAttachJSONPrintsTheArgvAndDoesntAttach(t *testing.T) {
	b, _ := lifecycleBarn(t)
	barn(t, "start", "fix-auth", "--no-open")
	task, err := b.Store.Find("fix-auth")
	if err != nil {
		t.Fatal(err)
	}
	h, err := b.Harness("fake")
	if err != nil {
		t.Fatal(err)
	}
	argv := h.AttachArgv(*task.State.Current())
	code, data := runJSON(t, "attach", "fix-auth")
	if code != 0 || dig(data, "task", "name") != "fix-auth" || model.Dumps(data.Get("attach")) != model.Dumps(argv) {
		t.Errorf("got %d %s", code, model.Dumps(data))
	}
	var keys []string
	for _, item := range data.Items() {
		keys = append(keys, model.PyStr(item.Key))
	}
	if !reflect.DeepEqual(keys, []string{"api_version", "task", "attach", "work_dir"}) {
		t.Errorf("keys %q", keys)
	}
	if got := execs(b); len(got) != 0 {
		t.Errorf("execs: %v", got)
	}
}

func TestAttachJSONWithoutASession(t *testing.T) {
	lifecycleBarn(t)
	code, out, errOut := barn(t, "attach", "fix-auth", "--json")
	want := `{"api_version": 1, "error": {"code": "E013", "message": "fix-auth has no session"}}` + "\n"
	if code != 1 || out != want || errOut != "barn: E013 fix-auth has no session\n" {
		t.Errorf("got %d %q %q", code, out, errOut)
	}
}

func TestAttachWithoutASession(t *testing.T) {
	lifecycleBarn(t)
	expect(t, []string{"attach", "fix-auth"}, 1, "", "barn: E013 fix-auth has no session\n")
}

func TestFinishReopenAndReset(t *testing.T) {
	b, _ := lifecycleBarn(t)
	barn(t, "start", "fix-auth", "--no-open")
	expect(t, []string{"finish", "fix-auth"}, 0, "Finished fix-auth. Session f0001 stopped.\n", "")
	expect(t, []string{"reopen", "fix-auth", "--fresh", "--no-open"}, 0, "Reopened fix-auth on fake:work (session f0002).\n", "")
	expect(t, []string{"reset", "fix-auth"}, 0, "Reset fix-auth. Session f0002 stopped.\n", "")
	if code, _, _ := barn(t, "reset", "fix-auth", "--json"); code != 1 {
		t.Errorf("second reset: %d", code)
	}
	want := []string{"task.started", "task.finished", "task.reopened", "task.reset"}
	if got := kinds(emitted(t, b)); !reflect.DeepEqual(got, want) {
		t.Errorf("kinds: %v", got)
	}
}

func TestResetWithoutASession(t *testing.T) {
	b, _ := lifecycleBarn(t)
	move(t, b, "fix-auth", model.InProgress)
	expect(t, []string{"reset", "fix-auth"}, 0, "Reset fix-auth.\n", "")
}

func TestResetKeepSessionText(t *testing.T) {
	lifecycleBarn(t)
	barn(t, "start", "fix-auth", "--no-open")
	expect(t, []string{"reset", "fix-auth", "--keep-session"}, 0, "Reset fix-auth. Session f0001 on fake:work is still running.\n", "")
}

func TestResetTextWhenStopFails(t *testing.T) {
	patch := patchFake(t)
	lifecycleBarn(t)
	barn(t, "start", "fix-auth", "--no-open")
	patch.stop = func(model.SessionRef) error { return errs.New("E008", "fake:work", "gone") }
	expect(t, []string{"reset", "fix-auth"}, 0, "Reset fix-auth. Session f0001 on fake:work is still running.\n",
		"barn: warning: session f0001 on fake:work is still running: fake:work: gone\n")
}

func TestResetJSON(t *testing.T) {
	lifecycleBarn(t)
	barn(t, "start", "fix-auth", "--no-open")
	code, data := runJSON(t, "reset", "fix-auth")
	keys := []any{"api_version", "task"}
	if code != 0 || !reflect.DeepEqual(data.Keys(), keys) || dig(data, "task", "status") != "todo" {
		t.Errorf("got %d %s", code, model.Dumps(data))
	}
	code, data = runJSON(t, "start", "fix-auth", "--no-open")
	if code != 0 {
		t.Fatalf("start: %d %s", code, model.Dumps(data))
	}
	code, data = runJSON(t, "reset", "--keep-session", "fix-auth")
	if code != 0 || !reflect.DeepEqual(data.Keys(), keys) || dig(data, "task", "status") != "todo" {
		t.Errorf("keep-session: %d %s", code, model.Dumps(data))
	}
}

func TestFinishKeepSessionText(t *testing.T) {
	lifecycleBarn(t)
	barn(t, "start", "fix-auth", "--no-open")
	expect(t, []string{"finish", "fix-auth", "--keep-session"}, 0, "Finished fix-auth. Session f0001 on fake:work is still running.\n", "")
}

func TestFinishTextWhenStopFails(t *testing.T) {
	patch := patchFake(t)
	lifecycleBarn(t)
	barn(t, "start", "fix-auth", "--no-open")
	patch.stop = func(model.SessionRef) error { return errs.New("E008", "fake:work", "gone") }
	expect(t, []string{"finish", "fix-auth"}, 0, "Finished fix-auth. Session f0001 on fake:work is still running.\n",
		"barn: warning: session f0001 on fake:work is still running: fake:work: gone\n")
}

func TestFinishTextWithoutASession(t *testing.T) {
	b, _ := lifecycleBarn(t)
	move(t, b, "fix-auth", model.InProgress)
	expect(t, []string{"finish", "fix-auth"}, 0, "Finished fix-auth.\n", "")
}

func TestFinishJSON(t *testing.T) {
	lifecycleBarn(t)
	barn(t, "start", "fix-auth", "--no-open")
	code, data := runJSON(t, "finish", "fix-auth")
	keys := []any{"api_version", "task"}
	if code != 0 || !reflect.DeepEqual(data.Keys(), keys) || dig(data, "task", "status") != "done" {
		t.Errorf("got %d %s", code, model.Dumps(data))
	}
}

func TestFinishForce(t *testing.T) {
	b, _ := lifecycleBarn(t)
	barn(t, "start", "fix-auth", "--no-open")
	b.Config.Steps.Set("check_finish", config.RecipeStep{Handlers: []config.HandlerSpec{{Kind: "shell", Value: "check"}}})
	runner(b).Script["/bin/sh -c check"] = []run.Completed{{Returncode: 1, Stderr: "nope\n"}}
	expect(t, []string{"finish", "fix-auth"}, 1, "", "barn: E009 step check_finish failed: exit 1: nope\n")
	code, out, errOut := barn(t, "finish", "fix-auth", "--force", "--json")
	data, err := model.LoadsDict(out)
	if err != nil || code != 0 || dig(data, "task", "status") != "done" {
		t.Errorf("got %d %q %v", code, out, err)
	}
	if !strings.Contains(errOut, "warning") {
		t.Errorf("stderr: %q", errOut)
	}
}

func TestRestartPrintsTheSessionAndPassesArgs(t *testing.T) {
	_, tmp := lifecycleBarn(t)
	barn(t, "start", "fix-auth", "--no-open")
	code, out, errOut := barn(t, "restart", "fix-auth", "--no-open", "--", "--model", "y")
	if code != 0 {
		t.Fatalf("restart: %d %q", code, errOut)
	}
	if out != "Restarted fix-auth on fake:work (session f0001).\n" {
		t.Errorf("got %q", out)
	}
	if got := fakeArgs(t, tmp, "f0001"); !reflect.DeepEqual(got, []any{"--model", "y"}) {
		t.Errorf("args: %v", got)
	}
}

func TestReopenArgsReachTheLaunch(t *testing.T) {
	_, tmp := lifecycleBarn(t)
	barn(t, "start", "fix-auth", "--no-open")
	barn(t, "finish", "fix-auth")
	if code, _, errOut := barn(t, "reopen", "fix-auth", "--fresh", "--no-open", "--", "--model", "y"); code != 0 {
		t.Fatalf("reopen: %d %q", code, errOut)
	}
	if got := fakeArgs(t, tmp, "f0002"); !reflect.DeepEqual(got, []any{"--model", "y"}) {
		t.Errorf("args: %v", got)
	}
}

// A sidecar id that isn't one of the harness's would open the harness's own session picker, so attach stops.
func TestAttachRefusesAMalformedSessionID(t *testing.T) {
	const uuid = "0199a213-81c0-7800-8aa1-bbab2a035a53"
	for harnessName, good := range map[string]string{"claude-code": "46457969", "codex": uuid, "grok": uuid} {
		b, _ := lifecycleBarnWith(t, "[accounts."+harnessName+"]\nwork = \""+t.TempDir()+"\"\n")
		task, err := b.Store.Find("fix-auth")
		if err != nil {
			t.Fatal(err)
		}
		save := func(id string) {
			task.State.Sessions = []model.SessionRef{{Harness: harnessName, Account: "work", ID: id, Extra: model.NewDict(), StartedAt: testutil.FixedNow}}
			if err := b.Store.SaveState(task); err != nil {
				t.Fatal(err)
			}
		}
		for _, bad := range []string{"nope", "attach", "resume", "-r", good + " "} {
			save(bad)
			message := "fix-auth has no session: \"" + bad + "\" in .barn.json isn't a " + harnessName + " session id"
			expect(t, []string{"attach", "fix-auth"}, 1, "", "barn: E013 "+message+"\n")
			code, data := runJSON(t, "attach", "fix-auth")
			if code != 1 || dig(data, "error", "code") != "E013" || dig(data, "error", "message") != message {
				t.Errorf("%s %q: %d %s", harnessName, bad, code, model.Dumps(data))
			}
		}
		if got := execs(b); len(got) != 0 {
			t.Errorf("%s: execs %v", harnessName, got)
		}
		save(good)
		if code, data := runJSON(t, "attach", "fix-auth"); code != 0 || !strings.Contains(model.Dumps(data.Get("attach")), good) {
			t.Errorf("%s: %d %s", harnessName, code, model.Dumps(data))
		}
		barn(t, "attach", "fix-auth")
		if got := execs(b); len(got) != 1 {
			t.Errorf("%s: execs %v", harnessName, got)
		}
	}
}
