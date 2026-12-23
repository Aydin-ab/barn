package board

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/accounts"
	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/harness/fake"
	"github.com/Aydin-ab/barn/internal/harness/registry"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

var now = testutil.FixedNow

// berlin runs the test in +01:00, so mtimes read as local times have a known offset.
func berlin(t *testing.T) {
	old := time.Local
	time.Local = time.FixedZone("CET", 3600)
	t.Cleanup(func() { time.Local = old })
}

var stubView = accounts.AccountView{Account: model.Account{Harness: "fake", Name: "work"}, ReadAt: testutil.FixedNow}

func stubViews(t *testing.T) *[]bool {
	seen := &[]bool{}
	old := views
	views = func(b *app.Barn, refresh bool) ([]accounts.AccountView, error) {
		*seen = append(*seen, refresh)
		return []accounts.AccountView{stubView}, nil
	}
	t.Cleanup(func() { views = old })
	return seen
}

func makeBarn(t *testing.T, recentDone int) (*app.Barn, string) {
	t.Helper()
	testutil.Isolated(t)
	berlin(t)
	tmp := t.TempDir()
	cfg := &config.Config{
		Path:       filepath.Join(tmp, "config.toml"),
		TasksDir:   filepath.Join(tmp, "Tasks"),
		StateDir:   filepath.Join(tmp, "state"),
		CacheDir:   filepath.Join(tmp, "cache"),
		RecentDone: recentDone,
		Accounts:   model.NewDict(),
		Harness:    model.NewDict(),
		Steps:      model.NewDict(),
		Events:     model.NewDict(),
		WatchEvery: 60,
		Raw:        model.NewDict(),
	}
	return app.FromConfig(cfg, nil), tmp
}

func date(y int, m time.Month, d int) model.Date { return model.Date{Year: y, Month: m, Day: d} }

func make_(t *testing.T, b *app.Barn, name string, status model.Status, meta ...any) *model.Task {
	t.Helper()
	m := model.NewDict("type", "other", "created", date(2026, 12, 1))
	for i := 0; i < len(meta); i += 2 {
		m.Set(meta[i], meta[i+1])
	}
	task, err := b.Store.Create(name, m, "")
	if err != nil {
		t.Fatal(err)
	}
	if status != model.Todo {
		if task, err = b.Store.SetStatus(task, status); err != nil {
			t.Fatal(err)
		}
	}
	return task
}

func started(t *testing.T, b *app.Barn, task *model.Task, at time.Time, folder, session string) {
	t.Helper()
	task.State.On = "fake:work"
	task.State.Folder = folder
	task.State.StartedAt = at
	if session != "" {
		task.State.Sessions = []model.SessionRef{{Harness: "fake", Account: "work", ID: session, Extra: model.NewDict(), StartedAt: at}}
	}
	if err := b.Store.SaveState(task); err != nil {
		t.Fatal(err)
	}
}

func finished(t *testing.T, b *app.Barn, task *model.Task, at time.Time) {
	t.Helper()
	task.State.FinishedAt = at
	if err := b.Store.SaveState(task); err != nil {
		t.Fatal(err)
	}
}

func build(t *testing.T, b *app.Barn, refresh bool) Board {
	t.Helper()
	board, err := BuildBoard(b, refresh)
	if err != nil {
		t.Fatal(err)
	}
	return board
}

func same(t *testing.T, got, want any) {
	t.Helper()
	if g, w := model.Dumps(got), model.Dumps(want); g != w {
		t.Fatalf("got  %s\nwant %s", g, w)
	}
}

func names(rows []*model.Dict) []any {
	out := []any{}
	for _, r := range rows {
		out = append(out, r.Get("name"))
	}
	return out
}

func byName(rows []*model.Dict) map[string]*model.Dict {
	out := map[string]*model.Dict{}
	for _, r := range rows {
		out[r.Get("name").(string)] = r
	}
	return out
}

