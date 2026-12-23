package model

import (
	"math"
	"math/big"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/testutil"
)

func TestStatusLabels(t *testing.T) {
	var labels []string
	for _, s := range Statuses {
		labels = append(labels, s.Label())
	}
	if strings.Join(labels, ",") != "to do,in progress,done" {
		t.Fatalf("got %v", labels)
	}
}

func TestParseOn(t *testing.T) {
	h, a, err := ParseOn("claude-code:work")
	if err != nil || h != "claude-code" || a != "work" {
		t.Fatalf("got %q %q %v", h, a, err)
	}
	for _, bad := range []string{"claude-code", ":work", "claude-code:"} {
		_, _, err := ParseOn(bad)
		e, ok := err.(*errs.Error)
		if !ok || e.Code != "E007" || e.Message != "no account "+bad+" in config" {
			t.Errorf("%q: got %v", bad, err)
		}
	}
}

func sameState(t *testing.T, a, b TaskState) {
	t.Helper()
	if !Equal(a.ToDict(), b.ToDict()) || Dumps(a.ToDict()) != Dumps(b.ToDict()) {
		t.Fatalf("%s != %s", Dumps(a.ToDict()), Dumps(b.ToDict()))
	}
}

func TestStateRoundTrips(t *testing.T) {
	testutil.Isolated(t)
	ref := SessionRef{"claude-code", "work", "46457969", NewDict("session_id", "4645"), clock.Now(), ""}
	state := TaskState{On: "claude-code:work", Folder: "/w", StartedAt: clock.Now(), Sessions: []SessionRef{ref}}
	again, err := TaskStateFromDict(state.ToDict())
	if err != nil {
		t.Fatal(err)
	}
	sameState(t, again, state)
	cur := again.Current()
	if cur == nil || !Equal(cur.ToDict(), ref.ToDict()) {
		t.Fatalf("got %+v", cur)
	}
	text := DumpsIndent(state.ToDict(), 2)
	loaded, err := LoadsDict(text)
	if err != nil {
		t.Fatal(err)
	}
	again, err = TaskStateFromDict(loaded)
	if err != nil {
		t.Fatal(err)
	}
	sameState(t, again, state)
	want := `{
  "schema_version": 1,
  "status": "todo",
  "on": "claude-code:work",
  "folder": "/w",
  "started_at": "2026-12-18T23:00:00+01:00",
  "finished_at": null,
  "sessions": [
    {
      "harness": "claude-code",
      "account": "work",
      "id": "46457969",
      "extra": {
        "session_id": "4645"
      },
      "started_at": "2026-12-18T23:00:00+01:00",
      "ended": null
    }
  ]
}`
	if text != want {
		t.Fatalf("got\n%s", text)
	}
	if (&TaskState{}).Current() != nil {
		t.Fatal("empty state has a current session")
	}
}

func TestStateFromDictDefaultsAndErrors(t *testing.T) {
	s, err := TaskStateFromDict(NewDict("folder", "/w//x/", "sessions", nil))
	if err != nil || s.Folder != "/w/x" || s.On != "" || len(s.Sessions) != 0 {
		t.Fatalf("got %+v %v", s, err)
	}
	for _, bad := range []*Dict{
		NewDict("started_at", "soon"),
		NewDict("sessions", []any{NewDict("harness", "h")}),
		NewDict("sessions", "x"),
	} {
		if _, err := TaskStateFromDict(bad); err == nil {
			t.Errorf("%s: no error", Dumps(bad))
		}
	}
}

func TestTaskJSONHasTheSettledKeys(t *testing.T) {
	dir := t.TempDir()
	task := Task{Name: "fix-auth", Status: Todo, Path: dir, Meta: NewDict("type", "coding", "priority", "high")}
	got := task.ToJSON()
	for _, key := range []string{"name", "status", "path", "priority", "account", "session"} {
		if !got.Has(key) {
			t.Errorf("no %s", key)
		}
	}
	keys := []string{}
	for _, k := range got.Keys() {
		keys = append(keys, k.(string))
	}
	want := "name,status,path,type,priority,created,due,depends_on,account,folder,started_at,finished_at,session"
	if strings.Join(keys, ",") != want {
		t.Fatalf("got %v", keys)
	}
	if Dumps(got) != `{"name": "fix-auth", "status": "todo", "path": "`+dir+`", "type": "coding", "priority": "high", "created": null, "due": null, "depends_on": [], "account": null, "folder": null, "started_at": null, "finished_at": null, "session": null}` {
		t.Fatalf("got %s", Dumps(got))
	}
	task.Meta.Set("created", Date{2026, 12, 1})
	task.Meta.Set("depends_on", []any{"a", 2})
	task.State.Sessions = []SessionRef{{ID: "s1"}, {ID: "s2"}}
	got = task.ToJSON()
	if got.Get("created") != "2026-12-01" || got.Get("session") != "s2" || !Equal(got.Get("depends_on"), []string{"a", "2"}) {
		t.Fatalf("got %s", Dumps(got))
	}
}

