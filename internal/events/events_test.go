package events

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/testutil"
)

func ev(kind, task string, minutes int, data ...any) model.Event {
	return model.Event{
		Kind: kind, Source: "barn", At: clock.Now().Add(time.Duration(minutes) * time.Minute),
		Task: task, Data: model.NewDict(data...),
	}
}

func kinds(events []model.Event) string {
	var out []string
	for _, e := range events {
		out = append(out, e.Kind)
	}
	return strings.Join(out, " ")
}

func intp(n int) *int { return &n }

func mustRead(t *testing.T, log *EventLog, n *int, kind, task string) []model.Event {
	t.Helper()
	events, err := log.Read(n, kind, task)
	if err != nil {
		t.Fatal(err)
	}
	return events
}

func appendTo(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func TestAppendCreatesTheFolderAndWritesOneLineEach(t *testing.T) {
	testutil.Isolated(t)
	log := NewEventLog(filepath.Join(t.TempDir(), "state", "barn", "events.jsonl"))
	if err := log.Append(ev("task.created", "a", 0)); err != nil {
		t.Fatal(err)
	}
	if err := log.Append(ev("task.started", "a", 0, "work_dir", "/w", "session_id", "1")); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(log.Path)
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatal(lines)
	}
	want := `{"schema_version": 2, "kind": "task.started", "source": "barn", "time": "2026-12-18T23:00:00+01:00", ` +
		`"task": "a", "account": null, "data": {"work_dir": "/w", "session_id": "1"}}`
	if lines[1] != want {
		t.Fatalf("got  %s\nwant %s", lines[1], want)
	}
}

func TestAppendFailureIsE015(t *testing.T) {
	testutil.Isolated(t)
	blocker := filepath.Join(t.TempDir(), "file")
	os.WriteFile(blocker, nil, 0o644)
	err := NewEventLog(filepath.Join(blocker, "events.jsonl")).Append(ev("task.created", "", 0))
	var e *errs.Error
	if !errors.As(err, &e) || e.Code != "E015" {
		t.Fatal(err)
	}
}

