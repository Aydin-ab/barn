package accounts

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/harness/fake"
	"github.com/Aydin-ab/barn/internal/harness/registry"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

var fixedNow = testutil.FixedNow

func makeBarn(t *testing.T, extra string) (*app.Barn, string) {
	t.Helper()
	testutil.Isolated(t)
	Warned = map[string]bool{}
	tmp := t.TempDir()
	path := filepath.Join(tmp, "config.toml")
	text := "tasks_dir = \"" + filepath.Join(tmp, "Tasks") + "\"\n" +
		"[accounts.fake]\n" +
		"work = \"" + filepath.Join(tmp, "fake-work") + "\"\n" +
		"second = \"" + filepath.Join(tmp, "fake-second") + "\"\n" + extra
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return loadBarn(t, path), tmp
}

func loadBarn(t *testing.T, path string) *app.Barn {
	t.Helper()
	cfg, err := config.LoadConfig(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	return app.FromConfig(cfg, &run.ScriptedRunner{})
}

func mustHarness(t *testing.T, b *app.Barn, name string) harness.Harness {
	t.Helper()
	h, err := b.Harness(name)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func fakeDir(t *testing.T, b *app.Barn) string {
	return mustHarness(t, b, "fake").(*fake.FakeHarness).Folder()
}

func account(t *testing.T, b *app.Barn, on string) model.Account {
	t.Helper()
	a, err := b.Account(on)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func writeUsage(t *testing.T, b *app.Barn, name string, pct float64, status string) *model.Usage {
	t.Helper()
	usage := &model.Usage{
		Windows: []model.UsageWindow{{Name: "weekly", UsedPct: pct, ResetsAt: fixedNow.Add(48 * time.Hour), Status: status}},
		ReadAt:  clock.Now(),
	}
	folder := fakeDir(t, b)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "usage-"+name+".json"), []byte(model.Dumps(usage.CacheJSON())), 0o644); err != nil {
		t.Fatal(err)
	}
	return usage
}

func cacheFile(b *app.Barn, name string) string {
	return filepath.Join(b.Config.CacheDir, "accounts", "fake-"+name+".json")
}

func readJSON(t *testing.T, path string) *model.Dict {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	d, err := model.LoadsDict(string(text))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func view(t *testing.T, b *app.Barn, on string, refresh, withUsage bool) AccountView {
	t.Helper()
	v, err := View(b, account(t, b, on), refresh, withUsage)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func same(t *testing.T, got, want any) {
	t.Helper()
	if g, w := model.Dumps(got), model.Dumps(want); g != w {
		t.Fatalf("got  %s\nwant %s", g, w)
	}
}

func sameUsage(t *testing.T, got, want *model.Usage) {
	t.Helper()
	if got == nil || want == nil {
		if got != want {
			t.Fatalf("got %v, want %v", got, want)
		}
		return
	}
	same(t, got.ToJSON(), want.ToJSON())
}

func pct(t *testing.T, v AccountView) float64 {
	t.Helper()
	if v.Usage == nil {
		t.Fatal("no usage")
	}
	return v.Usage.Windows[0].UsedPct
}

func captureStderr(t *testing.T) *strings.Builder {
	var b strings.Builder
	old := errs.Stderr
	errs.Stderr = &b
	t.Cleanup(func() { errs.Stderr = old })
	return &b
}

// replaceFake swaps the fake adapter for wrap(fake) while the test runs, as Python's monkeypatch does.
func replaceFake(t *testing.T, wrap func(harness.Harness) harness.Harness) {
	old := registry.Builtins["fake"]
	registry.Builtins["fake"] = func(settings map[string]any, runner run.Runner, cacheDir string) harness.Harness {
		return wrap(old(settings, runner, cacheDir))
	}
	t.Cleanup(func() { registry.Builtins["fake"] = old })
}

func TestLiveReadWritesTheCache(t *testing.T) {
	b, _ := makeBarn(t, "")
	usage := writeUsage(t, b, "work", 81.0, "allowed")
	v := view(t, b, "fake:work", false, true)
	if !v.Probe.Installed || v.Probe.SignedIn == nil || !*v.Probe.SignedIn {
		t.Fatalf("probe %v", v.Probe)
	}
	sameUsage(t, v.Usage, usage)
	if !v.ReadAt.Equal(fixedNow) || v.AtLimit() {
		t.Fatalf("read_at %v at_limit %v", v.ReadAt, v.AtLimit())
	}
	same(t, readJSON(t, cacheFile(b, "work")), model.NewDict(
		"probe", v.Probe.ToJSON(),
		"usage", usage.CacheJSON(),
		"previous", nil,
		"usage_read", true,
		"read_at", model.IsoFormat(fixedNow),
	))
	tmps, _ := filepath.Glob(filepath.Join(filepath.Dir(cacheFile(b, "work")), ".*.tmp"))
	if len(tmps) != 0 {
		t.Fatal(tmps)
	}
}

func TestAUsageReadWritesUnderTheCacheFolderOnly(t *testing.T) {
	b, _ := makeBarn(t, "")
	writeUsage(t, b, "work", 81.0, "allowed")
	view(t, b, "fake:work", false, true)
	want := filepath.Join(os.Getenv("XDG_CACHE_HOME"), "barn", "accounts", "fake-work.json")
	if readJSON(t, want).Get("usage") == nil {
		t.Fatalf("no usage in %s", want)
	}
	if left, err := os.ReadDir(b.Config.StateDir); err == nil && len(left) != 0 {
		t.Fatalf("the state folder holds %v", left)
	}
}

func TestFreshCacheIsUsed(t *testing.T) {
	b, _ := makeBarn(t, "")
	writeUsage(t, b, "work", 81.0, "allowed")
	view(t, b, "fake:work", false, true)
	writeUsage(t, b, "work", 99.0, "allowed")
	clock.Set(fixedNow.Add(14 * time.Minute))
	v := view(t, b, "fake:work", false, true)
	if pct(t, v) != 81.0 || !v.ReadAt.Equal(fixedNow) {
		t.Fatal(v)
	}
}

func TestStaleCacheIsReadAgain(t *testing.T) {
	b, _ := makeBarn(t, "")
	writeUsage(t, b, "work", 81.0, "allowed")
	view(t, b, "fake:work", false, true)
	writeUsage(t, b, "work", 99.0, "allowed")
	clock.Set(fixedNow.Add(15 * time.Minute))
	v := view(t, b, "fake:work", false, true)
	if pct(t, v) != 99.0 || !v.ReadAt.Equal(fixedNow.Add(15*time.Minute)) {
		t.Fatal(v)
	}
}

func TestUsageIntervalFromConfig(t *testing.T) {
	b, _ := makeBarn(t, "[harness.fake]\nusage_interval = \"6m\"\n")
	writeUsage(t, b, "work", 81.0, "allowed")
	view(t, b, "fake:work", false, true)
	writeUsage(t, b, "work", 99.0, "allowed")
	clock.Set(fixedNow.Add(7 * time.Minute))
	if pct(t, view(t, b, "fake:work", false, true)) != 99.0 {
		t.Fatal("cache not refreshed")
	}
}

func TestRefreshIgnoresTheCache(t *testing.T) {
	b, _ := makeBarn(t, "")
	writeUsage(t, b, "work", 81.0, "allowed")
	view(t, b, "fake:work", false, true)
	writeUsage(t, b, "work", 100.0, "allowed")
	v := view(t, b, "fake:work", true, true)
	if pct(t, v) != 100.0 || !v.AtLimit() {
		t.Fatal(v)
	}
}

func TestWithoutUsage(t *testing.T) {
	b, _ := makeBarn(t, "")
	writeUsage(t, b, "work", 81.0, "allowed")
	v := view(t, b, "fake:work", false, false)
	if v.Usage != nil {
		t.Fatal(v.Usage)
	}
	if readJSON(t, cacheFile(b, "work")).Get("usage") != nil {
		t.Fatal("usage cached")
	}
	if view(t, b, "fake:work", false, false).Usage != nil {
		t.Fatal("usage without usage")
	}
	if view(t, b, "fake:work", false, true).Usage == nil {
		t.Fatal("no usage")
	}
}

func TestCacheWithUsageServesWithoutUsage(t *testing.T) {
	b, _ := makeBarn(t, "")
	usage := writeUsage(t, b, "work", 81.0, "allowed")
	view(t, b, "fake:work", false, true)
	if err := os.Remove(filepath.Join(fakeDir(t, b), "usage-work.json")); err != nil {
		t.Fatal(err)
	}
	sameUsage(t, view(t, b, "fake:work", false, false).Usage, usage)
}

func TestCacheWithoutUsageCapabilityIsUsed(t *testing.T) {
	b, _ := makeBarn(t, "")
	yes := true
	probe := model.Probe{Installed: true, SignedIn: &yes, Version: "x", Capabilities: map[string]bool{"stop": true}}
	path := cacheFile(b, "work")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data := model.NewDict("probe", probe.ToJSON(), "usage", nil, "read_at", model.IsoFormat(fixedNow))
	if err := os.WriteFile(path, []byte(model.Dumps(data)), 0o644); err != nil {
		t.Fatal(err)
	}
	writeUsage(t, b, "work", 81.0, "allowed")
	v := view(t, b, "fake:work", false, true)
	same(t, v.Probe.ToJSON(), probe.ToJSON())
	if v.Usage != nil {
		t.Fatal(v.Usage)
	}
}

func TestSignedOutReadsNoUsage(t *testing.T) {
	b, _ := makeBarn(t, "[harness.fake]\nsigned_out = [\"work\"]\n")
	writeUsage(t, b, "work", 81.0, "allowed")
	v := view(t, b, "fake:work", false, true)
	if v.Probe.SignedIn == nil || *v.Probe.SignedIn || v.Usage != nil {
		t.Fatal(v)
	}
}

func TestBadCacheIsReadAgain(t *testing.T) {
	b, _ := makeBarn(t, "")
	path := cacheFile(b, "work")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeUsage(t, b, "work", 81.0, "allowed")
	if view(t, b, "fake:work", false, true).Usage == nil {
		t.Fatal("no usage")
	}
}

// The config refuses [accounts.<h>] for a harness Barn doesn't have, so the account is added in memory.
func TestUnknownHarnessIsAProbeError(t *testing.T) {
	testutil.Isolated(t)
	tmp := t.TempDir()
	path := filepath.Join(tmp, "config.toml")
	if err := os.WriteFile(path, []byte("tasks_dir = \""+filepath.Join(tmp, "Tasks")+"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	b := loadBarn(t, path)
	named := &model.Dict{}
	named.Set("work", model.Account{Harness: "nope", Name: "work", ConfigDir: filepath.Join(tmp, "n")})
	b.Config.Accounts.Set("nope", named)
	v := view(t, b, "nope:work", false, true)
	same(t, v.Probe.ToJSON(), model.Probe{Detail: "no harness named nope"}.ToJSON())
	if v.Usage != nil {
		t.Fatal(v.Usage)
	}
	cached := readJSON(t, filepath.Join(b.Config.CacheDir, "accounts", "nope-work.json"))
	if cached.Get("probe").(*model.Dict).Get("installed") != false {
		t.Fatal(cached)
	}
}

type probeFails struct{ harness.Harness }

func (probeFails) Probe(model.Account) (model.Probe, error) {
	return model.Probe{}, errors.New("no such file")
}

func TestProbeOserror(t *testing.T) {
	b, _ := makeBarn(t, "")
	replaceFake(t, func(h harness.Harness) harness.Harness { return probeFails{h} })
	v := view(t, b, "fake:work", false, true)
	same(t, v.Probe.ToJSON(), model.Probe{Detail: "no such file"}.ToJSON())
	if v.Usage != nil {
		t.Fatal(v.Usage)
	}
}

func TestViewsEveryAccountSorted(t *testing.T) {
	b, _ := makeBarn(t, "")
	writeUsage(t, b, "work", 81.0, "allowed")
	found, err := Views(b, false, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 || found[0].Account.On() != "fake:second" || found[1].Account.On() != "fake:work" {
		t.Fatal(found)
	}
	if found[0].Usage != nil || found[1].Usage == nil {
		t.Fatal(found)
	}
}

func TestToJSON(t *testing.T) {
	b, tmp := makeBarn(t, "")
	usage := writeUsage(t, b, "work", 100.0, "allowed")
	v := view(t, b, "fake:work", false, true)
	same(t, v.ToJSON(), model.NewDict(
		"id", "fake:work",
		"harness", "fake",
		"name", "work",
		"config_dir", filepath.Join(tmp, "fake-work"),
		"installed", true,
		"signed_in", true,
		"version", "fake",
		"detail", "",
		"usage", usage.ToJSON(),
		"at_limit", true,
		"read_at", model.IsoFormat(fixedNow),
	))
}

func TestProbeRoundTrips(t *testing.T) {
	p := model.Probe{
		Installed:    true,
		Version:      "1.2",
		Capabilities: map[string]bool{"stop": true, "usage": true},
		EventKinds:   map[string]bool{"harness.limit": true},
		Detail:       "Org",
	}
	d, err := model.LoadsDict(model.Dumps(p.ToJSON()))
	if err != nil {
		t.Fatal(err)
	}
	back, err := model.ProbeFromJSON(d)
	if err != nil {
		t.Fatal(err)
	}
	same(t, back.ToJSON(), p.ToJSON())
	if back.SignedIn != nil {
		t.Fatal("signed_in should stay unknown")
	}
}

func TestAttemptedEmptyReadIsCached(t *testing.T) {
	b, _ := makeBarn(t, "")
	if view(t, b, "fake:work", false, true).Usage != nil {
		t.Fatal("usage")
	}
	if readJSON(t, cacheFile(b, "work")).Get("usage_read") != true {
		t.Fatal("usage_read")
	}
	writeUsage(t, b, "work", 81.0, "allowed")
	clock.Set(fixedNow.Add(14 * time.Minute))
	v := view(t, b, "fake:work", false, true)
	if v.Usage != nil || !v.ReadAt.Equal(fixedNow) {
		t.Fatal(v)
	}
	if view(t, b, "fake:work", true, true).Usage == nil {
		t.Fatal("no usage on refresh")
	}
}

func TestUnattemptedReadIsNotCachedForUsage(t *testing.T) {
	b, _ := makeBarn(t, "")
	view(t, b, "fake:work", false, false)
	if readJSON(t, cacheFile(b, "work")).Get("usage_read") != false {
		t.Fatal("usage_read")
	}
	writeUsage(t, b, "work", 81.0, "allowed")
	if view(t, b, "fake:work", false, true).Usage == nil {
		t.Fatal("no usage")
	}
}

func TestSignedOutReadIsNotAttempted(t *testing.T) {
	b, _ := makeBarn(t, "[harness.fake]\nsigned_out = [\"work\"]\n")
	view(t, b, "fake:work", false, true)
	if readJSON(t, cacheFile(b, "work")).Get("usage_read") != false {
		t.Fatal("usage_read")
	}
}

func TestAProbeOnlyRefreshKeepsTheCachedUsage(t *testing.T) {
	b, _ := makeBarn(t, "")
	usage := writeUsage(t, b, "work", 81.0, "allowed")
	view(t, b, "fake:work", false, true)
	clock.Set(fixedNow.Add(5 * time.Minute))
	v := view(t, b, "fake:work", true, false)
	sameUsage(t, v.Usage, usage)
	cached := readJSON(t, cacheFile(b, "work"))
	same(t, cached.Get("usage"), usage.CacheJSON())
	if cached.Get("usage_read") != true || cached.Get("read_at") != model.IsoFormat(fixedNow) {
		t.Fatal(cached)
	}
	writeUsage(t, b, "work", 99.0, "allowed")
	sameUsage(t, view(t, b, "fake:work", false, true).Usage, usage)
	clock.Set(fixedNow.Add(15 * time.Minute))
	if pct(t, view(t, b, "fake:work", false, true)) != 99.0 {
		t.Fatal("stale cache used")
	}
}

type usageFails struct{ harness.Harness }

func (usageFails) Usage(model.Account) (*model.Usage, error) {
	return nil, errors.New("bad usage file")
}

func TestAUsageReadThatRaisesIsNoUsage(t *testing.T) {
	b, _ := makeBarn(t, "")
	replaceFake(t, func(h harness.Harness) harness.Harness { return usageFails{h} })
	stderr := captureStderr(t)
	v := view(t, b, "fake:work", false, true)
	if v.Probe.SignedIn == nil || !*v.Probe.SignedIn || v.Usage != nil {
		t.Fatal(v)
	}
	view(t, b, "fake:work", true, true)
	if got := stderr.String(); got != "barn: warning: fake:work: reading usage failed: bad usage file\n" {
		t.Fatalf("%q", got)
	}
}

// With usage_interval = "15m", ten barn runs in 14 minutes make one usage read per account; the 15th
// minute makes the second.
func TestTenRunsIn14MinutesReadUsageOncePerAccount(t *testing.T) {
	_, tmp := makeBarn(t, "[harness.fake]\nusage_interval = \"15m\"\n")
	path := filepath.Join(tmp, "config.toml")
	reads := map[string][]time.Time{}
	readAt := func(b *app.Barn, on string) {
		v := view(t, b, on, false, true)
		if got := reads[on]; len(got) == 0 || !got[len(got)-1].Equal(v.ReadAt) {
			reads[on] = append(got, v.ReadAt)
		}
	}
	for i := range 10 {
		clock.Set(fixedNow.Add(time.Duration(i) * 14 * time.Minute / 10))
		b := loadBarn(t, path)
		for _, name := range []string{"work", "second"} {
			writeUsage(t, b, name, float64(10+i), "allowed")
			readAt(b, "fake:"+name)
		}
	}
	for _, on := range []string{"fake:work", "fake:second"} {
		if len(reads[on]) != 1 || !reads[on][0].Equal(fixedNow) {
			t.Fatalf("%s: reads at %v", on, reads[on])
		}
	}
	clock.Set(fixedNow.Add(15 * time.Minute))
	b := loadBarn(t, path)
	for _, on := range []string{"fake:work", "fake:second"} {
		readAt(b, on)
		if len(reads[on]) != 2 || !reads[on][1].Equal(fixedNow.Add(15*time.Minute)) {
			t.Fatalf("%s: reads at %v", on, reads[on])
		}
	}
}

type probeSays struct {
	harness.Harness
	probe  *model.Probe
	probes *int
}

func (p probeSays) Probe(account model.Account) (model.Probe, error) {
	*p.probes++
	return *p.probe, nil
}

// Signing in or installing shows at once, also for an adapter without usage and a caller that asks for none;
// a signed-in account, or one Barn can't tell about, is probed once per usage_interval.
func TestAnAccountThatCantRunIsProbedAgain(t *testing.T) {
	yes, no := true, false
	for name, c := range map[string]struct {
		first model.Probe
		again bool
	}{
		"not installed": {model.Probe{Detail: "not installed"}, true},
		"not signed in": {model.Probe{Installed: true, SignedIn: &no}, true},
		"signed in":     {model.Probe{Installed: true, SignedIn: &yes}, false},
		"can't tell":    {model.Probe{Installed: true}, false},
	} {
		for _, reads := range []struct{ capable, withUsage bool }{{false, true}, {false, false}, {true, false}} {
			t.Run(fmt.Sprintf("%s, usage %v, asked %v", name, reads.capable, reads.withUsage), func(t *testing.T) {
				b, _ := makeBarn(t, "")
				probe, probes := c.first, 0
				probe.Capabilities = map[string]bool{"usage": reads.capable}
				replaceFake(t, func(h harness.Harness) harness.Harness { return probeSays{h, &probe, &probes} })
				view(t, b, "fake:work", false, reads.withUsage)
				probe.Installed, probe.SignedIn, probe.Version = true, &yes, "new"
				clock.Set(fixedNow.Add(time.Minute))
				v := view(t, b, "fake:work", false, reads.withUsage)
				want := 1
				if c.again {
					want = 2
				}
				if probes != want || (v.Probe.Version == "new") != c.again {
					t.Fatalf("%d probes, %v", probes, v.Probe)
				}
				view(t, b, "fake:work", false, reads.withUsage)
				if probes != want {
					t.Fatalf("the signed-in probe wasn't reused: %d probes", probes)
				}
			})
		}
	}
}

// An allowed account name, however odd, keeps its cache file directly in <cache>/accounts.
func TestTheCacheFileStaysInTheCacheFolder(t *testing.T) {
	names := []string{"Work", "a-b_c.9", "7", ".hidden", "a..b", "...", "-", "team one", "~", "é"}
	extra := ""
	for _, name := range names {
		extra += "\"" + name + "\" = \"~/x\"\n"
	}
	b, _ := makeBarn(t, extra)
	folder := filepath.Join(b.Config.CacheDir, "accounts")
	for _, name := range names {
		a := account(t, b, "fake:"+name)
		if got := cachePath(b, a); filepath.Dir(got) != folder {
			t.Errorf("%q: %s is outside %s", name, got, folder)
		}
		if _, err := View(b, a, true, false); err != nil {
			t.Errorf("%q: %v", name, err)
		}
		if _, err := os.Stat(filepath.Join(folder, "fake-"+name+".json")); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
}
