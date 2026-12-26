// Package model is Barn's data: tasks and their sidecar state, accounts, sessions, probes, usage and events.
//
// Where Python has None for an optional string, Go has "", and for an optional time the zero time.
package model

import (
	"errors"
	"fmt"
	"math/big"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Aydin-ab/barn/internal/errs"
)

// Capabilities are the optional parts of the Harness interface.
var Capabilities = []string{"stop", "resume", "fork", "usage", "events", "status"}

// Status is a task's status, kept in its .barn.json sidecar.
type Status string

const (
	Todo       Status = "todo"
	InProgress Status = "in_progress"
	Done       Status = "done"
)

// Statuses are every status, in board order.
var Statuses = []Status{Todo, InProgress, Done}

// Label is the status in words: "to do", "in progress", "done".
func (s Status) Label() string {
	switch s {
	case Todo:
		return "to do"
	case InProgress:
		return "in progress"
	}
	return string(s)
}

// ParseOn splits "harness:account" into its two parts.
func ParseOn(text string) (string, string, error) {
	harness, account, found := strings.Cut(text, ":")
	if !found || harness == "" || account == "" {
		return "", "", &errs.Error{Code: "E007", Message: "no account " + text + " in config"}
	}
	return harness, account, nil
}

func isoOrNil(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return IsoFormat(t)
}

// iso is Python's _iso: a date or time in ISO form, nil for nil, anything else as plain text.
func iso(v any) any {
	switch v := v.(type) {
	case nil:
		return nil
	case Date:
		return v.IsoFormat()
	case time.Time:
		return IsoFormat(v)
	}
	return PyStr(v)
}

func strOrNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// dt is Python's _dt: nil, a time, or text read with FromIsoFormat.
func dt(v any) (time.Time, error) {
	switch v := v.(type) {
	case nil:
		return time.Time{}, nil
	case time.Time:
		return v, nil
	}
	return FromIsoFormat(PyStr(v))
}

var errMissing = errors.New("missing key")

func need(d *Dict, key string) (any, error) {
	v, ok := d.Lookup(key)
	if !ok {
		return nil, fmt.Errorf("%w %s", errMissing, pyRepr(key))
	}
	return v, nil
}

func optString(d *Dict, key string) (string, error) {
	switch v := d.Get(key).(type) {
	case nil:
		return "", nil
	case string:
		return v, nil
	default:
		return "", fmt.Errorf("%s: not a string: %s", key, pyRepr(v))
	}
}

func dictOf(v any) (*Dict, error) {
	switch v := v.(type) {
	case nil:
		return &Dict{}, nil
	case *Dict:
		return v.Copy(), nil
	}
	return nil, fmt.Errorf("not a mapping: %s", pyRepr(v))
}

// cleanPath is str(Path(p)) for a non-empty p: repeated slashes and "." parts go, as does a trailing slash.
func cleanPath(p string) string {
	if p == "" {
		return "."
	}
	lead := ""
	switch {
	case strings.HasPrefix(p, "//") && !strings.HasPrefix(p, "///"):
		lead = "//"
	case strings.HasPrefix(p, "/"):
		lead = "/"
	}
	var parts []string
	for _, part := range strings.Split(p, "/") {
		if part != "" && part != "." {
			parts = append(parts, part)
		}
	}
	out := lead + strings.Join(parts, "/")
	if out == "" {
		return "."
	}
	return out
}

// expandUser is Path.expanduser for "~" and "~/...".
func expandUser(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p
	}
	home := os.Getenv("HOME")
	if home == "" {
		if h, err := os.UserHomeDir(); err == nil {
			home = h
		}
	}
	return cleanPath(home + p[1:])
}

// SessionRef is one harness session of a task.
type SessionRef struct {
	Harness   string
	Account   string
	ID        string
	Extra     *Dict
	StartedAt time.Time
	Ended     string // "stopped", "switched" or ""
}

// On is "harness:account".
func (s SessionRef) On() string { return s.Harness + ":" + s.Account }