func TestPriorityAndFolderKeyNeedValidStrings(t *testing.T) {
	home := testutil.Isolated(t)
	task := func(pairs ...any) *Task {
		return &Task{Name: "a", Status: Todo, Path: t.TempDir(), Meta: NewDict(pairs...)}
	}
	if task("priority", "high").Priority() != "high" {
		t.Fatal("high")
	}
	for _, bad := range []any{"urgent", []any{"high"}, 1, nil, ""} {
		if task("priority", bad).Priority() != "medium" {
			t.Errorf("%v", bad)
		}
	}
	if got := task("folder", "~/w").FolderKey(); got != filepath.Join(home, "w") {
		t.Fatalf("got %q", got)
	}
	if got := task("folder", "/a/./b//").FolderKey(); got != "/a/b" {
		t.Fatalf("got %q", got)
	}
	for _, bad := range []any{123, "", nil, []any{"/w"}} {
		if task("folder", bad).FolderKey() != "" {
			t.Errorf("%v", bad)
		}
	}
	if task("due", "soon").Due() != "soon" || task("created", 5).Created() != 5 {
		t.Fatal("due or created")
	}
	if task().Type() != nil || task("source", []any{"x"}).Source() == nil {
		t.Fatal("type or source")
	}
}

func TestDependsOnNames(t *testing.T) {
	cases := []struct {
		value any
		want  []string
		ok    bool
	}{
		{nil, []string{}, true},
		{"a", []string{"a"}, true},
		{[]any{"a", 1, nil}, []string{"a", "1", "None"}, true},
		{5, nil, false},
		{NewDict("a", 1), nil, false},
	}
	for _, c := range cases {
		got, ok := DependsOnNames(NewDict("depends_on", c.value))
		if ok != c.ok || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v: got %v %v", c.value, got, ok)
		}
	}
	task := Task{Meta: NewDict("depends_on", 5)}
	if d := task.DependsOn(); d == nil || len(d) != 0 {
		t.Fatalf("got %v", d)
	}
}

