package commands_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/commands"
	"github.com/Aydin-ab/barn/internal/model"
)

func fill(t *testing.T, b *app.Barn) {
	t.Helper()
	at := clock.Now()
	for _, e := range []model.Event{
		{Kind: "task.created", Source: "barn", At: at, Task: "fix-auth", Data: model.NewDict()},
		{Kind: "task.started", Source: "barn", At: at.Add(5 * time.Minute), Task: "fix-auth", Account: "fake:a", Data: model.NewDict("work_dir", "/w", "session_id", "7")},
		{Kind: "harness.limit", Source: "fake", At: at.Add(70 * time.Minute), Account: "fake:a", Data: model.NewDict("window", "weekly")},
	} {
		if err := b.Log.Append(e); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTextIsOneLinePerEvent(t *testing.T) {
	b := tasksBarn(t, nil, "")
	fill(t, b)
	code, out, _ := barn(t, "events")
	want := []string{
		"2026-12-18 23:00  task.created   fix-auth",
		"2026-12-18 23:05  task.started   fix-auth  fake:a  work_dir=/w session_id=7",
		"2026-12-19 00:10  harness.limit            fake:a  window=weekly",
	}
	if code != 0 || !reflect.DeepEqual(lines(out), want) {
		t.Errorf("got %d %q", code, out)
	}
}

func TestFiltersAndCount(t *testing.T) {
	b := tasksBarn(t, nil, "")
	fill(t, b)
	if _, out, _ := barn(t, "events", "--tail", "1"); !strings.HasPrefix(out, "2026-12-19 00:10  harness.limit  ") {
		t.Errorf("--tail 1: %q", out)
	}
	_, out, _ := barn(t, "events", "--task", "fix-auth", "--kind", "task.started")
	if !reflect.DeepEqual(lines(out), []string{"2026-12-18 23:05  task.started  fix-auth  fake:a  work_dir=/w session_id=7"}) {
		t.Errorf("filtered: %q", out)
	}
}

// Aligned columns, a limit's window and use, a switch's old account, Go's true and false, ~ for home.
func TestTextFollowsW26(t *testing.T) {
	b := tasksBarn(t, nil, "")
	home := os.Getenv("HOME")
	at := clock.Now()
	for _, e := range []model.Event{
		{Kind: "task.started", Source: "barn", At: at, Task: "fix-auth", Account: "claude-code:work",
			Data: model.NewDict("work_dir", filepath.Join(home, "Coding", "api"), "detached", true, "dry", false, "n", int64(2), "from", nil)},
		{Kind: "harness.limit", Source: "fake", At: at.Add(32 * time.Minute), Account: "claude-code:second",
			Data: model.NewDict("window", "5-hour", "used_percent", 100.0, "resets_at", "2026-12-19T04:00:00+01:00")},
		{Kind: "harness.limit", Source: "fake", At: at.Add(32 * time.Minute), Account: "claude-code:work",
			Data: model.NewDict("window", "weekly", "used_percent", 99.6)},
		{Kind: "task.switched", Source: "barn", At: at.Add(32 * time.Minute), Task: "big-refactor", Account: "claude-code:work",
			Data: model.NewDict("from", "claude-code:second", "to", "claude-code:work", "session_id", "7", "path", "/x")},
	} {
		if err := b.Log.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	code, out, _ := barn(t, "events", "--tail", "4")
	want := []string{
		"2026-12-18 23:00  task.started   fix-auth      claude-code:work    work_dir=~/Coding/api detached=true dry=false n=2 from=null",
		"2026-12-18 23:32  harness.limit                claude-code:second  5-hour 100%",
		"2026-12-18 23:32  harness.limit                claude-code:work    weekly 99%",
		"2026-12-18 23:32  task.switched  big-refactor  claude-code:work    from claude-code:second",
	}
	if code != 0 || !reflect.DeepEqual(lines(out), want) {
		t.Errorf("got %d\n%s", code, out)
	}
}

func TestJSON(t *testing.T) {
	b := tasksBarn(t, nil, "")
	fill(t, b)
	code, data := runJSON(t, "events", "--kind", "task.*")
	var got []string
	for _, e := range data.Get("events").([]any) {
		got = append(got, e.(*model.Dict).Get("kind").(string))
	}
	if code != 0 || !reflect.DeepEqual(got, []string{"task.created", "task.started"}) {
		t.Errorf("got %d %v", code, got)
	}
	if d := model.Dumps(dig(data, "events", 1, "data")); d != `{"work_dir": "/w", "session_id": "7"}` {
		t.Errorf("data: %s", d)
	}
}

func TestEmptyLog(t *testing.T) {
	tasksBarn(t, nil, "")
	if code, out, _ := barn(t, "events"); code != 0 || strings.TrimSpace(out) != "No events." {
		t.Errorf("got %d %q", code, out)
	}
	if _, out, _ := barn(t, "events", "--json"); out != `{"api_version": 1, "events": []}`+"\n" {
		t.Errorf("got %q", out)
	}
}

func TestFollowPrintsTheTailThenNewEventsAsJSONLines(t *testing.T) {
	b := tasksBarn(t, nil, "")
	fill(t, b)
	commands.SetFollowPoll(t, 10*time.Millisecond)
	stop := make(chan struct{})
	commands.SetInterrupted(t, stop)
	go func() {
		time.Sleep(50 * time.Millisecond)
		if err := b.Log.Append(model.Event{Kind: "task.finished", Source: "barn", At: clock.Now(), Task: "fix-auth", Data: model.NewDict()}); err != nil {
			t.Error(err)
		}
		time.Sleep(250 * time.Millisecond)
		close(stop)
	}()
	code, out, _ := barn(t, "events", "--follow", "--json", "--task", "fix-auth")
	var got []string
	for _, line := range lines(out) {
		e, err := model.LoadsDict(line)
		if err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		got = append(got, e.Get("kind").(string))
	}
	if code != 130 || !reflect.DeepEqual(got, []string{"task.created", "task.started", "task.finished"}) {
		t.Errorf("got %d %v", code, got)
	}
}

// A task switched from no account has no detail: the account column has the new one.
func TestASwitchFromNoAccountHasNoDetail(t *testing.T) {
	b := tasksBarn(t, nil, "")
	e := model.Event{Kind: "task.switched", Source: "barn", At: clock.Now(), Task: "fix-auth", Account: "fake:a",
		Data: model.NewDict("from", nil, "to", "fake:a", "session_id", "7")}
	if err := b.Log.Append(e); err != nil {
		t.Fatal(err)
	}
	expect(t, []string{"events"}, 0, "2026-12-18 23:00  task.switched  fix-auth  fake:a\n", "")
}

// A wide character takes two terminal columns and a combining mark none, so the next column still lines up.
func TestEventsAlignByDisplayColumns(t *testing.T) {
	b := tasksBarn(t, nil, "")
	for _, name := range []string{"日本語", "cafe\u0301", "fix-auth"} {
		e := model.Event{Kind: "task.started", Source: "barn", At: clock.Now(), Task: name, Account: "fake:a", Data: model.NewDict()}
		if err := b.Log.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	expect(t, []string{"events"}, 0, "2026-12-18 23:00  task.started  日本語    fake:a\n"+
		"2026-12-18 23:00  task.started  cafe\u0301      fake:a\n"+
		"2026-12-18 23:00  task.started  fix-auth  fake:a\n", "")
}

func logTasks(t *testing.T, b *app.Barn, names ...string) {
	t.Helper()
	for _, name := range names {
		if err := b.Log.Append(model.Event{Kind: "task.created", Source: "barn", At: clock.Now(), Task: name, Data: model.NewDict()}); err != nil {
			t.Fatal(err)
		}
	}
}

// --task takes a unique prefix, as the other commands do, and a removed task's exact name.
func TestEventsTaskIsAPrefixOrARemovedTasksName(t *testing.T) {
	b := tasksBarn(t, nil, "")
	for _, name := range []string{"fix-auth", "fix-login", "write-docs"} {
		if code, _, errOut := barn(t, "new", name); code != 0 {
			t.Fatal(errOut)
		}
	}
	logTasks(t, b, "gone-task")
	created := func(name string) string { return "2026-12-18 23:00  task.created  " + name }
	for arg, want := range map[string]string{"fix-l": "fix-login", "write": "write-docs", "fix-auth": "fix-auth", "gone-task": "gone-task"} {
		code, out, errOut := barn(t, "events", "--task", arg)
		if code != 0 || errOut != "" || !strings.HasPrefix(out, created(want)) || len(lines(out)) != 1 {
			t.Errorf("%s: %d %q %q", arg, code, out, errOut)
		}
	}
	expect(t, []string{"events", "--task", "fix"}, 1, "", "barn: E002 fix matches several tasks: fix-auth, fix-login\n")
	expect(t, []string{"events", "--task", "gone"}, 0, "No events.\n", "")
}

// A removed task's exact name wins over the current tasks it's a prefix of, whether one or several.
func TestEventsTaskIsARemovedTasksNameBeforeAPrefix(t *testing.T) {
	tasksBarn(t, nil, "")
	do := func(argv ...string) {
		if code, _, errOut := barn(t, argv...); code != 0 {
			t.Fatal(argv, errOut)
		}
	}
	do("new", "fix")
	do("rm", "fix")
	for _, current := range []string{"fix-auth", "fix-login"} {
		do("new", current)
		code, out, errOut := barn(t, "events", "--task", "fix")
		got := lines(out)
		if code != 0 || errOut != "" || len(got) != 2 || !strings.Contains(got[0], "task.created  fix  ") || !strings.Contains(got[1], "task.removed  fix  ") {
			t.Errorf("after %s: %d %q %q", current, code, out, errOut)
		}
		code, data := runJSON(t, "events", "--task", "fix")
		events, _ := data.Get("events").([]any)
		if code != 0 || len(events) != 2 || dig(events, 0, "kind") != "task.created" || dig(events, 0, "task") != "fix" ||
			dig(events, 1, "kind") != "task.removed" || dig(events, 1, "task") != "fix" {
			t.Errorf("after %s: %d %s", current, code, model.Dumps(data))
		}
	}
	expect(t, []string{"events", "--task", "nothing"}, 0, "No events.\n", "")
	expect(t, []string{"events", "--task", "nothing", "--json"}, 0, `{"api_version": 1, "events": []}`+"\n", "")
}

// --follow resolves --task once, in the same order; a name that matches nothing is waited for.
func TestFollowResolvesTheTask(t *testing.T) {
	for arg, want := range map[string][]string{
		"write": {"task.created write-docs", "task.finished write-docs"},
		"fix":   {"task.created fix", "task.removed fix", "task.finished fix"},
		"later": {"task.finished later"},
	} {
		t.Run(arg, func(t *testing.T) {
			b := tasksBarn(t, nil, "")
			for _, argv := range [][]string{{"new", "fix"}, {"rm", "fix"}, {"new", "fix-auth"}, {"new", "write-docs"}} {
				if code, _, errOut := barn(t, argv...); code != 0 {
					t.Fatal(argv, errOut)
				}
			}
			commands.SetFollowPoll(t, 10*time.Millisecond)
			stop := make(chan struct{})
			commands.SetInterrupted(t, stop)
			go func() {
				defer close(stop)
				time.Sleep(50 * time.Millisecond)
				for _, name := range []string{"fix", "fix-auth", "write-docs", "later"} {
					if err := b.Log.Append(model.Event{Kind: "task.finished", Source: "barn", At: clock.Now(), Task: name, Data: model.NewDict()}); err != nil {
						t.Error(err)
					}
				}
				time.Sleep(250 * time.Millisecond)
			}()
			code, out, _ := barn(t, "events", "--follow", "--json", "--task", arg)
			var got []string
			for _, line := range lines(out) {
				e, err := model.LoadsDict(line)
				if err != nil {
					t.Fatalf("%q: %v", line, err)
				}
				got = append(got, model.PyStr(e.Get("kind"))+" "+model.PyStr(e.Get("task")))
			}
			if code != 130 || !reflect.DeepEqual(got, want) {
				t.Errorf("got %d %q, want %q", code, got, want)
			}
		})
	}
}

// logTimes logs an event at each time before now, named by how long before.
func logTimes(t *testing.T, b *app.Barn, ago ...string) {
	t.Helper()
	for _, name := range ago {
		d, err := time.ParseDuration(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Log.Append(model.Event{Kind: "task.created", Source: "barn", At: clock.Now().Add(-d), Task: name, Data: model.NewDict()}); err != nil {
			t.Fatal(err)
		}
	}
}

// Now is 2026-12-18 23:00. A range starts at --since and ends before --until, each a duration, a date or a
// date and time, and has no limit of 20 unless --tail gives one.
func TestEventsRanges(t *testing.T) {
	b := tasksBarn(t, nil, "")
	logTimes(t, b, "96h", "72h", "47h", "23h", "22h", "2h", "30m", "10m")
	for _, c := range []struct {
		argv, want string
	}{
		{"--since 30m", "30m 10m"},
		{"--since 2h", "2h 30m 10m"},
		{"--since 3d", "72h 47h 23h 22h 2h 30m 10m"},
		{"--since 2026-12-18", "23h 22h 2h 30m 10m"},
		{"--since 2026-12-18T01:00", "22h 2h 30m 10m"},
		{"--until 2h", "96h 72h 47h 23h 22h"},
		{"--until 2026-12-17", "96h 72h"},
		{"--until 2026-12-18T01:00", "96h 72h 47h 23h"},
		{"--since 2026-12-17 --until 2026-12-18", "47h"},
		{"--since 1d6h", "23h 22h 2h 30m 10m"},
		{"--since 1h59", "30m 10m"},
		{"--since 2026-12-18T21:00:00+01:00", "2h 30m 10m"},
		{"--since 2026-12-18T20:00:00.000001Z", "30m 10m"},
		{"--until 2026-12-18T21:00:00", "96h 72h 47h 23h 22h"},
		{"--until 2026-12-18T20:00:00.000001Z", "96h 72h 47h 23h 22h 2h"},
		{"--since 3d --until 2h --tail 2", "23h 22h"},
		{"--since 3d --tail 0", ""},
		{"--since 1h --until 2h", ""},
		{"--tail 3", "2h 30m 10m"},
	} {
		code, data := runJSON(t, append([]string{"events"}, strings.Fields(c.argv)...)...)
		var got []string
		for _, e := range data.Get("events").([]any) {
			got = append(got, e.(*model.Dict).Get("task").(string))
		}
		if code != 0 || strings.Join(got, " ") != c.want {
			t.Errorf("%s: %d %v, want %s", c.argv, code, got, c.want)
		}
	}
}

func TestARangeLiftsTheDefaultOf20(t *testing.T) {
	b := tasksBarn(t, nil, "")
	for range 25 {
		logTimes(t, b, "10m")
	}
	for argv, want := range map[string]int{"": 20, "--since 1h": 25, "--until 1m": 25, "--since 1h --tail 21": 21} {
		if _, out, _ := barn(t, append([]string{"events"}, strings.Fields(argv)...)...); len(lines(out)) != want {
			t.Errorf("events %s: %d lines, want %d", argv, len(lines(out)), want)
		}
	}
}

// --tail 0 --follow shows only new events; --follow with --since prints the range first.
func TestFollowAfterATailOrARange(t *testing.T) {
	for argv, want := range map[string]string{
		"--tail 0":            "new",
		"--since 1h":          "30m 10m new",
		"--since 1h --tail 1": "10m new",
	} {
		t.Run(argv, func(t *testing.T) {
			b := tasksBarn(t, nil, "")
			logTimes(t, b, "2h", "30m", "10m")
			commands.SetFollowPoll(t, 10*time.Millisecond)
			stop := make(chan struct{})
			commands.SetInterrupted(t, stop)
			go func() {
				defer close(stop)
				time.Sleep(50 * time.Millisecond)
				if err := b.Log.Append(model.Event{Kind: "task.created", Source: "barn", At: clock.Now(), Task: "new", Data: model.NewDict()}); err != nil {
					t.Error(err)
				}
				time.Sleep(250 * time.Millisecond)
			}()
			code, out, _ := barn(t, append([]string{"events", "--follow", "--json"}, strings.Fields(argv)...)...)
			var got []string
			for _, line := range lines(out) {
				e, err := model.LoadsDict(line)
				if err != nil {
					t.Fatalf("%q: %v", line, err)
				}
				got = append(got, model.PyStr(e.Get("task")))
			}
			if code != 130 || strings.Join(got, " ") != want {
				t.Errorf("got %d %v, want %s", code, got, want)
			}
		})
	}
}