func (s SessionRef) ToDict() *Dict {
	return NewDict(
		"harness", s.Harness,
		"account", s.On(),
		"id", s.ID,
		"extra", s.Extra.Copy(),
		"started_at", isoOrNil(s.StartedAt),
		"end_reason", strOrNil(s.Ended),
	)
}

func SessionRefFromDict(d *Dict) (SessionRef, error) {
	var s SessionRef
	harness, err := need(d, "harness")
	if err != nil {
		return s, err
	}
	account, err := need(d, "account")
	if err != nil {
		return s, err
	}
	id, err := need(d, "id")
	if err != nil {
		return s, err
	}
	h, ok1 := harness.(string)
	a, ok2 := account.(string)
	if !ok1 || !ok2 {
		return s, errors.New("harness and account must be strings")
	}
	// A sidecar from before schema_version 2 gives the account's name alone.
	if name, full := strings.CutPrefix(a, h+":"); full {
		a = name
	}
	extra := &Dict{}
	if x := d.Get("extra"); truthy(x) {
		if extra, err = dictOf(x); err != nil {
			return s, err
		}
	}
	started, err := dt(d.Get("started_at"))
	if err != nil {
		return s, err
	}
	ended, err := optString(d, "end_reason")
	if err != nil {
		return s, err
	}
	if ended == "" {
		if ended, err = optString(d, "ended"); err != nil {
			return s, err
		}
	}
	return SessionRef{h, a, PyStr(id), extra, started, ended}, nil
}

// TaskStateSchemaVersion is the schema_version of the .barn.json sidecar.
const TaskStateSchemaVersion = 2

// TaskState is Barn's own state for a task, kept in the task's .barn.json sidecar. Recipes and NoRecipes are
// the recipes picked and dropped by new or start, kept until the task is done.
type TaskState struct {
	Status     Status
	On         string
	Folder     string
	StartedAt  time.Time
	FinishedAt time.Time
	Sessions   []SessionRef
	Recipes    []string
	NoRecipes  []string
}

func orTodo(s Status) Status {
	if s == "" {
		return Todo
	}
	return s
}

// Current is the last session, or nil.
func (t *TaskState) Current() *SessionRef {
	if len(t.Sessions) == 0 {
		return nil
	}
	return &t.Sessions[len(t.Sessions)-1]
}

func (t *TaskState) ToDict() *Dict {
	sessions := make([]any, len(t.Sessions))
	for i, s := range t.Sessions {
		sessions[i] = s.ToDict()
	}
	d := NewDict(
		"schema_version", TaskStateSchemaVersion,
		"status", string(orTodo(t.Status)),
		"account", strOrNil(t.On),
		"work_dir", strOrNil(t.Folder),
		"started_at", isoOrNil(t.StartedAt),
		"finished_at", isoOrNil(t.FinishedAt),
		"sessions", sessions,
	)
	if len(t.Recipes) > 0 {
		d.Set("recipes", anyList(t.Recipes))
	}
	if len(t.NoRecipes) > 0 {
		d.Set("no_recipes", anyList(t.NoRecipes))
	}
	return d
}

func anyList(names []string) []any {
	out := make([]any, len(names))
	for i, n := range names {
		out[i] = n
	}
	return out
}

func nameList(d *Dict, key string) ([]string, error) {
	v := d.Get(key)
	if !truthy(v) {
		return nil, nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil, errors.New(key + ": not a list")
	}
	out := make([]string, 0, len(list))
	for _, x := range list {
		s, ok := x.(string)
		if !ok {
			return nil, errors.New(key + ": not a list of names")
		}
		out = append(out, s)
	}
	return out, nil
}

