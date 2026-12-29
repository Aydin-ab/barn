package lifecycle

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/harness/fake"
	"github.com/Aydin-ab/barn/internal/harness/registry"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

var now = testutil.FixedNow

// patches stand in for Python's monkeypatch.setattr(FakeHarness, ...): a nil field keeps the fake's own.
type patches struct {
	launch   func(model.LaunchSpec) (model.SessionRef, error)
	stop     func(model.SessionRef) error
	resume   func(model.SessionRef, model.LaunchSpec) (model.SessionRef, error)
	attach   func(model.SessionRef) []string
	running  func(model.SessionRef) (bool, error)
	noStop   bool
	noResume bool
	noStatus bool
	noSend   bool
}

type patchedFake struct {
	*fake.FakeHarness
	p *patches
}

func (h *patchedFake) Probe(account model.Account) (model.Probe, error) {
	probe, err := h.FakeHarness.Probe(account)
	if err == nil && (h.p.noStop || h.p.noResume || h.p.noStatus || h.p.noSend) {
		caps := map[string]bool{}
		for k, v := range probe.Capabilities {
			caps[k] = v
		}
		if h.p.noStop {
			delete(caps, "stop")
		}
		if h.p.noResume {
			delete(caps, "resume")
		}
		if h.p.noStatus {
			delete(caps, "status")
		}
		if h.p.noSend {
			delete(caps, "send")
		}
		probe.Capabilities = caps
	}
	return probe, err
}

func (h *patchedFake) Launch(spec model.LaunchSpec) (model.SessionRef, error) {
	if h.p.launch != nil {
		return h.p.launch(spec)
	}
	return h.FakeHarness.Launch(spec)
}

func (h *patchedFake) Stop(ref model.SessionRef) error {
	if h.p.stop != nil {
		return h.p.stop(ref)
	}
	return h.FakeHarness.Stop(ref)
}

func (h *patchedFake) Resume(ref model.SessionRef, spec model.LaunchSpec) (model.SessionRef, error) {
	if h.p.resume != nil {
		return h.p.resume(ref, spec)
	}
	return h.FakeHarness.Resume(ref, spec)
}

func (h *patchedFake) Running(refs ...model.SessionRef) ([]bool, error) {
	if h.p.running == nil {
		return h.FakeHarness.Running(refs...)
	}
	out := make([]bool, len(refs))
	for i, ref := range refs {
		running, err := h.p.running(ref)
		if err != nil {
			return nil, err
		}
		out[i] = running
	}
	return out, nil
}

func (h *patchedFake) AttachArgv(ref model.SessionRef) []string {
	if h.p.attach != nil {
		return h.p.attach(ref)
	}
	return h.FakeHarness.AttachArgv(ref)
}

type fixture struct {
	t       *testing.T
	tmp     string
	fakeDir string
	patch   *patches
	stderr  *bytes.Buffer
}

// newFixture is the make fixture's shared part: an isolated test, BARN_FAKE_DIR, the patchable fake and a
// captured stderr.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	testutil.Isolated(t)
	f := &fixture{t: t, tmp: t.TempDir(), patch: &patches{}, stderr: &bytes.Buffer{}}
	f.fakeDir = filepath.Join(f.tmp, "fake")
	t.Setenv("BARN_FAKE_DIR", f.fakeDir)
	if err := os.Mkdir(filepath.Join(f.tmp, "acct"), 0o755); err != nil {
		t.Fatal(err)
	}
	real := registry.Builtins["fake"]
	registry.Builtins["fake"] = func(settings map[string]any, runner run.Runner, cacheDir string) harness.Harness {
		return &patchedFake{real(settings, runner, cacheDir).(*fake.FakeHarness), f.patch}
	}
	oldStderr := errs.Stderr
	errs.Stderr = f.stderr
	t.Cleanup(func() {
		registry.Builtins["fake"] = real
		errs.Stderr = oldStderr
	})
	return f
}

