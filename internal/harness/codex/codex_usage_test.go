package codex

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// appServer is the app server's lines with rate-limits result in place of the id-2 reply's result.
func appServer(t *testing.T, rateLimits *model.Dict) string {
	t.Helper()
	recorded := lines(t, "app_server_lines")
	if rateLimits == nil {
		return recorded
	}
	var out []string
	for _, line := range strings.SplitAfter(recorded, "\n") {
		if strings.HasPrefix(line, `{"id":2,`) {
			line = model.Dumps(model.NewDict("id", 2, "result", rateLimits)) + "\n"
		}
		out = append(out, line)
	}
	return strings.Join(out, "")
}

func businessResult(t *testing.T) *model.Dict { return result(t, "rate_limits_result_business") }

func windowsStr(u *model.Usage) string {
	if u == nil {
		return "nil"
	}
	var out []string
	for _, w := range u.Windows {
		out = append(out, model.Dumps(w.ToJSON()))
	}
	return strings.Join(out, " ")
}

func TestUsageAsksTheAppServerForRateLimits(t *testing.T) {
	e := setup(t)
	answer := appServer(t, nil)
	r := newRecorder(map[string][]run.Completed{"codex app-server": ok(answer + `{"id":3,"result":{}}` + "\n")})
	u, err := e.adapter(r, nil).Usage(e.account)
	if err != nil {
		t.Fatal(err)
	}
	converses := r.calls("Converse")
	if len(converses) != 1 || len(r.Calls) != 1 {
		t.Fatal(r.Calls)
	}
	c := converses[0]
	if !slices.Equal(c.Argv, []string{"codex", "app-server"}) || c.Timeout != 30*time.Second ||
		envStr(c.Env) != envStr(homeEnv(e.account.ConfigDir)) {
		t.Errorf("converse %q %+v", c.Argv, c)
	}
	if c.Cwd == "" || !r.emptyCwd {
		t.Errorf("cwd %q, empty %v", c.Cwd, r.emptyCwd)
	} else if _, err := os.Stat(c.Cwd); !os.IsNotExist(err) {
		t.Errorf("cwd %s still there", c.Cwd)
	}
	sent := strings.Split(strings.TrimSuffix(*c.Stdin, "\n"), "\n")
	want := []string{
		`{"id":1,"method":"initialize","params":{"clientInfo":{"name":"barn","version":"dev"}}}`,
		`{"method":"initialized"}`,
		`{"id":2,"method":"account/rateLimits/read","params":{"excludeResetCreditDetails":true}}`,
	}
	if !slices.Equal(sent, want) {
		t.Errorf("stdin %q", sent)
	}
	recorded := strings.Split(strings.TrimSuffix(answer, "\n"), "\n")
	if reply(recorded[0], 2) != nil || reply(recorded[1], 2) != nil || reply(recorded[2], 2) == nil ||
		reply(`{"id":2,"method":"x"}`, 2) != nil {
		t.Error("the read stops on the wrong line")
	}
	resets := time.Unix(1798761600, 0).Local()
	wantWindow := model.UsageWindow{Name: "spend limit", UsedPct: 2, ResetsAt: resets, Status: "allowed"}
	if u == nil || len(u.Windows) != 1 || u.Windows[0] != wantWindow || !u.ReadAt.Equal(clock.Now()) {
		t.Errorf("usage %s", windowsStr(u))
	}
}

func TestUsageNamesTheWindowsByTheirLength(t *testing.T) {
	e := setup(t)
	limits := businessResult(t)
	rl := limits.Get("rateLimits").(*model.Dict)
	rl.Set("primary", model.NewDict("usedPercent", 42, "windowDurationMins", 300, "resetsAt", 1798700000))
	rl.Set("secondary", model.NewDict("usedPercent", 12.5, "windowDurationMins", 10080, "resetsAt", nil))
	rl.Set("individualLimit", nil)
	r := newRecorder(map[string][]run.Completed{"codex app-server": ok(appServer(t, limits))})
	u, _ := e.adapter(r, nil).Usage(e.account)
	want := []model.UsageWindow{
		{Name: "5-hour", UsedPct: 42, ResetsAt: time.Unix(1798700000, 0).Local(), Status: "allowed", Minutes: 300},
		{Name: "weekly", UsedPct: 12.5, Status: "allowed", Minutes: 10080},
	}
	if u == nil || !slices.Equal(u.Windows, want) {
		t.Errorf("usage %s", windowsStr(u))
	}

	rl.Set("primary", model.NewDict("usedPercent", 3, "windowDurationMins", 60))
	rl.Set("secondary", model.NewDict("windowDurationMins", 60))
	r.Script["codex app-server"] = ok(appServer(t, limits))
	u, _ = e.adapter(r, nil).Usage(e.account)
	if u == nil || len(u.Windows) != 1 || u.Windows[0].Name != "60-minute" || u.Windows[0].Minutes != 60 {
		t.Errorf("usage %s", windowsStr(u))
	}
}