func TaskStateFromDict(d *Dict) (TaskState, error) {
	var t TaskState
	var err error
	status, err := optString(d, "status")
	if err != nil {
		return t, err
	}
	// schema_version 1 wrote in-progress, on and folder.
	if status == "in-progress" {
		status = string(InProgress)
	}
	if status != "" && !slices.Contains(Statuses, Status(status)) {
		return t, errors.New("status: not one of todo, in_progress, done")
	}
	t.Status = Status(status)
	if t.On, err = optString(d, "account"); err != nil {
		return t, err
	}
	if t.On == "" {
		if t.On, err = optString(d, "on"); err != nil {
			return t, err
		}
	}
	key := "work_dir"
	if !d.Has(key) {
		key = "folder"
	}
	if folder := d.Get(key); truthy(folder) {
		s, ok := folder.(string)
		if !ok {
			return t, errors.New(key + ": not a string")
		}
		t.Folder = cleanPath(s)
	}
	if t.StartedAt, err = dt(d.Get("started_at")); err != nil {
		return t, err
	}
	if t.FinishedAt, err = dt(d.Get("finished_at")); err != nil {
		return t, err
	}
	if t.Recipes, err = nameList(d, "recipes"); err != nil {
		return t, err
	}
	if t.NoRecipes, err = nameList(d, "no_recipes"); err != nil {
		return t, err
	}
	sessions := d.Get("sessions")
	if !truthy(sessions) {
		return t, nil
	}
	list, ok := sessions.([]any)
	if !ok {
		return t, errors.New("sessions: not a list")
	}
	for _, x := range list {
		sd, ok := x.(*Dict)
		if !ok {
			return t, errors.New("sessions: not a mapping")
		}
		s, err := SessionRefFromDict(sd)
		if err != nil {
			return t, err
		}
		t.Sessions = append(t.Sessions, s)
	}
	return t, nil
}

// truthy is Python's bool() of a plain value.
func truthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case int:
		return v != 0
	case *big.Int:
		return v.Sign() != 0
	case float64:
		return v != 0
	case string:
		return v != ""
	case []any:
		return len(v) > 0
	case *Dict:
		return v.Len() > 0
	}
	return true
}

// Task is a task folder: TASK.md's frontmatter (Meta, every key kept in order), its body, and the sidecar state.
type Task struct {
	Name   string
	Status Status
	Path   string
	Meta   *Dict
	Body   string
	State  TaskState
}

// Created is the created key: a Date when well formed, else whatever it holds.
func (t *Task) Created() any { return t.Meta.Get("created") }

// WorkDirKey is TASK.md's optional work_dir key, the folder sessions work in, with ~ expanded; "" when unset.
func (t *Task) WorkDirKey() string {
	if v, ok := t.Meta.Get("work_dir").(string); ok && v != "" {
		return expandUser(cleanPath(v))
	}
	return ""
}

func (t *Task) ToJSON() *Dict {
	var session any
	if cur := t.State.Current(); cur != nil {
		session = cur.ID
	}
	return NewDict(
		"name", t.Name,
		"status", string(t.Status),
		"path", t.Path,
		"created", iso(t.Created()),
		"account", strOrNil(t.State.On),
		"work_dir", strOrNil(t.State.Folder),
		"started_at", isoOrNil(t.State.StartedAt),
		"finished_at", isoOrNil(t.State.FinishedAt),
		"session_id", session,
	)
}

// Account is one account of a harness.
type Account struct {
	Harness   string
	Name      string
	ConfigDir string
}

// On is "harness:account".
func (a Account) On() string { return a.Harness + ":" + a.Name }

// LaunchSpec is what an adapter needs to start a session.
type LaunchSpec struct {
	Account Account
	Folder  string
	Prompt  string
	Name    string
	Args    []string
	Env     map[string]string
}

// Probe is what an adapter finds out about a harness and an account.
type Probe struct {
	Installed    bool
	SignedIn     *bool // nil: the adapter can't tell
	Version      string
	Capabilities map[string]bool
	EventKinds   map[string]bool
	Detail       string
}