// barn builds a Barn over the test config plus toml, with a ScriptedRunner answering script, and no task.
func (f *fixture) barn(toml string, script map[string][]run.Completed) *app.Barn {
	f.t.Helper()
	acct := filepath.Join(f.tmp, "acct")
	path := filepath.Join(f.tmp, "config.toml")
	text := fmt.Sprintf("tasks_dir = %q\ndefault_account = \"fake:work\"\n[accounts.fake]\nwork = %q\nother = %q\n%s\n",
		filepath.Join(f.tmp, "Tasks"), acct, acct, toml)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
	cfg, err := config.LoadConfig(path, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	if script == nil {
		script = map[string][]run.Completed{}
	}
	if _, set := script["python3 -c"]; !set {
		script["python3 -c"] = []run.Completed{{}} // the fake harness's attach command
	}
	return app.FromConfig(cfg, &run.ScriptedRunner{Script: script})
}

// make is the Python make fixture: a Barn with the task fix-auth in todo.
func (f *fixture) make(toml string, script map[string][]run.Completed) *app.Barn {
	f.t.Helper()
	b := f.barn(toml, script)
	meta := model.NewDict("type", "coding", "created", model.Date{Year: 2026, Month: 12, Day: 18})
	if _, err := b.Store.Create("fix-auth", meta, "# fix-auth\n"); err != nil {
		f.t.Fatal(err)
	}
	return b
}

func sh(command string) string { return "/bin/sh -c " + command }

func ok(stdout string) []run.Completed { return []run.Completed{{Stdout: stdout}} }

func fails(code int, stderr string) []run.Completed {
	return []run.Completed{{Returncode: code, Stderr: stderr}}
}

func (f *fixture) session(id string) *model.Dict {
	f.t.Helper()
	data, err := os.ReadFile(filepath.Join(f.fakeDir, "sessions", id+".json"))
	if err != nil {
		f.t.Fatal(err)
	}
	d, err := model.LoadsDict(string(data))
	if err != nil {
		f.t.Fatal(err)
	}
	return d
}

func (f *fixture) sessionsExist() bool {
	_, err := os.Stat(filepath.Join(f.fakeDir, "sessions"))
	return err == nil
}

// kinds is each logged event as "kind task account data-as-JSON".
func kinds(t *testing.T, b *app.Barn) []string {
	t.Helper()
	evs, err := b.Log.Read(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, e := range evs {
		out = append(out, strings.Join([]string{e.Kind, e.Task, e.Account, model.Dumps(e.Data)}, " "))
	}
	return out
}

func kindsOnly(t *testing.T, b *app.Barn) []string {
	out := []string{}
	for _, k := range kinds(t, b) {
		out = append(out, strings.Fields(k)[0])
	}
	return out
}

func lastKind(t *testing.T, b *app.Barn) string {
	t.Helper()
	all := kinds(t, b)
	if len(all) == 0 {
		t.Fatal("no events")
	}
	return all[len(all)-1]
}

func event(kind, task, account string, data ...any) string {
	return strings.Join([]string{kind, task, account, model.Dumps(model.NewDict(data...))}, " ")
}

func calls(b *app.Barn) []run.Call { return b.Runner.(*run.ScriptedRunner).Calls }

func execs(b *app.Barn) [][]string {
	out := [][]string{}
	for _, c := range calls(b) {
		if c.Exec {
			out = append(out, c.Argv)
		}
	}
	return out
}

func attachArgv(id string) []string {
	return []string{"python3", "-c", fmt.Sprintf("print('attached %s')", id)}
}

func sameExecs(t *testing.T, b *app.Barn, want ...[]string) {
	t.Helper()
	got := execs(b)
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("execs %q, want %q", got, want)
	}
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func code(t *testing.T, err error, want string) *errs.Error {
	t.Helper()
	var e *errs.Error
	if !errors.As(err, &e) || e.Code != want {
		t.Fatalf("got %v, want %s", err, want)
	}
	return e
}

func find(t *testing.T, b *app.Barn, name string) *model.Task {
	t.Helper()
	task, err := b.Store.Find(name)
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func move(t *testing.T, b *app.Barn, name string, to model.Status) {
	t.Helper()
	if _, err := b.Store.SetStatus(find(t, b, name), to); err != nil {
		t.Fatal(err)
	}
}

func ids(task *model.Task) string {
	out := []string{}
	for _, r := range task.State.Sessions {
		out = append(out, r.ID)
	}
	return strings.Join(out, " ")
}

func endeds(task *model.Task) string {
	out := []string{}
	for _, r := range task.State.Sessions {
		ended := r.Ended
		if ended == "" {
			ended = "None"
		}
		out = append(out, r.ID+":"+ended)
	}
	return strings.Join(out, " ")
}

func strs(v any) []string {
	list, _ := v.([]any)
	out := []string{}
	for _, x := range list {
		out = append(out, fmt.Sprint(x))
	}
	return out
}

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func eqList(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