func TestUsageIsRejectedAtTheLimit(t *testing.T) {
	e := setup(t)
	for _, set := range []func(*model.Dict){
		func(d *model.Dict) { d.Get("rateLimits").(*model.Dict).Set("rateLimitReachedType", "individual_limit") },
		func(d *model.Dict) { d.Set("ordinaryUsageAllowed", false) },
	} {
		limits := businessResult(t)
		set(limits)
		r := newRecorder(map[string][]run.Completed{"codex app-server": ok(appServer(t, limits))})
		u, _ := e.adapter(r, nil).Usage(e.account)
		if u == nil || len(u.Windows) != 1 || u.Windows[0].Status != "rejected" || !u.Windows[0].AtLimit() {
			t.Errorf("usage %s", windowsStr(u))
		}
	}
	limits := businessResult(t)
	limits.Set("ordinaryUsageAllowed", true)
	r := newRecorder(map[string][]run.Completed{"codex app-server": ok(appServer(t, limits))})
	if u, _ := e.adapter(r, nil).Usage(e.account); u == nil || u.Windows[0].Status != "allowed" {
		t.Errorf("usage %s", windowsStr(u))
	}
}

func TestUsageIsNilWithoutAnAnswer(t *testing.T) {
	e := setup(t)
	recorded := strings.SplitAfter(lines(t, "app_server_lines"), "\n")
	for _, answer := range []string{
		"",
		recorded[0] + recorded[1],
		recorded[0] + `{"id":2,"error":{"code":-32600,"message":"not signed in"}}` + "\n",
		recorded[0] + `{"id":2,"result":{"rateLimits":null}}` + "\n",
		"not json\n",
	} {
		r := newRecorder(map[string][]run.Completed{"codex app-server": ok(answer)})
		if u, err := e.adapter(r, nil).Usage(e.account); u != nil || err != nil {
			t.Errorf("%q: usage %s, %v", answer, windowsStr(u), err)
		}
	}
}

func TestUsageOffReadsNothing(t *testing.T) {
	e := setup(t)
	r := newRecorder(nil)
	h := e.adapter(r, map[string]any{"usage": "off"})
	u, err := h.Usage(e.account)
	events, err2 := h.Events(e.account, clock.Now())
	if u != nil || err != nil || len(events) != 0 || err2 != nil || len(r.Calls) != 0 {
		t.Error(u, err, events, err2)
	}
}

func TestEventsRaiseALimitPerWindowAtItsLimit(t *testing.T) {
	e := setup(t)
	limits := businessResult(t)
	rl := limits.Get("rateLimits").(*model.Dict)
	rl.Set("primary", model.NewDict("usedPercent", 100, "windowDurationMins", 300, "resetsAt", 1798700000))
	rl.Set("secondary", model.NewDict("usedPercent", 40, "windowDurationMins", 10080, "resetsAt", 1798761600))
	r := newRecorder(map[string][]run.Completed{"codex app-server": ok(appServer(t, limits))})
	events, err := e.adapter(r, nil).Events(e.account, clock.Now().Add(-time.Hour))
	if err != nil || len(events) != 1 {
		t.Fatal(events, err)
	}
	ev := events[0]
	want := model.NewDict("window", "5-hour", "used_pct", 100.0, "resets_at",
		model.IsoFormat(time.Unix(1798700000, 0).Local()), "status", "allowed")
	if ev.Kind != "harness.limit" || ev.Source != "codex" || ev.Account != "codex:work" || !ev.At.Equal(clock.Now()) ||
		!model.Equal(ev.Data, want) {
		t.Errorf("event %s", model.Dumps(ev.ToDict()))
	}

	rl.Set("rateLimitReachedType", "primary")
	r.Script["codex app-server"] = ok(appServer(t, limits))
	events, _ = e.adapter(r, nil).Events(e.account, clock.Now())
	if len(events) != 3 || events[2].Data.Get("window") != "spend limit" || events[2].Data.Get("status") != "rejected" {
		t.Errorf("events %d", len(events))
	}
}
