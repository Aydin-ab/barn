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
	state := TaskState{Status: InProgress, CreatedAt: named, On: "claude-code:work", Folder: "/w",
		Sessions: []SessionRef{{Harness: "claude-code", Account: "work", ID: "a1", Extra: &Dict{}, StartedAt: named, Ended: "switched"}}}
	got := Dumps(state.ToDict())
	want := `{"schema_version": 1, "status": "in_progress", "created_at": "2026-12-26T09:30:00+00:00", "account": "claude-code:work", "work_dir": "/w", ` +
		`"started_at": null, "finished_at": null, "sessions": [{"harness": "claude-code", "account": "claude-code:work", ` +
		`"id": "a1", "extra": {}, "started_at": "2026-12-26T09:30:00+00:00", "end_reason": "switched"}]}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	back, err := TaskStateFromDict(dictFrom(t, got))
	if err != nil || back.Status != InProgress || !back.CreatedAt.Equal(named) || back.On != "claude-code:work" || back.Folder != "/w" ||
		back.Sessions[0].Account != "work" || back.Sessions[0].Ended != "switched" {
		t.Errorf("%v %+v", err, back)
	}
}

// Barn reads only the names it writes.
func TestTaskStateReadsOnlyTheStandardNames(t *testing.T) {
	for _, status := range []string{"in-progress", "doing"} {
		if _, err := TaskStateFromDict(dictFrom(t, `{"status": "`+status+`"}`)); err == nil {
			t.Errorf("%s: no error", status)
		}
	}
	state, err := TaskStateFromDict(dictFrom(t, `{"on": "claude-code:work", "folder": "/w", `+
		`"sessions": [{"harness": "claude-code", "account": "claude-code:work", "id": "a1", "ended": "stopped"}]}`))
	if err != nil || state.On != "" || state.Folder != "" || state.Sessions[0].Ended != "" {
		t.Errorf("%v %+v", err, state)
	}
	if _, err := TaskStateFromDict(dictFrom(t, `{"sessions": [{"harness": "claude-code", "account": "work", "id": "a1"}]}`)); err == nil {
		t.Error("an account without its harness: no error")
	}
	// An account's name may hold a colon.
	state, err = TaskStateFromDict(dictFrom(t, `{"sessions": [{"harness": "fake", "account": "fake:a:b", "id": "a1"}]}`))
	if err != nil || state.Sessions[0].Account != "a:b" {
		t.Errorf("%v %+v", err, state)
	}
}

func TestEventsWriteTime(t *testing.T) {
	e := Event{Kind: "task.started", Source: "barn", At: named, Task: "fix-login", Data: NewDict("work_dir", "/w", "session_id", "a1")}
	got := Dumps(e.ToDict())
	want := `{"schema_version": 1, "kind": "task.started", "source": "barn", "time": "2026-12-26T09:30:00+00:00", ` +
		`"task": "fix-login", "account": null, "data": {"work_dir": "/w", "session_id": "a1"}}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	back, err := EventFromDict(dictFrom(t, got))
	if err != nil || !back.At.Equal(named) || Dumps(back.Data) != `{"work_dir": "/w", "session_id": "a1"}` {
		t.Errorf("%v %+v", err, back)
	}
}

func TestAnEventWithNoTimeSaysSo(t *testing.T) {
	for _, text := range []string{`{"kind": "task.created"}`, `{"kind": "task.created", "at": "2026-12-26T09:30:00+00:00"}`} {
		if _, err := EventFromDict(dictFrom(t, text)); err == nil || !strings.Contains(err.Error(), "time") {
			t.Errorf("%s: %v", text, err)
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

func TestAUsageWindowNeedsUsedPercent(t *testing.T) {
	_, err := UsageFromJSON(dictFrom(t, `{"windows": [{"name": "5-hour", "used_pct": 40, "resets_at": null}], "read_at": "2026-12-26T09:30:00+00:00"}`))
	if err == nil || !strings.Contains(err.Error(), "used_percent") {
		t.Errorf("%v", err)
	}
}

func TestTaskJSONUsesTheStandardNames(t *testing.T) {
	task := &Task{Name: "fix-login", Status: InProgress, Path: "/t/fix-login", Meta: NewDict(),
		State: TaskState{CreatedAt: named, On: "claude-code:work", Folder: "/w", Sessions: []SessionRef{{Harness: "claude-code", Account: "work", ID: "a1", Extra: &Dict{}}}}}
	want := `{"name": "fix-login", "status": "in_progress", "path": "/t/fix-login", "created_at": "2026-12-26T09:30:00+00:00", "account": "claude-code:work", ` +
		`"work_dir": "/w", "started_at": null, "finished_at": null, "session_id": "a1"}`
	if got := Dumps(task.ToJSON()); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	task.Meta.Set("work_dir", "~/src/fix-login")
	if got := task.WorkDirKey(); !strings.HasSuffix(got, "/src/fix-login") || strings.HasPrefix(got, "~") {
		t.Errorf("%q", got)
	}
}
