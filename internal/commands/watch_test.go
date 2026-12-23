package commands_test

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/commands"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/harness/fake"
	"github.com/Aydin-ab/barn/internal/harness/registry"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
	"github.com/Aydin-ab/barn/internal/watch"
)

// watchBarn is test_watch_cmd.py's barn fixture: the account fake:work with one limit event to raise.
func watchBarn(t *testing.T) *app.Barn {
	t.Helper()
	b := overviewBarn(t, func(tmp string) string {
		return "[accounts.fake]\nwork = \"" + filepath.Join(tmp, "w") + "\"\n"
	})
	event := model.Event{
		Kind:    "harness.limit",
		Source:  "fake",
		At:      testutil.FixedNow.Add(-time.Minute),
		Account: "fake:work",
		Data:    model.NewDict("window", "5-hour", "used_pct", 100.0, "resets_at", model.IsoFormat(reset5h), "status", "rejected"),
	}
	write(t, filepath.Join(fakeFolder(t, b), "events-work.jsonl"), model.Dumps(event.ToDict())+"\n")
	return b
}

func TestWatchOnceJSON(t *testing.T) {
	watchBarn(t)
	code, data := runJSON(t, "watch", "--once")
	var got []string
	for _, e := range data.Get("events").([]any) {
		got = append(got, model.PyStr(e.(*model.Dict).Get("kind"))+" "+model.PyStr(e.(*model.Dict).Get("account")))
	}
	if code != 0 || !reflect.DeepEqual(got, []string{"harness.limit fake:work"}) {
		t.Errorf("got %d %s", code, model.Dumps(data))
	}
	if code, data := runJSON(t, "watch", "--once"); code != 0 || model.Dumps(data.Get("events")) != "[]" {
		t.Errorf("again: %d %s", code, model.Dumps(data))
	}
}

func TestWatchOnceText(t *testing.T) {
	watchBarn(t)
	if code, out, _ := barn(t, "watch", "--once"); code != 0 || !strings.Contains(out, "harness.limit fake:work 5-hour 100%, resets") {
		t.Errorf("got %d %q", code, out)
	}
}

func TestWatchEveryMustBeFiniteAndPositive(t *testing.T) {
	for _, every := range []string{"inf", "0", "nan"} {
		t.Run(every, func(t *testing.T) {
			watchBarn(t)
			if code, _, errOut := barn(t, "watch", "--every", every); code != 2 || !strings.Contains(errOut, "not a duration") {
				t.Errorf("got %d %q", code, errOut)
			}
		})
	}
}

func TestWatchBadEveryIsAUsageError(t *testing.T) {
	watchBarn(t)
	if code, out, errOut := barn(t, "watch", "--every", "soon"); code != 2 || out != "" || !strings.Contains(errOut, "soon") {
		t.Errorf("got %d %q %q", code, out, errOut)
	}
}

func TestWatchBadEveryShowsTheUsageLine(t *testing.T) {
	watchBarn(t)
	code, _, errOut := barn(t, "watch", "--every", "0s", "--once")
	lines := strings.Split(strings.TrimSpace(errOut), "\n")
	if code != 2 || len(lines) != 2 || !strings.HasPrefix(lines[0], "usage: barn watch") ||
		!strings.HasPrefix(lines[1], "barn watch: error: argument --every: not a duration") {
		t.Errorf("got %d %q", code, errOut)
	}
}

func TestWatchJSONLinesWithoutOnce(t *testing.T) {
	b := watchBarn(t)
	write(t, filepath.Join(b.Config.TasksDir, "in-progress", "a", "TASK.md"), "# a\n")
	stop := make(chan struct{})
	commands.SetInterrupted(t, stop)
	var sleeps []time.Duration
	saved := watch.Sleep
	watch.Sleep = func(d time.Duration) {
		sleeps = append(sleeps, d)
		close(stop)
		select {}
	}
	t.Cleanup(func() { watch.Sleep = saved })
	code, out, errOut := barn(t, "watch", "--json", "--every", "1h30m5")
	got := lines(out)
	if code != 130 || len(got) != 1 || errOut != "" {
		t.Fatalf("got %d %q %q", code, out, errOut)
	}
	event, err := model.LoadsDict(got[0])
	if err != nil || event.Get("kind") != "harness.limit" {
		t.Errorf("line %q: %v", got[0], err)
	}
	if !reflect.DeepEqual(sleeps, []time.Duration{90*time.Minute + 5*time.Second}) {
		t.Errorf("sleeps %v", sleeps)
	}
}

// countingFake is the fake harness, counting its usage reads.
type countingFake struct {
	*fake.FakeHarness
	reads *int
}

func (c countingFake) Usage(account model.Account) (*model.Usage, error) {
	*c.reads++
	return c.FakeHarness.Usage(account)
}

func TestTheDashboardAccountsAndWatchShareUsageReads(t *testing.T) {
	watchOnce := []string{"watch", "--once"}
	for _, c := range []struct{ first, second []string }{
		{[]string{"status"}, watchOnce},
		{[]string{"accounts"}, watchOnce},
		{watchOnce, []string{"status"}},
		{watchOnce, []string{"accounts"}},
	} {
		t.Run(strings.Join(c.first, " ")+" then "+strings.Join(c.second, " "), func(t *testing.T) {
			reads := 0
			old := registry.Builtins["fake"]
			registry.Builtins["fake"] = func(settings map[string]any, runner run.Runner, cacheDir string) harness.Harness {
				return countingFake{old(settings, runner, cacheDir).(*fake.FakeHarness), &reads}
			}
			t.Cleanup(func() { registry.Builtins["fake"] = old })
			watchBarn(t)
			for _, step := range []struct {
				after time.Duration
				argv  []string
				want  int
			}{
				{0, c.first, 1},
				{14 * time.Minute, c.second, 1},
				{15 * time.Minute, c.second, 2},
				{29 * time.Minute, c.first, 2},
			} {
				clock.Set(testutil.FixedNow.Add(step.after))
				if code, _, errOut := barn(t, step.argv...); code != 0 || errOut != "" {
					t.Fatalf("%v: got %d %q", step.argv, code, errOut)
				}
				if reads != step.want {
					t.Errorf("%v after %s: %d reads, want %d", step.argv, step.after, reads, step.want)
				}
			}
		})
	}
}

func TestWatchStopsWithNoTaskInProgress(t *testing.T) {
	watchBarn(t)
	code, out, errOut := barn(t, "watch")
	if code != 0 || errOut != "" || !strings.HasSuffix(out, "\nNo task in progress, so barn watch stopped.\n") {
		t.Errorf("got %d %q %q", code, out, errOut)
	}
}

// The runner here has no scripted detach, so the watcher can't start.
func TestStartGoesOnWhenTheWatcherCant(t *testing.T) {
	b := overviewBarn(t, func(tmp string) string {
		return "default_account = \"fake:work\"\n[accounts.fake]\nwork = \"" + filepath.Join(tmp, "w") + "\"\n[steps]\non_limit = { shell = \"true\" }\n"
	})
	write(t, filepath.Join(b.Config.TasksDir, "todo", "a", "TASK.md"), "# a\n")
	code, out, errOut := barn(t, "start", "a", "--no-open")
	if code != 0 || !strings.HasPrefix(out, "Started a on fake:work") || !strings.HasPrefix(errOut, "barn: warning: can't start barn watch in the background: no scripted detach") {
		t.Errorf("got %d %q %q", code, out, errOut)
	}
}