func TestReadMissingLogIsEmpty(t *testing.T) {
	if got := mustRead(t, NewEventLog(filepath.Join(t.TempDir(), "events.jsonl")), nil, "", ""); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestReadSkipsBadLinesAndFilters(t *testing.T) {
	testutil.Isolated(t)
	log := NewEventLog(filepath.Join(t.TempDir(), "events.jsonl"))
	log.Append(ev("task.created", "a", 0))
	appendTo(t, log.Path, "not json\n[1, 2]\n{\"no\": \"kind\"}\n\n")
	log.Append(ev("task.started", "b", 1))
	log.Append(ev("task.finished", "a", 2))
	if got := kinds(mustRead(t, log, nil, "", "")); got != "task.created task.started task.finished" {
		t.Error(got)
	}
	if got := kinds(mustRead(t, log, intp(2), "", "")); got != "task.started task.finished" {
		t.Error(got)
	}
	if got := mustRead(t, log, intp(0), "", ""); len(got) != 0 {
		t.Error(got)
	}
	if got := kinds(mustRead(t, log, nil, "", "a")); got != "task.created task.finished" {
		t.Error(got)
	}
	if got := mustRead(t, log, nil, "task.started", ""); len(got) != 1 || got[0].Task != "b" {
		t.Error(got)
	}
	if got := kinds(mustRead(t, log, intp(1), "task.*", "")); got != "task.finished" {
		t.Error(got)
	}
}

func TestReadRoundTrips(t *testing.T) {
	testutil.Isolated(t)
	log := NewEventLog(filepath.Join(t.TempDir(), "events.jsonl"))
	event := ev("harness.limit", "", 0, "window", "weekly", "used_percent", 100)
	log.Append(event)
	got := mustRead(t, log, nil, "", "")
	if len(got) != 1 || !model.Equal(got[0].ToDict(), event.ToDict()) {
		t.Fatal(got)
	}
}

func TestFollowYieldsOnlyNewEvents(t *testing.T) {
	testutil.Isolated(t)
	log := NewEventLog(filepath.Join(t.TempDir(), "events.jsonl"))
	log.Append(ev("task.created", "old", 0))
	started := model.Dumps(ev("task.started", "new", 0).ToDict())
	go func() {
		time.Sleep(50 * time.Millisecond)
		log.Append(ev("task.created", "other", 0))
		log.Append(ev("task.created", "new", 0))
		f, _ := os.OpenFile(log.Path, os.O_APPEND|os.O_WRONLY, 0)
		defer f.Close()
		f.WriteString("garbage\n")
		f.WriteString(started[:20])
		time.Sleep(50 * time.Millisecond)
		f.WriteString(started[20:] + "\n")
	}()
	var got []string
	for e := range log.Follow("", "new", 10*time.Millisecond) {
		got = append(got, e.Kind)
		if len(got) == 2 {
			break
		}
	}
	if strings.Join(got, " ") != "task.created task.started" {
		t.Fatal(got)
	}
}

func TestFollowWaitsForTheFile(t *testing.T) {
	testutil.Isolated(t)
	log := NewEventLog(filepath.Join(t.TempDir(), "events.jsonl"))
	time.AfterFunc(50*time.Millisecond, func() { log.Append(ev("task.created", "a", 0)) })
	for e := range log.Follow("", "", 10*time.Millisecond) {
		if e.Task != "a" {
			t.Fatal(e)
		}
		break
	}
}

func TestFnmatch(t *testing.T) {
	cases := []struct {
		pattern, kind string
		want          bool
	}{
		{"task.*", "task.started", true},
		{"task.*", "harness.limit", false},
		{"task.?tarted", "task.started", true},
		{"[th]ask.x", "hask.x", true},
		{"[!t]ask.x", "task.x", false},
		{"task.started", "task.started.x", false},
		{"[", "[", true},
	}
	for _, c := range cases {
		if got := compile(c.pattern).MatchString(c.kind); got != c.want {
			t.Errorf("%q vs %q: %v", c.pattern, c.kind, got)
		}
	}
}

func TestFollowStartsWhereReadEnded(t *testing.T) {
	testutil.Isolated(t)
	log := NewEventLog(filepath.Join(t.TempDir(), "events.jsonl"))
	log.Append(ev("task.created", "a", 0))
	half := model.Dumps(ev("task.started", "a", 0).ToDict())
	f, err := os.OpenFile(log.Path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(half[:20])
	if got := kinds(mustRead(t, log, nil, "", "")); got != "task.created" {
		t.Fatal(got)
	}
	f.WriteString(half[20:] + "\n")
	f.Close()
	log.Append(ev("task.done", "a", 0))
	found := make(chan string, 2)
	go func() {
		for e := range log.Follow("", "", 10*time.Millisecond) {
			found <- e.Kind
		}
	}()
	var got []string
	for len(got) < 2 {
		select {
		case kind := <-found:
			got = append(got, kind)
		case <-time.After(2 * time.Second):
			t.Fatalf("followed %v", got)
		}
	}
	if strings.Join(got, " ") != "task.started task.done" {
		t.Fatal(got)
	}
}

// A last line cut short by a killed command is skipped on read.
func TestACutLastLineIsSkipped(t *testing.T) {
	testutil.Isolated(t)
	log := NewEventLog(filepath.Join(t.TempDir(), "events.jsonl"))
	log.Append(ev("task.created", "a", 0))
	log.Append(ev("task.started", "a", 1))
	data, err := os.ReadFile(log.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(log.Path, data[:len(data)-20], 0o644); err != nil {
		t.Fatal(err)
	}
	if got := kinds(mustRead(t, log, nil, "", "")); got != "task.created" {
		t.Fatal(got)
	}
}

// The event appended after a cut last line starts on a line of its own and is read.
func TestAnAppendAfterACutLastLineIsRead(t *testing.T) {
	testutil.Isolated(t)
	log := NewEventLog(filepath.Join(t.TempDir(), "events.jsonl"))
	log.Append(ev("task.created", "a", 0))
	appendTo(t, log.Path, `{"schema_version": 1, "kind": "task.sta`)
	log.Append(ev("task.finished", "a", 2))
	if got := kinds(mustRead(t, log, nil, "", "")); got != "task.created task.finished" {
		t.Fatal(got)
	}
}

func TestTheLogAndItsFolderAreOnlyTheUsers(t *testing.T) {
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)
	dir := filepath.Join(t.TempDir(), "state")
	log := NewEventLog(filepath.Join(dir, "events.jsonl"))
	if err := log.Append(model.Event{Kind: "task.created", Source: "barn", At: clock.Now(), Data: model.NewDict()}); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]os.FileMode{dir: 0o700, log.Path: 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s: mode %04o, want %04o", path, got, want)
		}
	}
}

func TestAppendTightensAnOlderLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := NewEventLog(path).Append(model.Event{Kind: "task.created", Source: "barn", At: clock.Now(), Data: model.NewDict()}); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("mode %04o", info.Mode().Perm())
	}
}

func TestAppendTightensAnOlderDefaultStateFolder(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_STATE_HOME", xdg)
	dir := filepath.Join(xdg, "barn")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := NewEventLog(filepath.Join(dir, "events.jsonl")).Append(model.Event{Kind: "task.created", Source: "barn", At: clock.Now(), Data: model.NewDict()}); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(dir); info.Mode().Perm() != 0o700 {
		t.Errorf("mode %04o", info.Mode().Perm())
	}
}