func sameTime(t *testing.T, got any, want time.Time) {
	t.Helper()
	g, ok := got.(time.Time)
	if !ok || !g.Equal(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestEmptyBoard(t *testing.T) {
	b, _ := makeBarn(t, 5)
	calls := stubViews(t)
	board := build(t, b, false)
	if len(board.InProgress)+len(board.Todo)+len(board.Done) != 0 {
		t.Fatal(board)
	}
	same(t, board.ToJSON().Get("accounts"), []any{stubView.ToJSON()})
	if !board.At.Equal(now) {
		t.Fatal(board.At)
	}
	if len(*calls) != 1 || (*calls)[0] {
		t.Fatal(*calls)
	}
}

func TestRefreshUsageIsPassedOn(t *testing.T) {
	b, _ := makeBarn(t, 5)
	calls := stubViews(t)
	build(t, b, true)
	if len(*calls) != 1 || !(*calls)[0] {
		t.Fatal(*calls)
	}
}

func TestInProgress(t *testing.T) {
	b, tmp := makeBarn(t, 5)
	stubViews(t)
	started(t, b, make_(t, b, "a", model.InProgress), now.Add(-2*time.Hour-5*time.Minute), filepath.Join(tmp, "w"), "s1")
	started(t, b, make_(t, b, "b", model.InProgress), now.Add(-3*time.Minute), "", "")
	make_(t, b, "c", model.InProgress)
	rows := byName(build(t, b, false).InProgress)
	same(t, jsonable(rows["a"]), model.NewDict(
		"name", "a",
		"account", "fake:work",
		"folder", filepath.Join(tmp, "w"),
		"started_at", model.IsoFormat(now.Add(-2*time.Hour-5*time.Minute)),
		"since", 7500,
		"session", "s1",
		"running", nil,
	))
	sameTime(t, rows["a"].Get("started_at"), now.Add(-2*time.Hour-5*time.Minute))
	if rows["b"].Get("folder") != b.Store.PathFor("b") {
		t.Fatal(rows["b"])
	}
	if rows["b"].Get("since") != 180 || rows["b"].Get("session") != nil {
		t.Fatal(rows["b"])
	}
	if rows["c"].Get("since") != nil || rows["c"].Get("started_at") != nil || rows["c"].Get("account") != nil {
		t.Fatal(rows["c"])
	}
}

func TestTodoSortingAndWaitingOn(t *testing.T) {
	b, _ := makeBarn(t, 5)
	stubViews(t)
	make_(t, b, "low", model.Todo, "priority", "low")
	make_(t, b, "mid-nodue", model.Todo)
	make_(t, b, "mid-late", model.Todo, "due", date(2027, 2, 1))
	make_(t, b, "mid-soon", model.Todo, "due", date(2027, 1, 1), "depends_on", []any{"dep-done", "dep-open"})
	make_(t, b, "high-new", model.Todo, "priority", "high", "created", date(2026, 12, 10))
	make_(t, b, "high-old", model.Todo, "priority", "high", "created", date(2026, 11, 1))
	make_(t, b, "dep-done", model.Done)
	make_(t, b, "dep-open", model.InProgress)
	todo := build(t, b, false).Todo
	same(t, names(todo), []any{"high-old", "high-new", "mid-soon", "mid-late", "mid-nodue", "low"})
	same(t, jsonable(todo[2]), model.NewDict(
		"name", "mid-soon",
		"priority", "medium",
		"due", "2027-01-01",
		"created", "2026-12-01",
		"waiting_on", []any{"dep-open"},
		"missing", []any{},
	))
	if todo[2].Get("due") != date(2027, 1, 1) || todo[2].Get("created") != date(2026, 12, 1) {
		t.Fatal(todo[2])
	}
	same(t, todo[0].Get("waiting_on"), []any{})
}

func touch(t *testing.T, path string, at time.Time) {
	t.Helper()
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

func TestDoneNewestFirstWithMtimeFallback(t *testing.T) {
	b, _ := makeBarn(t, 5)
	stubViews(t)
	finished(t, b, make_(t, b, "old", model.Done), now.Add(-72*time.Hour))
	finished(t, b, make_(t, b, "new", model.Done), now.Add(-time.Hour))
	noSidecar := make_(t, b, "by-mtime", model.Done)
	at := now.Add(-24 * time.Hour)
	touch(t, noSidecar.Path, at)
	done := build(t, b, false).Done
	same(t, names(done), []any{"new", "by-mtime", "old"})
	sameTime(t, done[0].Get("finished_at"), now.Add(-time.Hour))
	if done[0].Get("finished_estimate") != nil || done[1].Get("finished_at") != nil {
		t.Fatal(done)
	}
	sameTime(t, done[1].Get("finished_estimate"), at)
}

func TestDoneWithoutFinishedAtIsNullInJSONWithAnEstimate(t *testing.T) {
	b, _ := makeBarn(t, 5)
	stubViews(t)
	task := make_(t, b, "by-mtime", model.Done)
	touch(t, task.Path, now.Add(-24*time.Hour))
	same(t, build(t, b, false).ToJSON().Get("done"), []any{
		model.NewDict("name", "by-mtime", "finished_at", nil, "finished_estimate", "2026-12-17T23:00:00+01:00"),
	})
}

func TestInProgressLongestRunningFirst(t *testing.T) {
	b, _ := makeBarn(t, 5)
	stubViews(t)
	started(t, b, make_(t, b, "a-recent", model.InProgress), now.Add(-5*time.Minute), "", "s1")
	started(t, b, make_(t, b, "b-oldest", model.InProgress), now.Add(-5*time.Hour), "", "s1")
	make_(t, b, "c-unstarted", model.InProgress)
	started(t, b, make_(t, b, "d-middle", model.InProgress), now.Add(-time.Hour), "", "s1")
	same(t, names(build(t, b, false).InProgress), []any{"b-oldest", "d-middle", "a-recent", "c-unstarted"})
}

func TestRecentDoneLimitsTheList(t *testing.T) {
	b, _ := makeBarn(t, 2)
	stubViews(t)
	for i := range 4 {
		finished(t, b, make_(t, b, "t"+string(rune('0'+i)), model.Done), now.Add(-time.Duration(i)*time.Hour))
	}
	same(t, names(build(t, b, false).Done), []any{"t0", "t1"})
	b.Config.RecentDone = 0
	if len(build(t, b, false).Done) != 0 {
		t.Fatal("done rows with recent_done = 0")
	}
}

func TestToJSON(t *testing.T) {
	b, tmp := makeBarn(t, 5)
	stubViews(t)
	started(t, b, make_(t, b, "a", model.InProgress), now.Add(-5*time.Minute), filepath.Join(tmp, "w"), "s1")
	make_(t, b, "b", model.Todo, "due", date(2027, 1, 2))
	finished(t, b, make_(t, b, "c", model.Done), now.Add(-time.Hour))
	data := build(t, b, false).ToJSON()
	same(t, data.Keys(), []any{"at", "in_progress", "todo", "done", "accounts"})
	if data.Get("at") != "2026-12-18T23:00:00+01:00" {
		t.Fatal(data.Get("at"))
	}
	same(t, data.Get("in_progress"), []any{model.NewDict(
		"name", "a",
		"account", "fake:work",
		"folder", filepath.Join(tmp, "w"),
		"started_at", "2026-12-18T22:55:00+01:00",
		"since", 300,
		"session", "s1",
		"running", nil,
	)})
	same(t, data.Get("todo"), []any{
		model.NewDict("name", "b", "priority", "medium", "due", "2027-01-02", "created", "2026-12-01", "waiting_on", []any{}, "missing", []any{}),
	})
	same(t, data.Get("done"), []any{
		model.NewDict("name", "c", "finished_at", "2026-12-18T22:00:00+01:00", "finished_estimate", nil),
	})
	same(t, data.Get("accounts"), []any{stubView.ToJSON()})
}

func TestAccountsThroughTheRealViews(t *testing.T) {
	b, tmp := makeBarn(t, 5)
	b.Config.Accounts = model.NewDict("fake", model.NewDict("work", model.Account{Harness: "fake", Name: "work", ConfigDir: filepath.Join(tmp, "fw")}))
	view := build(t, b, false).Accounts
	if len(view) != 1 || view[0].Account.On() != "fake:work" {
		t.Fatal(view)
	}
	if signedIn := view[0].Probe.SignedIn; signedIn == nil || !*signedIn || view[0].Probe.Version != "fake" {
		t.Fatal(view[0])
	}
}

func TestBoardDefaults(t *testing.T) {
	same(t, Board{At: now}.ToJSON(), model.NewDict(
		"at", model.IsoFormat(now),
		"in_progress", []any{},
		"todo", []any{},
		"done", []any{},
		"accounts", []any{},
	))
}

// countingFake is the fake harness, counting its calls to Running.
type countingFake struct {
	*fake.FakeHarness
	calls *int
}

func (h countingFake) Running(refs ...model.SessionRef) ([]bool, error) {
	*h.calls++
	return h.FakeHarness.Running(refs...)
}

func countRunning(t *testing.T) *int {
	calls := new(int)
	real := registry.Builtins["fake"]
	registry.Builtins["fake"] = func(settings map[string]any, runner run.Runner, cacheDir string) harness.Harness {
		return countingFake{real(settings, runner, cacheDir).(*fake.FakeHarness), calls}
	}
	t.Cleanup(func() { registry.Builtins["fake"] = real })
	return calls
}

// A task in progress says whether its session still runs, when its harness can tell. Each account is asked once,
// and one that can't answer leaves its own tasks unmarked.
func TestInProgressSaysWhetherItsSessionRuns(t *testing.T) {
	b, tmp := makeBarn(t, 5)
	b.Config.Accounts = model.NewDict("fake", model.NewDict(
		"work", model.Account{Harness: "fake", Name: "work", ConfigDir: filepath.Join(tmp, "fw")},
		"second", model.Account{Harness: "fake", Name: "second", ConfigDir: filepath.Join(tmp, "fs")},
	))
	calls := countRunning(t)
	h, err := b.Harness("fake")
	if err != nil {
		t.Fatal(err)
	}
	sessions := filepath.Join(h.(interface{ Folder() string }).Folder(), "sessions")
	if err := os.MkdirAll(sessions, 0o755); err != nil {
		t.Fatal(err)
	}
	for id, text := range map[string]string{"s1": `{"state": "running"}`, "s2": `{"state": "stopped"}`, "s3": "not JSON", "s4": `{"state": "running"}`} {
		if err := os.WriteFile(filepath.Join(sessions, id+".json"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	started(t, b, make_(t, b, "a", model.InProgress), now.Add(-time.Hour), "", "s1")
	started(t, b, make_(t, b, "b", model.InProgress), now.Add(-time.Hour), "", "s2")
	started(t, b, make_(t, b, "c", model.InProgress), now.Add(-time.Hour), "", "")
	for name, session := range map[string]string{"d": "s3", "e": "s4"} {
		task := make_(t, b, name, model.InProgress)
		started(t, b, task, now.Add(-time.Hour), "", session)
		task.State.On, task.State.Sessions[0].Account = "fake:second", "second"
		if err := b.Store.SaveState(task); err != nil {
			t.Fatal(err)
		}
	}
	rows := byName(build(t, b, false).InProgress)
	for name, want := range map[string]any{"a": true, "b": false, "c": nil, "d": nil, "e": nil} {
		if got := rows[name].Get("running"); got != want {
			t.Errorf("%s: running %v, want %v", name, got, want)
		}
	}
	if *calls != 2 {
		t.Errorf("asked %d times, want once per account", *calls)
	}
}
