package fake

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

var account = model.Account{Harness: "fake", Name: "work", ConfigDir: "/cfg/work"}

var _ harness.Constructor = New

func newFake(settings map[string]any, cacheDir string) *FakeHarness {
	return New(settings, &run.ScriptedRunner{}, cacheDir).(*FakeHarness)
}

func setup(t *testing.T) (*FakeHarness, string) {
	t.Helper()
	testutil.Isolated(t)
	tmp := t.TempDir()
	return newFake(map[string]any{}, filepath.Join(tmp, "state")), tmp
}

func spec(folder string, prompt string) model.LaunchSpec {
	return model.LaunchSpec{
		Account: account, Folder: folder, Prompt: prompt, Name: "fix-auth",
		Args: []string{"--x"}, Env: map[string]string{"A": "1"},
	}
}

func session(t *testing.T, h *FakeHarness, id string) *model.Dict {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(h.Folder(), "sessions", id+".json"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := model.LoadsDict(string(text))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func must[T any](v T, err error) func(*testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func eventsEqual(a, b []model.Event) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !model.Equal(a[i].ToDict(), b[i].ToDict()) {
			return false
		}
	}
	return true
}

func TestFolderOrder(t *testing.T) {
	testutil.Isolated(t)
	tmp := t.TempDir()
	s, d, env := filepath.Join(tmp, "s"), filepath.Join(tmp, "d"), filepath.Join(tmp, "env")
	if got := newFake(map[string]any{}, s).Folder(); got != s {
		t.Fatalf("got %s", got)
	}
	if got := newFake(map[string]any{"dir": d}, s).Folder(); got != d {
		t.Fatalf("got %s", got)
	}
	t.Setenv("BARN_FAKE_DIR", env)
	if got := newFake(map[string]any{"dir": d}, s).Folder(); got != env {
		t.Fatalf("got %s", got)
	}
}

func TestProbe(t *testing.T) {
	testutil.Isolated(t)
	tmp := t.TempDir()
	p := must(newFake(map[string]any{}, tmp).Probe(account))(t)
	if !p.Installed || p.SignedIn == nil || !*p.SignedIn || p.Version != "fake" {
		t.Fatalf("probe %+v", p)
	}
	want := map[string]bool{}
	for _, c := range model.Capabilities {
		want[c] = true
	}
	if !reflect.DeepEqual(p.Capabilities, want) {
		t.Fatalf("capabilities %v", p.Capabilities)
	}
	if !reflect.DeepEqual(p.EventKinds, map[string]bool{"harness.limit": true}) {
		t.Fatalf("event kinds %v", p.EventKinds)
	}
	p = must(newFake(map[string]any{"installed": false, "signed_out": []any{"work"}}, tmp).Probe(account))(t)
	if p.Installed || p.SignedIn == nil || *p.SignedIn {
		t.Fatalf("probe %+v", p)
	}
	p = must(newFake(map[string]any{"signed_out": []any{"other"}}, tmp).Probe(account))(t)
	if p.SignedIn == nil || !*p.SignedIn {
		t.Fatalf("probe %+v", p)
	}
}

func TestLaunchWritesRunningSession(t *testing.T) {
	h, tmp := setup(t)
	ref := must(h.Launch(spec(tmp, "do it")))(t)
	want := model.SessionRef{Harness: "fake", Account: "work", ID: "f0001", Extra: model.NewDict("config_dir", "/cfg/work"), StartedAt: clock.Now()}
	if !model.Equal(ref.ToDict(), want.ToDict()) || !ref.StartedAt.Equal(clock.Now()) {
		t.Fatalf("ref %+v", ref)
	}
	wantSession := model.NewDict(
		"id", "f0001",
		"account", "work",
		"folder", tmp,
		"name", "fix-auth",
		"prompts", []any{"do it"},
		"args", []any{"--x"},
		"env", model.NewDict("A", "1"),
		"state", "running",
		"started_at", model.IsoFormat(clock.Now()),
	)
	if got := session(t, h, "f0001"); !model.Equal(got, wantSession) {
		t.Fatalf("session %s", model.Dumps(got))
	}
	if id := must(h.Launch(spec(tmp, "do it")))(t).ID; id != "f0002" {
		t.Fatalf("second id %s", id)
	}
	if tmps, _ := filepath.Glob(filepath.Join(h.Folder(), "sessions", "*.tmp")); len(tmps) > 0 {
		t.Fatalf("temp files left: %v", tmps)
	}
}

func TestAttachArgvPrints(t *testing.T) {
	h, tmp := setup(t)
	ref := must(h.Launch(spec(tmp, "do it")))(t)
	done := run.SubprocessRunner{}.Run(h.AttachArgv(ref), run.Options{Timeout: 30 * time.Second})
	if done.Returncode != 0 || done.Stdout != "attached f0001\n" {
		t.Fatalf("got %+v", done)
	}
}

func TestStop(t *testing.T) {
	h, tmp := setup(t)
	ref := must(h.Launch(spec(tmp, "do it")))(t)
	if err := h.Stop(ref); err != nil {
		t.Fatal(err)
	}
	if state := session(t, h, "f0001").Get("state"); state != "stopped" {
		t.Fatalf("state %v", state)
	}
	if err := h.Stop(model.SessionRef{Harness: "fake", Account: "work", ID: "f0099"}); err != nil {
		t.Fatal(err)
	}
}

func TestResumeRunningMakesACopy(t *testing.T) {
	h, tmp := setup(t)
	ref := must(h.Launch(spec(tmp, "do it")))(t)
	resumed := must(h.Resume(ref, spec(tmp, "go on")))(t)
	if resumed.Harness != "fake" || resumed.Account != "work" || resumed.ID != "f0002" {
		t.Fatalf("resumed %+v", resumed)
	}
	if state := session(t, h, "f0001").Get("state"); state != "running" {
		t.Fatalf("state %v", state)
	}
	if prompts := session(t, h, "f0002").Get("prompts"); !model.Equal(prompts, []any{"do it", "go on"}) {
		t.Fatalf("prompts %v", prompts)
	}
}

func TestResumeStoppedReusesID(t *testing.T) {
	h, tmp := setup(t)
	ref := must(h.Launch(spec(tmp, "do it")))(t)
	if err := h.Stop(ref); err != nil {
		t.Fatal(err)
	}
	resumed := must(h.Resume(ref, spec(tmp, "go on")))(t)
	if resumed.ID != "f0001" {
		t.Fatalf("id %s", resumed.ID)
	}
	s := session(t, h, "f0001")
	if s.Get("state") != "running" || !model.Equal(s.Get("prompts"), []any{"do it", "go on"}) {
		t.Fatalf("session %s", model.Dumps(s))
	}
	if _, err := os.Stat(filepath.Join(h.Folder(), "sessions", "f0002.json")); err == nil {
		t.Fatal("f0002 exists")
	}
}

func TestUsage(t *testing.T) {
	h, _ := setup(t)
	if u := must(h.Usage(account))(t); u != nil {
		t.Fatalf("usage %+v", u)
	}
	usage := model.Usage{Windows: []model.UsageWindow{{Name: "weekly", UsedPct: 81, ResetsAt: clock.Now(), Status: "allowed_warning"}}, ReadAt: clock.Now()}
	write(t, filepath.Join(h.Folder(), "usage-work.json"), model.Dumps(usage.ToJSON()))
	got := must(h.Usage(account))(t)
	if got == nil || !model.Equal(got.ToJSON(), usage.ToJSON()) {
		t.Fatalf("usage %+v", got)
	}
}

func TestEventsAfterSince(t *testing.T) {
	h, _ := setup(t)
	if got := must(h.Events(account, clock.Now()))(t); len(got) != 0 {
		t.Fatalf("events %+v", got)
	}
	old := model.Event{Kind: "harness.limit", Source: "fake", At: clock.Now().Add(-time.Hour), Account: "fake:work"}
	recent := model.Event{Kind: "harness.limit", Source: "fake", At: clock.Now().Add(time.Hour), Account: "fake:work", Data: model.NewDict("w", 1)}
	lines := []string{model.Dumps(old.ToDict()), model.Dumps(recent.ToDict())}
	write(t, filepath.Join(h.Folder(), "events-work.jsonl"), strings.Join(lines, "\n")+"\n")
	if got := must(h.Events(account, clock.Now()))(t); !eventsEqual(got, []model.Event{recent}) {
		t.Fatalf("events %+v", got)
	}
}

func TestEventsDeriveLimitsFromUsage(t *testing.T) {
	h, _ := setup(t)
	resets := clock.Now().Add(2 * time.Hour)
	usage := model.Usage{
		Windows: []model.UsageWindow{
			{Name: "5-hour", UsedPct: 100, ResetsAt: resets, Status: "rejected"},
			{Name: "weekly", UsedPct: 40, ResetsAt: resets.Add(72 * time.Hour), Status: "allowed"},
		},
		ReadAt: clock.Now(),
	}
	write(t, filepath.Join(h.Folder(), "usage-work.json"), model.Dumps(usage.ToJSON()))
	want := []model.Event{{
		Kind: "harness.limit", Source: "fake", At: clock.Now(), Account: "fake:work",
		Data: model.NewDict("window", "5-hour", "used_pct", 100.0, "resets_at", model.IsoFormat(resets), "status", "rejected"),
	}}
	if got := must(h.Events(account, clock.Now().Add(-time.Minute)))(t); !eventsEqual(got, want) {
		t.Fatalf("events %+v", got)
	}
}

func TestEventsRejectedWindowBelow100IsALimit(t *testing.T) {
	h, _ := setup(t)
	usage := model.Usage{Windows: []model.UsageWindow{{Name: "weekly", UsedPct: 80, Status: "rejected"}}, ReadAt: clock.Now()}
	write(t, filepath.Join(h.Folder(), "usage-work.json"), model.Dumps(usage.ToJSON()))
	got := must(h.Events(account, clock.Now()))(t)
	if len(got) != 1 {
		t.Fatalf("events %+v", got)
	}
	want := model.NewDict("window", "weekly", "used_pct", 80.0, "resets_at", nil, "status", "rejected")
	if !model.Equal(got[0].Data, want) {
		t.Fatalf("data %s", model.Dumps(got[0].Data))
	}
}

func TestEventsFromFileAndUsageTogether(t *testing.T) {
	h, _ := setup(t)
	line := model.Event{Kind: "harness.other", Source: "fake", At: clock.Now().Add(time.Minute), Account: "fake:work"}
	usage := model.Usage{Windows: []model.UsageWindow{{Name: "5-hour", UsedPct: 100, Status: "allowed"}}, ReadAt: clock.Now()}
	write(t, filepath.Join(h.Folder(), "events-work.jsonl"), model.Dumps(line.ToDict())+"\n")
	write(t, filepath.Join(h.Folder(), "usage-work.json"), model.Dumps(usage.ToJSON()))
	var kinds []string
	for _, e := range must(h.Events(account, clock.Now()))(t) {
		kinds = append(kinds, e.Kind)
	}
	if !reflect.DeepEqual(kinds, []string{"harness.other", "harness.limit"}) {
		t.Fatalf("kinds %v", kinds)
	}
}
