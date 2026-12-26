package watch

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/accounts"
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

var (
	fixedNow   = testutil.FixedNow
	reset5h    = time.Date(2026, 12, 19, 2, 0, 0, 0, time.FixedZone("", 3600))
	resetLater = time.Date(2026, 12, 19, 7, 0, 0, 0, time.FixedZone("", 3600))
)

func makeBarn(t *testing.T, extra string) *app.Barn {
	t.Helper()
	testutil.Isolated(t)
	tmp := t.TempDir()
	path := filepath.Join(tmp, "config.toml")
	text := fmt.Sprintf("tasks_dir = %q\n[accounts.fake]\nwork = %q\nsecond = %q\n[harness.fake]\nusage_interval = \"15m\"\n%s",
		filepath.Join(tmp, "Tasks"), filepath.Join(tmp, "w"), filepath.Join(tmp, "s"), extra)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadConfig(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	return app.FromConfig(cfg, &run.ScriptedRunner{Script: map[string][]run.Completed{}})
}

func limit(account string, at time.Time, resetsAt time.Time, window string) model.Event {
	return model.Event{
		Kind:    "harness.limit",
		Source:  "fake",
		At:      at,
		Account: "fake:" + account,
		Data: model.NewDict("window", window, "used_percent", 100.0, "resets_at", model.IsoFormat(resetsAt),
			"status", "rejected"),
	}
}

func limit5h(account string, at time.Time) model.Event { return limit(account, at, reset5h, "5-hour") }

func writeEvents(t *testing.T, b *app.Barn, account string, events ...model.Event) {
	t.Helper()
	h, err := b.Harness("fake")
	if err != nil {
		t.Fatal(err)
	}
	folder := h.(interface{ Folder() string }).Folder()
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(folder, "events-"+account+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, e := range events {
		fmt.Fprintln(f, model.Dumps(e.ToDict()))
	}
}

func moveClock(minutes float64) time.Time {
	at := clock.Now().Add(time.Duration(minutes * float64(time.Minute)))
	clock.Set(at)
	return at
}

func inProgress(t *testing.T, b *app.Barn, name, on string) {
	t.Helper()
	task, err := b.Store.Create(name, model.NewDict("type", "other", "created", model.Date{Year: 2026, Month: 12, Day: 18}), "# "+name+"\n")
	if err != nil {
		t.Fatal(err)
	}
	task, err = b.Store.SetStatus(task, model.InProgress)
	if err != nil {
		t.Fatal(err)
	}
	task.State.On = on
	if err := b.Store.SaveState(task); err != nil {
		t.Fatal(err)
	}
}

type switchCall struct {
	name, to string
	open     bool
}

func fakeSwitches(t *testing.T) *[]switchCall {
	calls := &[]switchCall{}
	saved := switchTask
	switchTask = func(b *app.Barn, name, to string, open bool, args []string) (*model.Task, error) {
		*calls = append(*calls, switchCall{name, to, open})
		if strings.HasPrefix(name, "broken") {
			return nil, errs.New("E014", to, "no luck")
		}
		return nil, nil
	}
	t.Cleanup(func() { switchTask = saved })
	return calls
}

func captureStderr(t *testing.T) *bytes.Buffer {
	var buf bytes.Buffer
	saved := errs.Stderr
	errs.Stderr = &buf
	t.Cleanup(func() { errs.Stderr = saved })
	return &buf
}

func logged(t *testing.T, b *app.Barn, kind string) []model.Event {
	t.Helper()
	events, err := b.Log.Read(nil, kind, "")
	if err != nil {
		t.Fatal(err)
	}
	return events
}

func kinds(t *testing.T, b *app.Barn) []string {
	var out []string
	for _, e := range logged(t, b, "") {
		out = append(out, e.Kind)
	}
	return out
}

func poll(t *testing.T, b *app.Barn) []model.Event {
	t.Helper()
	found, err := Poll(b)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func readWatchState(t *testing.T, b *app.Barn) *model.Dict {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(b.Config.StateDir, "watch.json"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := model.LoadsDict(string(text))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func runnerOf(b *app.Barn) *run.ScriptedRunner { return b.Runner.(*run.ScriptedRunner) }

func handlerCalls(b *app.Barn, command string) []run.Call {
	var out []run.Call
	for _, c := range runnerOf(b).Calls {
		if slices.Equal(c.Argv, []string{"sh", "-c", command}) {
			out = append(out, c)
		}
	}
	return out
}

func TestNewEventsAreLoggedAndReturned(t *testing.T) {
	b := makeBarn(t, "")
	writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
	found := poll(t, b)
	if len(found) != 1 || found[0].Kind != "harness.limit" || found[0].Account != "fake:work" {
		t.Fatalf("found %v", found)
	}
	if got := kinds(t, b); !slices.Equal(got, []string{"harness.limit"}) {
		t.Fatalf("kinds %v", got)
	}
	last := readWatchState(t, b).Get("last").(*model.Dict)
	var keys []string
	for _, k := range last.Keys() {
		keys = append(keys, k.(string))
	}
	slices.Sort(keys)
	if !slices.Equal(keys, []string{"fake:second", "fake:work"}) {
		t.Fatalf("last %v", keys)
	}
}

func TestUsageIntervalPacesTheCalls(t *testing.T) {
	b := makeBarn(t, "")
	poll(t, b)
	moveClock(5)
	writeEvents(t, b, "work", limit5h("work", clock.Now().Add(-10*time.Second)))
	if found := poll(t, b); len(found) != 0 {
		t.Fatalf("found %v", found)
	}
	moveClock(11)
	found := poll(t, b)
	if len(found) != 1 || found[0].Account != "fake:work" {
		t.Fatalf("found %v", found)
	}
}

func TestFirstCallLooksBackUsageInterval(t *testing.T) {
	b := makeBarn(t, "")
	writeEvents(t, b, "work",
		limit("work", fixedNow.Add(-20*time.Minute), resetLater, "weekly"),
		limit5h("work", fixedNow.Add(-10*time.Minute)),
	)
	found := poll(t, b)
	if len(found) != 1 || found[0].Data.Get("window") != "5-hour" {
		t.Fatalf("found %v", found)
	}
}

func TestRepeatsDroppedThenANewResetRaisesAgain(t *testing.T) {
	b := makeBarn(t, "")
	writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
	if n := len(poll(t, b)); n != 1 {
		t.Fatalf("found %d", n)
	}
	moveClock(16)
	writeEvents(t, b, "work", limit5h("work", clock.Now().Add(-time.Minute)))
	if n := len(poll(t, b)); n != 0 {
		t.Fatalf("found %d", n)
	}
	moveClock(16)
	writeEvents(t, b, "work", limit("work", clock.Now().Add(-time.Minute), resetLater, "5-hour"))
	found := poll(t, b)
	if len(found) != 1 || found[0].Data.Get("resets_at") != model.IsoFormat(resetLater) {
		t.Fatalf("found %v", found)
	}
	if got := kinds(t, b); !slices.Equal(got, []string{"harness.limit", "harness.limit"}) {
		t.Fatalf("kinds %v", got)
	}
}

func TestOtherKindsCompareKindAndAt(t *testing.T) {
	b := makeBarn(t, "")
	other := model.Event{Kind: "harness.note", Source: "fake", At: fixedNow.Add(-time.Minute), Account: "fake:work",
		Data: model.NewDict("x", 1)}
	writeEvents(t, b, "work", other, other)
	if n := len(poll(t, b)); n != 1 {
		t.Fatalf("found %d", n)
	}
}

func TestPassedResetsAreDropped(t *testing.T) {
	b := makeBarn(t, "")
	writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
	poll(t, b)
	clock.Set(reset5h.Add(time.Minute))
	poll(t, b)
	if raised := readWatchState(t, b).Get("raised").([]any); len(raised) != 0 {
		t.Fatalf("raised %v", raised)
	}
}

func TestSwitchToSwitchesOnlyThatAccountsTasks(t *testing.T) {
	b := makeBarn(t, "[steps]\non_limit = { switch_to = \"fake:second\" }\n")
	switches := fakeSwitches(t)
	inProgress(t, b, "a", "fake:work")
	inProgress(t, b, "b", "fake:second")
	inProgress(t, b, "c", "fake:work")
	if _, err := b.Store.Create("d", model.NewDict("type", "other", "created", model.Date{Year: 2026, Month: 12, Day: 18}), "# d\n"); err != nil {
		t.Fatal(err)
	}
	writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
	poll(t, b)
	want := []switchCall{{"a", "fake:second", false}, {"c", "fake:second", false}}
	if !slices.Equal(*switches, want) {
		t.Fatalf("switches %v", *switches)
	}
}

func TestSwitchToTheSameAccountIsSkipped(t *testing.T) {
	b := makeBarn(t, "[steps]\non_limit = { switch_to = \"fake:work\" }\n")
	switches := fakeSwitches(t)
	inProgress(t, b, "a", "fake:work")
	writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
	poll(t, b)
	if len(*switches) != 0 {
		t.Fatalf("switches %v", *switches)
	}
}

func TestSwitchFailureWarnsAndGoesOn(t *testing.T) {
	b := makeBarn(t, "[steps]\non_limit = { switch_to = \"fake:second\" }\n")
	switches := fakeSwitches(t)
	errOut := captureStderr(t)
	inProgress(t, b, "a", "fake:work")
	inProgress(t, b, "broken", "fake:work")
	writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
	if n := len(poll(t, b)); n != 1 {
		t.Fatalf("found %d", n)
	}
	var names []string
	for _, c := range *switches {
		names = append(names, c.name)
	}
	if !slices.Equal(names, []string{"a", "broken"}) {
		t.Fatalf("switches %v", names)
	}
	want := "barn: warning: on_limit: switching broken to fake:second failed: E014 launch on fake:second failed: no luck\n"
	if errOut.String() != want {
		t.Fatalf("stderr %q", errOut.String())
	}
	failed := logged(t, b, "barn.handler_failed")
	if len(failed) != 1 || failed[0].Task != "broken" {
		t.Fatalf("failed %v", failed)
	}
	data := failed[0].Data
	if data.Get("step") != "on_limit" || data.Get("handler") != "steps.on_limit (switch_to)" || data.Get("exit") != nil {
		t.Fatalf("data %s", model.Dumps(data))
	}
}

func TestHandlerOnLimit(t *testing.T) {
	b := makeBarn(t, "[steps]\non_limit = { shell = \"notify-limit\" }\n")
	switches := fakeSwitches(t)
	runnerOf(b).Script["sh -c notify-limit"] = []run.Completed{{Returncode: 0, Stdout: "ok\n"}}
	inProgress(t, b, "a", "fake:work")
	writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
	poll(t, b)
	calls := handlerCalls(b, "notify-limit")
	if len(calls) != 1 {
		t.Fatalf("calls %v", runnerOf(b).Calls)
	}
	seen, err := model.LoadsDict(*calls[0].Stdin)
	if err != nil {
		t.Fatal(err)
	}
	if seen.Get("kind") != "step.on_limit" || seen.Get("account") != "fake:work" {
		t.Fatalf("stdin %s", *calls[0].Stdin)
	}
	if len(*switches) != 0 {
		t.Fatalf("switches %v", *switches)
	}
}

func TestHandlerOnLimitFailureIsLogged(t *testing.T) {
	b := makeBarn(t, "[steps]\non_limit = { shell = \"bad-limit\" }\n")
	errOut := captureStderr(t)
	runnerOf(b).Script["sh -c bad-limit"] = []run.Completed{{Returncode: 1, Stderr: "nope\n"}}
	inProgress(t, b, "a", "fake:work")
	writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
	if n := len(poll(t, b)); n != 1 {
		t.Fatalf("found %d", n)
	}
	if got := kinds(t, b); !slices.Equal(got, []string{"harness.limit", "barn.handler_failed"}) {
		t.Fatalf("kinds %v", got)
	}
	want := "barn: warning: steps.on_limit (shell) failed: nope\n"
	if errOut.String() != want {
		t.Fatalf("stderr %q", errOut.String())
	}
	failed := logged(t, b, "barn.handler_failed")
	if exit := failed[0].Data.Get("exit"); exit != 1 || failed[0].Task != "a" {
		t.Fatalf("exit %v, task %q", exit, failed[0].Task)
	}
}

// Neither the handler's text nor its stderr reaches the log; the warning keeps the stderr line.
func TestOnLimitFailureLogsNoHandlerTextOrStderr(t *testing.T) {
	handler := "notify --header 'Authorization: Bearer SECRET'"
	b := makeBarn(t, "[steps]\non_limit = { shell = \""+handler+"\" }\n")
	errOut := captureStderr(t)
	runnerOf(b).Script["sh -c"] = []run.Completed{{Returncode: 2, Stderr: "api_key=SECRET\n"}}
	inProgress(t, b, "a", "fake:work")
	writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
	poll(t, b)
	failed := logged(t, b, "barn.handler_failed")
	if len(failed) != 1 {
		t.Fatalf("failed %v", failed)
	}
	want := model.NewDict("handler", "steps.on_limit (shell)", "step", "on_limit", "exit", 2)
	if !model.Equal(failed[0].Data, want) {
		t.Fatalf("data %s", model.Dumps(failed[0].Data))
	}
	if errOut.String() != "barn: warning: steps.on_limit (shell) failed: api_key=SECRET\n" {
		t.Fatalf("stderr %q", errOut.String())
	}
	err := filepath.WalkDir(b.Config.StateDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(data), "SECRET") {
			t.Errorf("%s holds the secret: %s", path, data)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestNoOnLimitDoesNothing(t *testing.T) {
	b := makeBarn(t, "")
	switches := fakeSwitches(t)
	inProgress(t, b, "a", "fake:work")
	writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
	poll(t, b)
	if len(*switches) != 0 {
		t.Fatalf("switches %v", *switches)
	}
	if got := kinds(t, b); !slices.Equal(got, []string{"harness.limit"}) {
		t.Fatalf("kinds %v", got)
	}
}

func TestEventsHandlersRun(t *testing.T) {
	b := makeBarn(t, "[events]\n\"harness.limit\" = [{ shell = \"on-event\" }]\n")
	runnerOf(b).Script["sh -c on-event"] = []run.Completed{{Returncode: 0}}
	writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
	poll(t, b)
	calls := handlerCalls(b, "on-event")
	if len(calls) != 1 || calls[0].Env["BARN_EVENT"] == nil || *calls[0].Env["BARN_EVENT"] != "harness.limit" {
		t.Fatalf("calls %v", runnerOf(b).Calls)
	}
}

func TestAccountsWithoutEventsAreSkipped(t *testing.T) {
	b := makeBarn(t, "installed = false\n")
	writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
	if found := poll(t, b); len(found) != 0 {
		t.Fatalf("found %v", found)
	}
	if _, err := os.Stat(filepath.Join(b.Config.StateDir, "watch.json")); err == nil {
		if last := readWatchState(t, b).Get("last").(*model.Dict); last.Len() != 0 {
			t.Fatalf("last %s", model.Dumps(last))
		}
	}
}

func TestWatchOncePrintsLines(t *testing.T) {
	b := makeBarn(t, "")
	at := fixedNow.Add(-time.Minute)
	note := model.Event{Kind: "harness.note", Source: "fake", At: at, Account: "fake:work", Data: model.NewDict("x", 1)}
	writeEvents(t, b, "work", limit5h("work", at), note)
	var out bytes.Buffer
	if err := Watch(b, true, 0, &out); err != nil {
		t.Fatal(err)
	}
	hm := at.Local().Format("15:04")
	want := fmt.Sprintf("%s harness.limit fake:work 5-hour 100%%, resets %s\n%s harness.note fake:work x=1\n",
		hm, reset5h.Local().Format("Mon 15:04"), hm)
	if out.String() != want {
		t.Fatalf("out %q, want %q", out.String(), want)
	}
}

type stop struct{}

func TestWatchLoopsAndSleeps(t *testing.T) {
	b := makeBarn(t, "")
	var sleeps []time.Duration
	saved := Sleep
	Sleep = func(d time.Duration) {
		sleeps = append(sleeps, d)
		if len(sleeps) == 2 {
			panic(stop{})
		}
	}
	t.Cleanup(func() { Sleep = saved })
	watchUntilStopped := func(every float64) {
		defer func() {
			if r := recover(); r != (stop{}) {
				t.Fatalf("recovered %v", r)
			}
		}()
		_ = Watch(b, false, every, &bytes.Buffer{})
	}
	watchUntilStopped(5)
	if !slices.Equal(sleeps, []time.Duration{5 * time.Second, 5 * time.Second}) {
		t.Fatalf("sleeps %v", sleeps)
	}
	sleeps = nil
	watchUntilStopped(0)
	if !slices.Equal(sleeps, []time.Duration{time.Minute, time.Minute}) {
		t.Fatalf("sleeps %v", sleeps)
	}
}

func TestAFailedSwitchIsRaisedAgain(t *testing.T) {
	b := makeBarn(t, "[steps]\non_limit = { switch_to = \"fake:second\" }\n")
	switches := fakeSwitches(t)
	captureStderr(t)
	inProgress(t, b, "broken", "fake:work")
	writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
	if n := len(poll(t, b)); n != 1 {
		t.Fatalf("found %d", n)
	}
	if raised := readWatchState(t, b).Get("raised").([]any); len(raised) != 0 {
		t.Fatalf("raised %v", raised)
	}
	moveClock(16)
	writeEvents(t, b, "work", limit5h("work", clock.Now().Add(-time.Minute)))
	if n := len(poll(t, b)); n != 1 {
		t.Fatalf("found %d", n)
	}
	if len(*switches) != 2 || (*switches)[0].name != "broken" || (*switches)[1].name != "broken" {
		t.Fatalf("switches %v", *switches)
	}
}

func TestASuccessfulSwitchStaysRaised(t *testing.T) {
	b := makeBarn(t, "[steps]\non_limit = { switch_to = \"fake:second\" }\n")
	fakeSwitches(t)
	inProgress(t, b, "a", "fake:work")
	writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
	poll(t, b)
	if raised := readWatchState(t, b).Get("raised").([]any); len(raised) != 1 {
		t.Fatalf("raised %v", raised)
	}
	moveClock(16)
	writeEvents(t, b, "work", limit5h("work", clock.Now().Add(-time.Minute)))
	if found := poll(t, b); len(found) != 0 {
		t.Fatalf("found %v", found)
	}
}

func TestAFailedHandlerIsRaisedAgain(t *testing.T) {
	b := makeBarn(t, "[steps]\non_limit = { shell = \"flaky\" }\n")
	captureStderr(t)
	runnerOf(b).Script["sh -c flaky"] = []run.Completed{{Returncode: 1, Stderr: "x\n"}}
	inProgress(t, b, "a", "fake:work")
	writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
	poll(t, b)
	moveClock(16)
	writeEvents(t, b, "work", limit5h("work", clock.Now().Add(-time.Minute)))
	if n := len(poll(t, b)); n != 1 {
		t.Fatalf("found %d", n)
	}
	if n := len(handlerCalls(b, "flaky")); n != 2 {
		t.Fatalf("calls %d", n)
	}
}

func TestPollingKeepsTheCachedUsage(t *testing.T) {
	b := makeBarn(t, "")
	h, err := b.Harness("fake")
	if err != nil {
		t.Fatal(err)
	}
	folder := h.(*fake.FakeHarness).Folder()
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	usage := model.Usage{Windows: []model.UsageWindow{{Name: "5-hour", UsedPct: 81.0, ResetsAt: reset5h, Status: "allowed"}},
		ReadAt: fixedNow}
	if err := os.WriteFile(filepath.Join(folder, "usage-work.json"), []byte(model.Dumps(usage.CacheJSON())), 0o644); err != nil {
		t.Fatal(err)
	}
	account, err := b.Account("fake:work")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.View(b, account, false, true); err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(b.Config.CacheDir, "accounts", "fake-work.json")
	before, err := os.ReadFile(cache)
	if err != nil {
		t.Fatal(err)
	}
	poll(t, b)
	moveClock(10)
	poll(t, b)
	after, err := os.ReadFile(cache)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("cache %s, was %s", after, before)
	}
	cached, err := model.LoadsDict(string(after))
	if err != nil {
		t.Fatal(err)
	}
	if cached.Get("usage") == nil || cached.Get("usage_read") != true {
		t.Fatalf("cache %s", after)
	}
}

func limitNoReset(account string, at time.Time) model.Event {
	e := limit5h(account, at)
	e.Data.Set("resets_at", nil)
	return e
}

func TestALimitWithNoResetExpiresAfterADay(t *testing.T) {
	b := makeBarn(t, "")
	writeEvents(t, b, "work", limitNoReset("work", fixedNow.Add(-time.Minute)))
	if n := len(poll(t, b)); n != 1 {
		t.Fatalf("found %d", n)
	}
	moveClock(23 * 60)
	writeEvents(t, b, "work", limitNoReset("work", clock.Now().Add(-time.Minute)))
	if n := len(poll(t, b)); n != 0 {
		t.Fatalf("raised again within the day: %d", n)
	}
	moveClock(61)
	writeEvents(t, b, "work", limitNoReset("work", clock.Now().Add(-time.Minute)))
	if n := len(poll(t, b)); n != 1 {
		t.Fatalf("not raised again after a day: %d", n)
	}
	moveClock(24*60 + 1)
	poll(t, b)
	if raised := readWatchState(t, b).Get("raised").([]any); len(raised) != 0 {
		t.Fatalf("raised %v", raised)
	}
}

func TestAnOldNoResetKeyExpiresADayAfterItIsRead(t *testing.T) {
	b := makeBarn(t, "")
	old := `{"last": {}, "raised": [{"account": "fake:work", "window": "5-hour", "resets_at": null}]}`
	if err := os.MkdirAll(b.Config.StateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(b.Config.StateDir, "watch.json"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	poll(t, b)
	if raised := readWatchState(t, b).Get("raised").([]any); len(raised) != 1 {
		t.Fatalf("raised %v", raised)
	}
	moveClock(24*60 + 1)
	poll(t, b)
	if raised := readWatchState(t, b).Get("raised").([]any); len(raised) != 0 {
		t.Fatalf("raised %v", raised)
	}
}

func TestAnInterruptedOnLimitRaisesAgainOnTheNextPoll(t *testing.T) {
	b := makeBarn(t, "[steps]\non_limit = { switch_to = \"fake:second\" }\n")
	inProgress(t, b, "a", "fake:work")
	writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
	switches := fakeSwitches(t)
	recording := switchTask
	switchTask = func(*app.Barn, string, string, bool, []string) (*model.Task, error) { panic("interrupted") }
	func() {
		defer func() { recover() }()
		Poll(b)
	}()
	switchTask = recording
	found := poll(t, b)
	if len(found) != 1 || len(*switches) != 1 || (*switches)[0].name != "a" {
		t.Fatalf("found %v, switches %v", found, *switches)
	}
	if n := len(poll(t, b)); n != 0 {
		t.Fatalf("raised a third time: %d", n)
	}
}

func TestLineRoundsUsageDown(t *testing.T) {
	for used, want := range map[float64]string{99.6: "99%", 100: "100%"} {
		e := model.Event{Kind: Limit, Source: "fake", At: fixedNow, Account: "fake:work",
			Data: model.NewDict("window", "5-hour", "used_percent", used, "resets_at", model.IsoFormat(reset5h))}
		if line := Line(e); !strings.Contains(line, " 5-hour "+want+", resets ") {
			t.Errorf("%v: %q", used, line)
		}
	}
}

// countingFake is the fake harness, counting the usage reads of each account.
type countingFake struct {
	*fake.FakeHarness
	reads map[string]int
}

func (c countingFake) Usage(account model.Account) (*model.Usage, error) {
	c.reads[account.Name]++
	return c.FakeHarness.Usage(account)
}

func countReads(t *testing.T) map[string]int {
	reads := map[string]int{}
	old := registry.Builtins["fake"]
	registry.Builtins["fake"] = func(settings map[string]any, runner run.Runner, cacheDir string) harness.Harness {
		return countingFake{old(settings, runner, cacheDir).(*fake.FakeHarness), reads}
	}
	t.Cleanup(func() { registry.Builtins["fake"] = old })
	return reads
}

func writeUsage(t *testing.T, b *app.Barn, account string, windows ...model.UsageWindow) {
	t.Helper()
	h, err := b.Harness("fake")
	if err != nil {
		t.Fatal(err)
	}
	folder := h.(interface{ Folder() string }).Folder()
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	usage := model.Usage{Windows: windows, ReadAt: clock.Now()}
	if err := os.WriteFile(filepath.Join(folder, "usage-"+account+".json"), []byte(model.Dumps(usage.CacheJSON())), 0o644); err != nil {
		t.Fatal(err)
	}
}

func dashboard(t *testing.T, b *app.Barn, refresh bool) {
	t.Helper()
	if _, err := accounts.Views(b, refresh, true); err != nil {
		t.Fatal(err)
	}
}

var full5h = model.UsageWindow{Name: "5-hour", UsedPct: 100, ResetsAt: reset5h, Status: "rejected"}

func TestLimitsComeFromEachWindowAtItsLimit(t *testing.T) {
	b := makeBarn(t, "")
	writeUsage(t, b, "work", full5h,
		model.UsageWindow{Name: "weekly", UsedPct: 40, ResetsAt: resetLater, Status: "allowed"},
		model.UsageWindow{Name: "spend limit", UsedPct: 80, Status: "rejected"})
	want := []*model.Dict{
		model.NewDict("window", "5-hour", "used_percent", 100.0, "resets_at", model.IsoFormat(reset5h), "status", "rejected"),
		model.NewDict("window", "spend limit", "used_percent", 80.0, "resets_at", nil, "status", "rejected"),
	}
	found := poll(t, b)
	if len(found) != len(want) {
		t.Fatalf("found %v", found)
	}
	for i, e := range found {
		w := model.Event{Kind: Limit, Source: "fake", At: fixedNow, Account: "fake:work", Data: want[i]}
		if got := model.Dumps(e.ToDict()); got != model.Dumps(w.ToDict()) {
			t.Errorf("got  %s\nwant %s", got, model.Dumps(w.ToDict()))
		}
	}
}

func TestFileEventsAndUsageLimitsAreRaisedTogether(t *testing.T) {
	b := makeBarn(t, "")
	note := model.Event{Kind: "harness.note", Source: "fake", At: fixedNow.Add(-time.Minute), Account: "fake:work", Data: model.NewDict()}
	writeEvents(t, b, "work", note, limit5h("work", fixedNow.Add(-time.Minute)))
	writeUsage(t, b, "work", full5h)
	poll(t, b)
	if got := kinds(t, b); !slices.Equal(got, []string{"harness.note", Limit}) {
		t.Fatalf("kinds %v", got)
	}
}

func TestALimitInACachedReadIsRaisedOnce(t *testing.T) {
	reads := countReads(t)
	b := makeBarn(t, "")
	writeUsage(t, b, "work", full5h)
	dashboard(t, b, false)
	moveClock(5)
	if n := len(poll(t, b)); n != 1 {
		t.Fatalf("found %d", n)
	}
	for range 4 {
		moveClock(5)
		if found := poll(t, b); len(found) != 0 {
			t.Fatalf("raised again: %v", found)
		}
	}
	if reads["work"] != 2 {
		t.Fatalf("reads %v", reads)
	}
}

// A poll that reused a read made just before doesn't wait another usage_interval for the next one.
func TestALimitIsSeenWithinUsageIntervalOfTheLastRead(t *testing.T) {
	b := makeBarn(t, "")
	dashboard(t, b, false)
	moveClock(14)
	poll(t, b)
	writeUsage(t, b, "work", full5h)
	moveClock(1)
	if n := len(poll(t, b)); n != 1 {
		t.Fatalf("found %d", n)
	}
}

func TestALimitTheDashboardReadIsRaisedOnTheNextPass(t *testing.T) {
	reads := countReads(t)
	b := makeBarn(t, "")
	poll(t, b)
	writeUsage(t, b, "work", full5h)
	moveClock(2)
	dashboard(t, b, true)
	moveClock(1)
	if n := len(poll(t, b)); n != 1 {
		t.Fatalf("found %d", n)
	}
	if reads["work"] != 2 {
		t.Fatalf("reads %v", reads)
	}
}

func TestACachedLimitWhoseResetPassedIsNotRaised(t *testing.T) {
	b := makeBarn(t, "")
	soon := full5h
	soon.ResetsAt = fixedNow.Add(5 * time.Minute)
	writeUsage(t, b, "work", soon)
	dashboard(t, b, false)
	moveClock(5)
	if found := poll(t, b); len(found) != 0 {
		t.Fatalf("found %v", found)
	}
}

func TestUsageOffRaisesNoLimitFromTheCache(t *testing.T) {
	b := makeBarn(t, "")
	writeUsage(t, b, "work", full5h)
	dashboard(t, b, false)
	b.Config.Harness.Get("fake").(*model.Dict).Set("usage", "off")
	if found := poll(t, b); len(found) != 0 {
		t.Fatalf("found %v", found)
	}
}

// The dashboard and barn watch --once read again 2 minutes after a read near a limit, and 15 after any other.
func TestTheDashboardAndWatchReadMoreOftenNearALimit(t *testing.T) {
	near := model.UsageWindow{Name: "5-hour", UsedPct: 95, ResetsAt: fixedNow.Add(time.Hour), Status: "allowed", Minutes: 300}
	calm := near
	calm.UsedPct = 40
	readers := map[string]func(*testing.T, *app.Barn) []model.Event{
		"dashboard": func(t *testing.T, b *app.Barn) []model.Event { dashboard(t, b, false); return nil },
		"watch": func(t *testing.T, b *app.Barn) []model.Event {
			var found []model.Event
			if err := Loop(b, true, 0, func(e model.Event) { found = append(found, e) }, nil); err != nil {
				t.Fatal(err)
			}
			return found
		},
	}
	for name, read := range readers {
		for _, c := range []struct {
			window model.UsageWindow
			after  float64
		}{{near, 2}, {calm, 15}} {
			t.Run(fmt.Sprintf("%s at %v%%", name, c.window.UsedPct), func(t *testing.T) {
				reads := countReads(t)
				b := makeBarn(t, "")
				writeUsage(t, b, "work", c.window)
				read(t, b)
				full := c.window
				full.UsedPct = 100
				writeUsage(t, b, "work", full)
				moveClock(c.after - 0.5)
				if read(t, b); reads["work"] != 1 {
					t.Fatalf("read again early: %v", reads)
				}
				moveClock(0.5)
				found := read(t, b)
				if reads["work"] != 2 {
					t.Fatalf("not read again: %v", reads)
				}
				if name == "watch" && (len(found) != 1 || found[0].Kind != Limit) {
					t.Fatalf("found %v", found)
				}
			})
		}
	}
}