func TestEventRoundTrips(t *testing.T) {
	testutil.Isolated(t)
	e := Event{"harness.limit", "claude-code", clock.Now(), "", "claude-code:work", NewDict("window", "weekly")}
	again, err := EventFromDict(e.ToDict())
	if err != nil {
		t.Fatal(err)
	}
	if Dumps(again.ToDict()) != Dumps(e.ToDict()) || e.ToDict().Get("schema_version") != 1 {
		t.Fatalf("got %s", Dumps(again.ToDict()))
	}
	if Dumps(e.ToDict()) != `{"schema_version": 1, "kind": "harness.limit", "source": "claude-code", "at": "2026-12-18T23:00:00+01:00", "task": null, "account": "claude-code:work", "data": {"window": "weekly"}}` {
		t.Fatalf("got %s", Dumps(e.ToDict()))
	}
	d, _ := LoadsDict(`{"kind": "task.created", "at": "2026-12-18T22:00:00Z"}`)
	e, err = EventFromDict(d)
	if err != nil || e.Source != "barn" || e.Data.Len() != 0 || IsoFormat(e.At) != "2026-12-18T22:00:00+00:00" {
		t.Fatalf("got %+v %v", e, err)
	}
	for _, bad := range []string{`{"at": "2026-12-18"}`, `{"kind": "k"}`, `{"kind": "k", "at": "x"}`, `{"kind": "k", "at": "2026-12-18", "data": 1}`} {
		d, _ := LoadsDict(bad)
		if _, err := EventFromDict(d); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}

func TestUsageLimit(t *testing.T) {
	testutil.Isolated(t)
	w := UsageWindow{"weekly", 81.0, time.Date(2026, 12, 19, 11, 0, 0, 0, Naive), "allowed_warning", 10080}
	if (Usage{[]UsageWindow{w}, clock.Now()}).AtLimit() {
		t.Fatal("at limit")
	}
	if !(UsageWindow{"5-hour", 40.0, time.Time{}, "rejected", 300}).AtLimit() || !(UsageWindow{"5-hour", 100, time.Time{}, "allowed", 300}).AtLimit() {
		t.Fatal("not at limit")
	}
	u := Usage{[]UsageWindow{w}, clock.Now()}
	want := `{"windows": [{"name": "weekly", "used_pct": 81.0, "resets_at": "2026-12-19T11:00:00", "status": "allowed_warning", "at_limit": false}], "read_at": "2026-12-18T23:00:00+01:00", "at_limit": false}`
	if Dumps(u.ToJSON()) != want {
		t.Fatalf("got %s", Dumps(u.ToJSON()))
	}
	d, _ := LoadsDict(want)
	again, err := UsageFromJSON(d)
	if err != nil || Dumps(again.ToJSON()) != want {
		t.Fatalf("got %v", err)
	}
	// The account cache keeps the window's length, which --json leaves out.
	again, err = UsageFromJSON(u.CacheJSON())
	if err != nil || again.Windows[0].Minutes != 10080 || Dumps(again.ToJSON()) != want {
		t.Fatalf("got %+v %v", again, err)
	}
	d, _ = LoadsDict(`{"windows": [{"name": "weekly", "used_pct": 5, "minutes": "x"}], "read_at": "2026-12-18T23:00:00+01:00"}`)
	if _, err := UsageFromJSON(d); err == nil {
		t.Fatal("minutes: no error")
	}
	d, _ = LoadsDict(`{"windows": [{"name": "weekly", "used_pct": 5}], "read_at": "2026-12-18T23:00:00+01:00"}`)
	again, err = UsageFromJSON(d)
	if err != nil || again.Windows[0].Status != "unknown" || again.Windows[0].UsedPct != 5 {
		t.Fatalf("got %+v %v", again, err)
	}
}

func TestProbeJSON(t *testing.T) {
	yes := true
	p := Probe{true, &yes, "2.1", map[string]bool{"stop": true, "events": true}, map[string]bool{"harness.limit": true}, ""}
	want := `{"installed": true, "signed_in": true, "version": "2.1", "capabilities": ["events", "stop"], "event_kinds": ["harness.limit"], "detail": ""}`
	if Dumps(p.ToJSON()) != want {
		t.Fatalf("got %s", Dumps(p.ToJSON()))
	}
	d, _ := LoadsDict(want)
	again, err := ProbeFromJSON(d)
	if err != nil || Dumps(again.ToJSON()) != want {
		t.Fatalf("got %v", err)
	}
	d, _ = LoadsDict(`{"installed": false}`)
	again, err = ProbeFromJSON(d)
	if err != nil || again.SignedIn != nil || Dumps(again.ToJSON()) != `{"installed": false, "signed_in": null, "version": null, "capabilities": [], "event_kinds": [], "detail": ""}` {
		t.Fatalf("got %s %v", Dumps(again.ToJSON()), err)
	}
}

func TestAccountAndSessionOn(t *testing.T) {
	if (Account{"claude-code", "work", "/c"}).On() != "claude-code:work" || (SessionRef{Harness: "fake", Account: "a"}).On() != "fake:a" {
		t.Fatal("on")
	}
	if strings.Join(Capabilities, ",") != "stop,resume,fork,usage,events,status" {
		t.Fatal("capabilities")
	}
}

func TestIsoFormat(t *testing.T) {
	cases := map[string]time.Time{
		"2026-12-18T23:00:00+01:00":        time.Date(2026, 12, 18, 23, 0, 0, 0, time.FixedZone("", 3600)),
		"2026-12-18T23:00:00.000120-05:30": time.Date(2026, 12, 18, 23, 0, 0, 120500, time.FixedZone("", -19800)),
		"2026-12-18T23:00:00+00:00":        time.Date(2026, 12, 18, 23, 0, 0, 0, time.UTC),
		"2026-12-18T23:00:05":              time.Date(2026, 12, 18, 23, 0, 5, 0, Naive),
	}
	for want, at := range cases {
		if got := IsoFormat(at); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	if PyStr(cases["2026-12-18T23:00:00+01:00"]) != "2026-12-18 23:00:00+01:00" {
		t.Fatal("str of a datetime")
	}
}

func TestFromIsoFormat(t *testing.T) {
	good := map[string]string{
		"2026-12-18T23:00:00+01:00":        "2026-12-18T23:00:00+01:00",
		"2026-12-18 23:00:00.5+01:00":      "2026-12-18T23:00:00.500000+01:00",
		"2026-12-18T23:00:00.1234567-0130": "2026-12-18T23:00:00.123456-01:30",
		"2026-12-18T23:00Z":                "2026-12-18T23:00:00+00:00",
		"2026-12-18T23":                    "2026-12-18T23:00:00",
		"2026-12-18":                       "2026-12-18T00:00:00",
		"20261218":                         "2026-12-18T00:00:00",
	}
	for in, want := range good {
		at, err := FromIsoFormat(in)
		if err != nil || IsoFormat(at) != want {
			t.Errorf("%q: got %q %v", in, IsoFormat(at), err)
		}
	}
	for _, bad := range []string{"", "soon", "2026-12-18T", "2026-12-18X23:00", "2026-12-18T25:00", "2026-12-1"} {
		if _, err := FromIsoFormat(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
	if _, err := FromIsoFormat("soon"); err.Error() != "Invalid isoformat string: 'soon'" {
		t.Fatalf("got %v", err)
	}
	if _, err := FromIsoFormat("2026-13-01"); err.Error() != "month must be in 1..12" {
		t.Fatalf("got %v", err)
	}
}

func TestPyStrAndFloatRepr(t *testing.T) {
	cases := []struct {
		v    any
		want string
	}{
		{nil, "None"}, {true, "True"}, {5, "5"}, {1.0, "1.0"}, {0.1, "0.1"}, {1e16, "1e+16"}, {1e-5, "1e-05"},
		{0.0001, "0.0001"}, {123456789012345.6, "123456789012345.6"}, {math.Copysign(0, -1), "-0.0"}, {math.Inf(1), "inf"},
		{"it's", "it's"}, {[]any{"a", 1, nil, "it's"}, `['a', 1, None, "it's"]`},
		{NewDict("a", Date{2026, 1, 2}), "{'a': datetime.date(2026, 1, 2)}"}, {Date{2026, 1, 2}, "2026-01-02"},
		{new(big.Int).Lsh(big.NewInt(1), 70), "1180591620717411303424"},
	}
	for _, c := range cases {
		if got := PyStr(c.v); got != c.want {
			t.Errorf("%#v: got %q, want %q", c.v, got, c.want)
		}
	}
}

func TestDict(t *testing.T) {
	d := NewDict("b", 1, "a", 2)
	d.Set("b", 3)
	d.Set("c", 4)
	d.Delete("a")
	d.Delete("zz")
	if Dumps(d) != `{"b": 3, "c": 4}` || d.Len() != 2 || d.Get("a") != nil || !d.Has("c") {
		t.Fatalf("got %s", Dumps(d))
	}
	var none *Dict
	if none.Len() != 0 || none.Get("x") != nil || none.Copy().Len() != 0 || len(none.Keys()) != 0 {
		t.Fatal("nil dict")
	}
	c := d.Copy()
	c.Set("d", 5)
	if d.Has("d") {
		t.Fatal("copy shares")
	}
	if !Equal(NewDict("x", []any{1, 2.0}), NewDict("x", []any{1.0, 2})) || Equal(NewDict("x", 1), NewDict("x", "1")) {
		t.Fatal("equal")
	}
}

func TestJSONMatchesPython(t *testing.T) {
	v := NewDict("s", "é\n\"\\\x01😀\x7f", "n", nil, "l", []any{}, "d", &Dict{}, "f", 2.5, "i", -3, 1, "int key", "nan", math.NaN())
	want := `{"s": "\u00e9\n\"\\\u0001\ud83d\ude00\u007f", "n": null, "l": [], "d": {}, "f": 2.5, "i": -3, "1": "int key", "nan": NaN}`
	if got := Dumps(v); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	got := DumpsIndent(NewDict("a", []any{1, NewDict()}, "b", NewDict("c", true)), 2)
	if got != "{\n  \"a\": [\n    1,\n    {}\n  ],\n  \"b\": {\n    \"c\": true\n  }\n}" {
		t.Fatalf("got %s", got)
	}
	loaded, err := Loads(`{"b": 1, "a": [1.5, 1e2, 12345678901234567890123, "x", true, null], "b": 2}`)
	if err != nil {
		t.Fatal(err)
	}
	if Dumps(loaded) != `{"b": 2, "a": [1.5, 100.0, 12345678901234567890123, "x", true, null]}` {
		t.Fatalf("got %s", Dumps(loaded))
	}
	for _, bad := range []string{"", "{", `{"a": 1} x`, "[1,]"} {
		if _, err := Loads(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
	if _, err := LoadsDict("[]"); err == nil {
		t.Fatal("a list is not a dict")
	}
	if Dumps(Date{2026, 12, 1}) != `"2026-12-01"` {
		t.Fatal("default=str")
	}
}

func TestSessionExtraThatIsEmptyOrFalseReadsAsEmpty(t *testing.T) {
	for _, extra := range []string{`[]`, `0`, `""`, `false`, `null`, `{}`} {
		d, err := LoadsDict(`{"harness": "fake", "account": "a", "id": "s1", "extra": ` + extra + `}`)
		if err != nil {
			t.Fatal(err)
		}
		ref, err := SessionRefFromDict(d)
		if err != nil || ref.Extra.Len() != 0 || Dumps(ref.ToDict().Get("extra")) != "{}" {
			t.Errorf("%s: got %v %v", extra, ref.Extra, err)
		}
	}
	for _, extra := range []string{`[["a", "b"]]`, `5`, `"x"`} {
		d, _ := LoadsDict(`{"harness": "fake", "account": "a", "id": "s1", "extra": ` + extra + `}`)
		if _, err := SessionRefFromDict(d); err == nil {
			t.Errorf("%s: read", extra)
		}
	}
}
