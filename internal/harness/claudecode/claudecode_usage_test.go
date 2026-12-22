package claudecode

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

var (
	fiveHourReset = time.Unix(1797648600, 0).Local()
	weeklyReset   = time.Unix(1797674400, 0).Local()
)

func usageAccount(t *testing.T) (model.Account, string) {
	home := testutil.Isolated(t)
	return model.Account{Harness: "claude-code", Name: "second", ConfigDir: filepath.Join(home, ".config", "claude-second")}, t.TempDir()
}

func stream(objects ...any) string {
	var b strings.Builder
	for _, o := range objects {
		if s, ok := o.(string); ok {
			b.WriteString(s)
		} else {
			b.WriteString(model.Dumps(o))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func initLine() *model.Dict {
	return model.NewDict("type", "system", "subtype", "init", "session_id", "x", "model", "haiku")
}

func resultLine() *model.Dict {
	return model.NewDict("type", "result", "subtype", "success", "result", "ok", "is_error", false)
}

func rateLimitEvent(t *testing.T) *model.Dict {
	return fixtures(t).Get("rate_limit_event").(*model.Dict)
}

func unifiedWindows(event *model.Dict) *model.Dict {
	return event.Get("rate_limit_info").(*model.Dict).Get("unifiedWindows").(*model.Dict)
}

func usageAdapter(stdout, tmp string, code int, settings map[string]any) (*ClaudeCode, *run.ScriptedRunner) {
	stderr := ""
	if code != 0 {
		stderr = "boom"
	}
	runner := &run.ScriptedRunner{Script: map[string][]run.Completed{"claude -p": {{Returncode: code, Stdout: stdout, Stderr: stderr}}}}
	if settings == nil {
		settings = map[string]any{}
	}
	return New(settings, runner, filepath.Join(tmp, "state")), runner
}

func sameWindow(a, b model.UsageWindow) bool {
	return a.Name == b.Name && a.UsedPct == b.UsedPct && a.ResetsAt.Equal(b.ResetsAt) && a.Status == b.Status && a.Minutes == b.Minutes
}

func TestUsageReadsRateLimitEvent(t *testing.T) {
	account, tmp := usageAccount(t)
	out := stream(initLine(), "not json", rateLimitEvent(t), resultLine())
	cc, runner := usageAdapter(out, tmp, 0, nil)
	usage, err := cc.Usage(account)
	if err != nil || usage == nil {
		t.Fatalf("usage %v err %v", usage, err)
	}
	want := []model.UsageWindow{
		{Name: "5-hour", UsedPct: 2.0, ResetsAt: fiveHourReset, Status: "allowed", Minutes: 300},
		{Name: "weekly", UsedPct: 81.0, ResetsAt: weeklyReset, Status: "allowed_warning", Minutes: 10080},
	}
	if !slices.EqualFunc(usage.Windows, want, sameWindow) || !usage.ReadAt.Equal(clock.Now()) {
		t.Errorf("got %s", model.Dumps(usage.ToJSON()))
	}
	if usage.AtLimit() {
		t.Error("at limit")
	}
	if len(runner.Calls) != 1 {
		t.Fatalf("calls: %d", len(runner.Calls))
	}
	c := runner.Calls[0]
	if !slices.Equal(c.Argv, UsageArgv) {
		t.Errorf("argv %q", c.Argv)
	}
	if got, want := envStr(c.Env), envStr(dirEnv(account.ConfigDir)); got != want {
		t.Errorf("env %s, want %s", got, want)
	}
	if c.Cwd == "" {
		t.Error("no cwd")
	} else if _, err := os.Stat(c.Cwd); !os.IsNotExist(err) {
		t.Errorf("cwd %s still there", c.Cwd)
	}
}

type recorder struct {
	*run.ScriptedRunner
	timeout time.Duration
	empty   bool
}

func (r *recorder) Run(argv []string, opts run.Options) run.Completed {
	r.timeout = opts.Timeout
	if opts.Cwd != "" {
		entries, err := os.ReadDir(opts.Cwd)
		r.empty = err == nil && len(entries) == 0
	}
	return r.ScriptedRunner.Run(argv, opts)
}

func TestUsageRunsWithTimeout(t *testing.T) {
	account, tmp := usageAccount(t)
	runner := &recorder{ScriptedRunner: &run.ScriptedRunner{Script: map[string][]run.Completed{
		"claude -p": {{Stdout: stream(rateLimitEvent(t))}},
	}}}
	if _, err := New(map[string]any{}, runner, tmp).Usage(account); err != nil {
		t.Fatal(err)
	}
	if runner.timeout != 90*time.Second || !runner.empty {
		t.Errorf("timeout %v empty %v", runner.timeout, runner.empty)
	}
}

func TestUsageMissingStatusIsUnknown(t *testing.T) {
	account, tmp := usageAccount(t)
	event := rateLimitEvent(t)
	unifiedWindows(event).Get("five_hour").(*model.Dict).Delete("status")
	cc, _ := usageAdapter(stream(event), tmp, 0, nil)
	usage, _ := cc.Usage(account)
	if usage.Windows[0].Status != "unknown" {
		t.Errorf("status %q", usage.Windows[0].Status)
	}
}

func TestUsageOff(t *testing.T) {
	account, tmp := usageAccount(t)
	cc, runner := usageAdapter(stream(rateLimitEvent(t)), tmp, 0, map[string]any{"usage": "off"})
	if usage, _ := cc.Usage(account); usage != nil {
		t.Errorf("got %s", model.Dumps(usage.ToJSON()))
	}
	if len(runner.Calls) != 0 {
		t.Errorf("calls: %d", len(runner.Calls))
	}
}

func TestUsageWithoutEvent(t *testing.T) {
	account, tmp := usageAccount(t)
	cc, _ := usageAdapter(stream(initLine(), resultLine()), tmp, 0, nil)
	if usage, _ := cc.Usage(account); usage != nil {
		t.Errorf("got %s", model.Dumps(usage.ToJSON()))
	}
}

func TestUsageFailedRunWithoutEvent(t *testing.T) {
	account, tmp := usageAccount(t)
	cc, _ := usageAdapter(stream(initLine(), resultLine()), tmp, 1, nil)
	if usage, _ := cc.Usage(account); usage != nil {
		t.Errorf("got %s", model.Dumps(usage.ToJSON()))
	}
}

func atLimitEvent(t *testing.T) *model.Dict {
	event := rateLimitEvent(t)
	windows := unifiedWindows(event)
	five := windows.Get("five_hour").(*model.Dict)
	five.Set("utilization", 1.0)
	five.Set("status", "allowed_warning")
	windows.Get("seven_day").(*model.Dict).Set("status", "rejected")
	return event
}

func TestEventsOnePerWindowAtLimit(t *testing.T) {
	account, tmp := usageAccount(t)
	cc, _ := usageAdapter(stream(initLine(), atLimitEvent(t), resultLine()), tmp, 0, nil)
	events, err := cc.Events(account, clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	at := model.IsoFormat(clock.Now())
	want := []any{
		model.NewDict(
			"schema_version", 1, "kind", "harness.limit", "source", "claude-code", "at", at, "task", nil,
			"account", "claude-code:second",
			"data", model.NewDict("window", "5-hour", "used_pct", 100.0, "resets_at", model.IsoFormat(fiveHourReset),
				"status", "allowed_warning"),
		),
		model.NewDict(
			"schema_version", 1, "kind", "harness.limit", "source", "claude-code", "at", at, "task", nil,
			"account", "claude-code:second",
			"data", model.NewDict("window", "weekly", "used_pct", 81.0, "resets_at", model.IsoFormat(weeklyReset),
				"status", "rejected"),
		),
	}
	got := make([]any, len(events))
	for i, e := range events {
		got[i] = e.ToDict()
	}
	if model.Dumps(got) != model.Dumps(want) {
		t.Errorf("got  %s\nwant %s", model.Dumps(got), model.Dumps(want))
	}
}

func TestEventsNoneBelowLimit(t *testing.T) {
	account, tmp := usageAccount(t)
	cc, _ := usageAdapter(stream(rateLimitEvent(t)), tmp, 0, nil)
	if events, err := cc.Events(account, clock.Now()); err != nil || len(events) != 0 {
		t.Errorf("events %v err %v", events, err)
	}
}

func TestEventsWhenUsageFails(t *testing.T) {
	account, tmp := usageAccount(t)
	cc, _ := usageAdapter("", tmp, 1, nil)
	if events, err := cc.Events(account, clock.Now()); err != nil || len(events) != 0 {
		t.Errorf("events %v err %v", events, err)
	}
}

// At a limit claude -p exits non-zero, and its output still says which limit.
func TestAFailedRunsRateLimitEventIsRead(t *testing.T) {
	account, tmp := usageAccount(t)
	cc, _ := usageAdapter(stream(initLine(), atLimitEvent(t), resultLine()), tmp, 1, nil)
	usage, err := cc.Usage(account)
	if err != nil || usage == nil || !usage.AtLimit() {
		t.Fatalf("usage %v err %v", usage, err)
	}
	cc, _ = usageAdapter(stream(initLine(), atLimitEvent(t), resultLine()), tmp, 1, nil)
	events, err := cc.Events(account, clock.Now())
	if err != nil || len(events) != 2 || events[1].Kind != "harness.limit" || events[1].Data.Get("window") != "weekly" ||
		events[1].Data.Get("status") != "rejected" {
		t.Errorf("events %v err %v", events, err)
	}
}
