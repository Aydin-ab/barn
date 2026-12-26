package model

import (
	"strings"
	"testing"
	"time"
)

var named = time.Date(2026, 12, 26, 9, 30, 0, 0, time.UTC)

func dictFrom(t *testing.T, text string) *Dict {
	t.Helper()
	d, err := LoadsDict(text)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestInProgressIsWrittenWithAnUnderscore(t *testing.T) {
	if InProgress != "in_progress" || InProgress.Label() != "in progress" {
		t.Errorf("%q %q", InProgress, InProgress.Label())
	}
}

func TestTaskStateWritesTheStandardNames(t *testing.T) {
	state := TaskState{Status: InProgress, On: "claude-code:work", Folder: "/w",
		Sessions: []SessionRef{{Harness: "claude-code", Account: "work", ID: "a1", Extra: &Dict{}, StartedAt: named, Ended: "switched"}}}
	got := Dumps(state.ToDict())
	want := `{"schema_version": 2, "status": "in_progress", "account": "claude-code:work", "work_dir": "/w", ` +
		`"started_at": null, "finished_at": null, "sessions": [{"harness": "claude-code", "account": "claude-code:work", ` +
		`"id": "a1", "extra": {}, "started_at": "2026-12-26T09:30:00+00:00", "end_reason": "switched"}]}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	back, err := TaskStateFromDict(dictFrom(t, got))
	if err != nil || back.Status != InProgress || back.On != "claude-code:work" || back.Folder != "/w" ||
		back.Sessions[0].Account != "work" || back.Sessions[0].Ended != "switched" {
		t.Errorf("%v %+v", err, back)
	}
}

// A sidecar Barn wrote before the names changed still reads.
func TestTaskStateReadsTheEarlierNames(t *testing.T) {
	state, err := TaskStateFromDict(dictFrom(t, `{"schema_version": 1, "status": "in-progress", "on": "claude-code:work", "folder": "/w", `+
		`"sessions": [{"harness": "claude-code", "account": "work", "id": "a1", "ended": "stopped"}]}`))
	if err != nil || state.Status != InProgress || state.On != "claude-code:work" || state.Folder != "/w" ||
		state.Sessions[0].On() != "claude-code:work" || state.Sessions[0].Ended != "stopped" {
		t.Errorf("%v %+v", err, state)
	}
	if _, err := TaskStateFromDict(dictFrom(t, `{"status": "doing"}`)); err == nil {
		t.Error("no error")
	}
	// An account's name may hold a colon, in either form.
	for _, account := range []string{"a:b", "fake:a:b"} {
		state, err := TaskStateFromDict(dictFrom(t, `{"sessions": [{"harness": "fake", "account": "`+account+`", "id": "a1"}]}`))
		if err != nil || state.Sessions[0].Account != "a:b" {
			t.Errorf("%s: %v %+v", account, err, state)
		}
	}
}

func TestEventsWriteTime(t *testing.T) {
	e := Event{Kind: "task.started", Source: "barn", At: named, Task: "fix-login", Data: NewDict("work_dir", "/w", "session_id", "a1")}
	got := Dumps(e.ToDict())
	want := `{"schema_version": 2, "kind": "task.started", "source": "barn", "time": "2026-12-26T09:30:00+00:00", ` +
		`"task": "fix-login", "account": null, "data": {"work_dir": "/w", "session_id": "a1"}}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	back, err := EventFromDict(dictFrom(t, got))
	if err != nil || !back.At.Equal(named) || Dumps(back.Data) != `{"work_dir": "/w", "session_id": "a1"}` {
		t.Errorf("%v %+v", err, back)
	}
}

// An event logged before the names changed reads with today's names, so the log reads the same throughout.
func TestAnEventWithNoTimeSaysSo(t *testing.T) {
	if _, err := EventFromDict(dictFrom(t, `{"kind": "task.created"}`)); err == nil || !strings.Contains(err.Error(), "time") {
		t.Errorf("%v", err)
	}
}

func TestEventsReadTheEarlierNames(t *testing.T) {
	for text, want := range map[string]string{
		`{"schema_version": 1, "kind": "task.switched", "at": "2026-12-26T09:30:00+00:00", "data": {"folder": "/w", "session": "s2", "previous_session": "s1"}}`: `{"work_dir": "/w", "session_id": "s2", "previous_session_id": "s1"}`,
		`{"schema_version": 1, "kind": "harness.limit", "at": "2026-12-26T09:30:00+00:00", "data": {"window": "5-hour", "used_pct": 100}}`:                       `{"window": "5-hour", "used_percent": 100}`,
	} {
		e, err := EventFromDict(dictFrom(t, text))
		if err != nil || !e.At.Equal(named) || Dumps(e.Data) != want {
			t.Errorf("%v %s %s", err, e.At, Dumps(e.Data))
		}
	}
}

func TestUsageOutputHoldsOnlyItsWindows(t *testing.T) {
	u := Usage{Windows: []UsageWindow{{Name: "5-hour", UsedPct: 40, ResetsAt: named, Status: "allowed", Minutes: 300}}, ReadAt: named}
	want := `{"windows": [{"name": "5-hour", "used_percent": 40.0, "resets_at": "2026-12-26T09:30:00+00:00", "status": "allowed", "at_limit": false}]}`
	if got := Dumps(u.ToJSON()); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	cache := Dumps(u.CacheJSON())
	if !strings.Contains(cache, `"used_percent": 40.0`) || !strings.Contains(cache, `"minutes": 300`) || !strings.Contains(cache, `"read_at": "2026-12-26T09:30:00+00:00"`) {
		t.Errorf("cache %s", cache)
	}
	back, err := UsageFromJSON(dictFrom(t, cache))
	if err != nil || !back.ReadAt.Equal(named) || back.Windows[0].UsedPct != 40 || back.Windows[0].Minutes != 300 {
		t.Errorf("%v %+v", err, back)
	}
}

// A usage read cached before the names changed still reads.
func TestUsageReadsTheEarlierName(t *testing.T) {
	u, err := UsageFromJSON(dictFrom(t, `{"windows": [{"name": "5-hour", "used_pct": 40, "resets_at": null}], "read_at": "2026-12-26T09:30:00+00:00"}`))
	if err != nil || u.Windows[0].UsedPct != 40 {
		t.Errorf("%v %+v", err, u)
	}
}

func TestTaskJSONUsesTheStandardNames(t *testing.T) {
	task := &Task{Name: "fix-login", Status: InProgress, Path: "/t/fix-login", Meta: NewDict("created", Date{Year: 2026, Month: 12, Day: 26}),
		State: TaskState{On: "claude-code:work", Folder: "/w", Sessions: []SessionRef{{Harness: "claude-code", Account: "work", ID: "a1", Extra: &Dict{}}}}}
	want := `{"name": "fix-login", "status": "in_progress", "path": "/t/fix-login", "created": "2026-12-26", "account": "claude-code:work", ` +
		`"work_dir": "/w", "started_at": null, "finished_at": null, "session_id": "a1"}`
	if got := Dumps(task.ToJSON()); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	task.Meta.Set("work_dir", "~/src/fix-login")
	if got := task.WorkDirKey(); !strings.HasSuffix(got, "/src/fix-login") || strings.HasPrefix(got, "~") {
		t.Errorf("%q", got)
	}
}