func sortedKeys(set map[string]bool) []string {
	keys := []string{}
	for k, in := range set {
		if in {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

func (p Probe) ToJSON() *Dict {
	var signedIn any
	if p.SignedIn != nil {
		signedIn = *p.SignedIn
	}
	return NewDict(
		"installed", p.Installed,
		"signed_in", signedIn,
		"version", strOrNil(p.Version),
		"capabilities", sortedKeys(p.Capabilities),
		"event_kinds", sortedKeys(p.EventKinds),
		"detail", p.Detail,
	)
}

func ProbeFromJSON(d *Dict) (Probe, error) {
	var p Probe
	installed, err := need(d, "installed")
	if err != nil {
		return p, err
	}
	p.Installed = truthy(installed)
	if v := d.Get("signed_in"); v != nil {
		b := truthy(v)
		p.SignedIn = &b
	}
	if p.Version, err = optString(d, "version"); err != nil {
		return p, err
	}
	if p.Capabilities, err = stringSet(d.Get("capabilities")); err != nil {
		return p, err
	}
	if p.EventKinds, err = stringSet(d.Get("event_kinds")); err != nil {
		return p, err
	}
	if v := d.Get("detail"); truthy(v) {
		p.Detail = PyStr(v)
	}
	return p, nil
}

func stringSet(v any) (map[string]bool, error) {
	set := map[string]bool{}
	if !truthy(v) {
		return set, nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("not a list: %s", pyRepr(v))
	}
	for _, x := range list {
		s, ok := x.(string)
		if !ok {
			return nil, fmt.Errorf("not a string: %s", pyRepr(x))
		}
		set[s] = true
	}
	return set, nil
}

// UsageWindow is one usage window of an account. Status is "allowed", "allowed_warning", "rejected" or
// "unknown"; set it, as Go has no default.
type UsageWindow struct {
	Name     string // as the harness's adapter names it: "5-hour", "weekly", "60-minute", "spend limit"
	UsedPct  float64
	ResetsAt time.Time
	Status   string
	Minutes  int // the window's length, which orders the usage columns; 0 when it has none, as a spend limit
}

func (w UsageWindow) AtLimit() bool { return w.Status == "rejected" || w.UsedPct >= 100 }

func (w UsageWindow) ToJSON() *Dict {
	return NewDict(
		"name", w.Name,
		"used_percent", w.UsedPct,
		"resets_at", isoOrNil(w.ResetsAt),
		"status", w.Status,
		"at_limit", w.AtLimit(),
	)
}

// UsageWindowFromJSON also reads the length, minutes, which only Barn's account cache has.
func UsageWindowFromJSON(d *Dict) (UsageWindow, error) {
	var w UsageWindow
	name, err := need(d, "name")
	if err != nil {
		return w, err
	}
	n, ok := name.(string)
	if !ok {
		return w, errors.New("name: not a string")
	}
	// A usage read cached before the rename has used_pct.
	pct, has := d.Lookup("used_percent")
	if !has {
		if pct, err = need(d, "used_pct"); err != nil {
			return w, err
		}
	}
	used, err := toFloat(pct)
	if err != nil {
		return w, err
	}
	resets, err := dt(d.Get("resets_at"))
	if err != nil {
		return w, err
	}
	status := "unknown"
	if v, ok := d.Lookup("status"); ok {
		s, ok := v.(string)
		if !ok {
			return w, errors.New("status: not a string")
		}
		status = s
	}
	minutes := 0
	if v := d.Get("minutes"); v != nil {
		if minutes, ok = v.(int); !ok {
			return w, errors.New("minutes: not an integer")
		}
	}
	return UsageWindow{n, used, resets, status, minutes}, nil
}

// toFloat is Python's float() of a plain value.
func toFloat(v any) (float64, error) {
	switch v := v.(type) {
	case float64:
		return v, nil
	case int:
		return float64(v), nil
	case bool:
		if v {
			return 1, nil
		}
		return 0, nil
	case *big.Int:
		f, _ := new(big.Float).SetInt(v).Float64()
		return f, nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(strings.ReplaceAll(v, "_", "")), 64)
		if err != nil {
			return 0, fmt.Errorf("could not convert string to float: %s", pyRepr(v))
		}
		return f, nil
	}
	return 0, fmt.Errorf("float() argument must be a string or a real number, not %s", pyRepr(v))
}

// Usage is an account's usage windows, read at a time.
type Usage struct {
	Windows []UsageWindow
	ReadAt  time.Time
}

func (u Usage) AtLimit() bool {
	return slices.ContainsFunc(u.Windows, UsageWindow.AtLimit)
}

func (u Usage) ToJSON() *Dict {
	windows := make([]any, len(u.Windows))
	for i, w := range u.Windows {
		windows[i] = w.ToJSON()
	}
	return NewDict("windows", windows)
}

// CacheJSON is ToJSON plus what the account cache needs and --json doesn't show: the minutes of each window
// that has a length, and when the usage was read.
func (u Usage) CacheJSON() *Dict {
	d := u.ToJSON()
	for i, w := range d.Get("windows").([]any) {
		if u.Windows[i].Minutes > 0 {
			w.(*Dict).Set("minutes", u.Windows[i].Minutes)
		}
	}
	d.Set("read_at", isoOrNil(u.ReadAt))
	return d
}

func UsageFromJSON(d *Dict) (Usage, error) {
	var u Usage
	u.Windows = []UsageWindow{}
	if v, ok := d.Lookup("windows"); ok {
		list, ok := v.([]any)
		if !ok {
			return u, errors.New("windows: not a list")
		}
		for _, x := range list {
			wd, ok := x.(*Dict)
			if !ok {
				return u, errors.New("windows: not a mapping")
			}
			w, err := UsageWindowFromJSON(wd)
			if err != nil {
				return u, err
			}
			u.Windows = append(u.Windows, w)
		}
	}
	at, err := need(d, "read_at")
	if err != nil {
		return u, err
	}
	u.ReadAt, err = dt(at)
	return u, err
}

// EventSchemaVersion is the schema_version of each event.
const EventSchemaVersion = 2

// Event is one line of the event log. Kind is an open set: task.*, harness.*, barn.*.
type Event struct {
	Kind    string
	Source  string
	At      time.Time
	Task    string
	Account string
	Data    *Dict
}

func (e Event) ToDict() *Dict {
	return NewDict(
		"schema_version", EventSchemaVersion,
		"kind", e.Kind,
		"source", e.Source,
		"time", isoOrNil(e.At),
		"task", strOrNil(e.Task),
		"account", strOrNil(e.Account),
		"data", e.Data.Copy(),
	)
}

func EventFromDict(d *Dict) (Event, error) {
	var e Event
	kind, err := need(d, "kind")
	if err != nil {
		return e, err
	}
	k, ok := kind.(string)
	if !ok {
		return e, errors.New("kind: not a string")
	}
	source := "barn"
	if v, ok := d.Lookup("source"); ok {
		s, ok := v.(string)
		if !ok {
			return e, errors.New("source: not a string")
		}
		source = s
	}
	// An event logged before schema_version 2 has at, and its data uses the names of then.
	earlier := !d.Has("time") && d.Has("at")
	timeKey := "time"
	if earlier {
		timeKey = "at"
	}
	at, err := need(d, timeKey)
	if err != nil {
		return e, err
	}
	when, err := dt(at)
	if err != nil {
		return e, err
	}
	task, err := optString(d, "task")
	if err != nil {
		return e, err
	}
	account, err := optString(d, "account")
	if err != nil {
		return e, err
	}
	data, err := dictOf(d.Get("data"))
	if err != nil {
		return e, err
	}
	if earlier {
		data = renamed(data, earlierDataNames)
	}
	return Event{k, source, when, task, account, data}, nil
}

// earlierDataNames are the event data keys schema_version 1 used, with today's names.
var earlierDataNames = map[string]string{"folder": "work_dir", "session": "session_id", "previous_session": "previous_session_id",
	"used_pct": "used_percent"}

// renamed is d with each key in names renamed, in d's order.
func renamed(d *Dict, names map[string]string) *Dict {
	out := NewDict()
	for _, item := range d.Items() {
		key := item.Key
		if name, ok := names[PyStr(key)]; ok {
			key = name
		}
		out.Set(key, item.Value)
	}
	return out
}
