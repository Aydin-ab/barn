// Package watch is barn watch: poll each account's usage and harness events, log them and run their handlers.
//
// Usage comes through the account cache, which the dashboard shares, and each window at its limit is a
// harness.limit.
//
// <state>/watch.json keeps, per account, when it was last polled, and the keys of the events already
// raised: a harness.limit by (account, window, resets_at), any other kind by (account, kind, at). A limit with
// no resets_at also keeps the time it was raised, at, and is dropped a day later. A limit's key with a task says that
// the task's on_limit ran while another's failed.
//
// watch.json is saved after the handlers run, so an interrupted poll raises its events again on the next one:
// at least once, never lost.
//
// One watcher runs at a time, the one that holds the lock on <state>/watch.lock. Ensure starts it in the background,
// with its output in <state>/watch.log.
package watch

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Aydin-ab/barn/internal/accounts"
	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/frontmatter"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/hooks"
	"github.com/Aydin-ab/barn/internal/lifecycle"
	"github.com/Aydin-ab/barn/internal/model"
)

// Limit is the kind of the event raised when an account reaches a usage limit.
const Limit = "harness.limit"

// Reset is the kind of the event raised once the reset time of a limit raised passes.
const Reset = "harness.reset"

// Stopped is the kind of the event raised when the session of a task in progress no longer runs.
const Stopped = "task.stopped"

const failedKind = "barn.handler_failed"

// noResetFor is how long a limit with no resets_at stays raised.
const noResetFor = 24 * time.Hour

// Sleep pauses the loop between polls; tests replace it.
var Sleep = time.Sleep

var switchTask = lifecycle.SwitchAtLimit

type state struct {
	last   *model.Dict
	raised []*model.Dict
}

func (s *state) toDict() *model.Dict {
	raised := make([]any, len(s.raised))
	for i, k := range s.raised {
		raised[i] = k
	}
	return model.NewDict("last", s.last, "raised", raised)
}

func (s *state) has(key *model.Dict) bool {
	for _, k := range s.raised {
		if same(k, key) {
			return true
		}
	}
	return false
}

// same compares two keys, leaving out the time a limit with no resets_at was raised.
func same(a, b *model.Dict) bool {
	if a.Has("window") && b.Has("window") {
		return model.Equal(a.Get("account"), b.Get("account")) && model.Equal(a.Get("window"), b.Get("window")) &&
			model.Equal(a.Get("resets_at"), b.Get("resets_at")) && model.Equal(a.Get("task"), b.Get("task"))
	}
	return model.Equal(a, b)
}

func (s *state) drop(gone func(*model.Dict) bool) {
	kept := []*model.Dict{}
	for _, k := range s.raised {
		if !gone(k) {
			kept = append(kept, k)
		}
	}
	s.raised = kept
}

func statePath(b *app.Barn) string {
	return filepath.Join(b.Config.StateDir, "watch.json")
}

func readState(path string) *state {
	s := &state{last: model.NewDict(), raised: []*model.Dict{}}
	text, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	data, err := model.LoadsDict(string(text))
	if err != nil {
		return s
	}
	if last, ok := data.Get("last").(*model.Dict); ok {
		s.last = last.Copy()
	}
	if raised, ok := data.Get("raised").([]any); ok {
		for _, k := range raised {
			if d, ok := k.(*model.Dict); ok {
				s.raised = append(s.raised, d)
			}
		}
	}
	return s
}

func writeState(path string, s *state) error {
	if err := frontmatter.MkdirPrivate(filepath.Dir(path), filepath.Dir(path)); err != nil {
		return err
	}
	return frontmatter.WriteAtomic(path, []byte(model.DumpsIndent(s.toDict(), 2)+"\n"))
}

func parse(value any) (time.Time, bool) {
	if t, ok := value.(time.Time); ok {
		return t, true
	}
	t, err := model.FromIsoFormat(model.PyStr(value))
	return t, err == nil
}

func key(account string, event model.Event) *model.Dict {
	if event.Kind == Limit {
		resetsAt := event.Data.Get("resets_at")
		if t, ok := resetsAt.(time.Time); ok {
			resetsAt = model.IsoFormat(t)
		}
		return model.NewDict("account", account, "window", event.Data.Get("window"), "resets_at", resetsAt)
	}
	return model.NewDict("account", account, "kind", event.Kind, "at", model.IsoFormat(event.At))
}

func resetPassed(k *model.Dict, now time.Time) bool {
	if !k.Has("window") {
		return false
	}
	if k.Get("resets_at") == nil {
		at, ok := parse(k.Get("at"))
		return ok && !at.Add(noResetFor).After(now)
	}
	resetsAt, ok := parse(k.Get("resets_at"))
	return ok && !resetsAt.After(now)
}

// stamp gives a limit key with no resets_at the time it was raised, so it can expire.
func stamp(k *model.Dict, now time.Time) *model.Dict {
	if k.Has("window") && k.Get("resets_at") == nil && !k.Has("at") {
		k = k.Copy()
		k.Set("at", model.IsoFormat(now))
	}
	return k
}

func olderThan(k *model.Dict, account string, since time.Time) bool {
	if !k.Has("kind") || !model.Equal(k.Get("account"), account) {
		return false
	}
	at, ok := parse(k.Get("at"))
	return ok && !at.After(since)
}

// readsUsage is whether the account's limits come from its usage: usage = "off" stops them at once, even when
// the cache still holds a read.
func readsUsage(b *app.Barn, account model.Account, h harness.Harness, probe *model.Probe) bool {
	return harness.Can(h, "usage", probe) && b.Config.HarnessSettings(account.Harness)["usage"] != "off"
}

// limits is a harness.limit for each window at its limit. A cached read can outlive a window, so one whose
// reset has passed isn't at its limit any more.
func limits(account model.Account, usage *model.Usage, now time.Time) []model.Event {
	if usage == nil {
		return nil
	}
	var events []model.Event
	for _, w := range usage.Windows {
		if !w.AtLimit() || (!w.ResetsAt.IsZero() && !w.ResetsAt.After(now)) {
			continue
		}
		var resetsAt any
		if !w.ResetsAt.IsZero() {
			resetsAt = model.IsoFormat(w.ResetsAt)
		}
		events = append(events, model.Event{
			Kind:    Limit,
			Source:  account.Harness,
			At:      now,
			Account: account.On(),
			Data:    model.NewDict("window", w.Name, "used_percent", w.UsedPct, "resets_at", resetsAt, "status", w.Status),
		})
	}
	return events
}

func isBarnError(err error) bool {
	var e *errs.Error
	return errors.As(err, &e)
}

func seconds(s float64) time.Duration {
	return time.Duration(s * float64(time.Second))
}

// Poll makes one pass over every configured account whose adapter reads usage or raises events, and returns the
// new events. An account is due once per usage_interval, and as soon as the cache has a read newer than its last
// poll, so a limit the dashboard read is raised on the next pass, and an account near a limit is polled at each
// of its more frequent reads.
func Poll(b *app.Barn) ([]model.Event, error) {
	path := statePath(b)
	s := readState(path)
	now := clock.Now()
	for i, k := range s.raised {
		s.raised[i] = stamp(k, now)
	}
	fresh := resets(s, now)
	s.drop(func(k *model.Dict) bool { return resetPassed(k, now) })
	called := false
	probes := map[string]model.Probe{}
	for _, account := range b.Config.AllAccounts() {
		view, err := accounts.View(b, account, false, true)
		if err != nil {
			return nil, err
		}
		probe := view.Probe
		if !probe.Installed || (probe.SignedIn != nil && !*probe.SignedIn) {
			continue
		}
		probes[account.On()] = probe
		h, err := b.Harness(account.Harness)
		if err != nil {
			if isBarnError(err) {
				continue
			}
			return nil, err
		}
		usage, raises := readsUsage(b, account, h, &probe), harness.Can(h, "events", &probe)
		if !usage && !raises {
			continue
		}
		// The time after the read, so the read isn't newer than the poll that made it.
		now := clock.Now()
		interval := seconds(accounts.UsageInterval(b, account))
		last, hasLast := parse(s.last.Get(account.On()))
		if hasLast && now.Sub(last) < interval && !view.ReadAt.After(last) {
			continue
		}
		since := now.Add(-interval)
		if hasLast {
			since = last
		}
		var events []model.Event
		if raises {
			events, err = h.(harness.EventReader).Events(account, since)
			if err != nil {
				var e *errs.Error
				if !errors.As(err, &e) {
					return nil, err
				}
				fmt.Fprintf(errs.Stderr, "barn: warning: %s: %s %s\n", account.On(), e.Code, e.Message)
				continue
			}
		}
		if usage {
			events = append(events, limits(account, view.Usage, now)...)
		}
		called = true
		s.last.Set(account.On(), model.IsoFormat(now))
		s.drop(func(k *model.Dict) bool { return olderThan(k, account.On(), since) })
		for _, event := range events {
			if event.Account == "" {
				event.Account = account.On()
			}
			k := key(account.On(), event)
			if s.has(k) {
				continue
			}
			s.raised = append(s.raised, stamp(k, now))
			fresh = append(fresh, event)
		}
	}
	stops, err := stopped(b, s, probes)
	if err != nil {
		return nil, err
	}
	fresh = append(fresh, stops...)
	for _, event := range fresh {
		b.Hooks.Emit(event)
		if event.Kind != Limit {
			continue
		}
		ok, err := onLimit(b, s, event)
		if err != nil {
			return nil, err
		}
		if !ok {
			k := key(event.Account, event)
			s.drop(func(x *model.Dict) bool { return same(x, k) })
		}
	}
	if _, err := os.Stat(path); called || len(s.raised) > 0 || err == nil {
		if err := writeState(path, s); err != nil {
			return nil, err
		}
	}
	return fresh, nil
}

// resets is a harness.reset for each limit raised whose reset time has passed. A limit with no resets_at gets none, since
// Barn can't tell when it reset.
func resets(s *state, now time.Time) []model.Event {
	events := []model.Event{}
	for _, k := range s.raised {
		if k.Has("task") || k.Get("resets_at") == nil || !resetPassed(k, now) {
			continue
		}
		account := model.PyStr(k.Get("account"))
		source, _, _ := strings.Cut(account, ":")
		events = append(events, model.Event{Kind: Reset, Source: source, At: now, Account: account,
			Data: model.NewDict("window", k.Get("window"), "resets_at", k.Get("resets_at"))})
	}
	return events
}

// stopped is a task.stopped for each task in progress whose session no longer runs, on the accounts whose harness can
// tell. A session counts once it's found stopped on two polls in a row, since a command such as barn finish stops it
// a moment before the task leaves in progress. s keeps the session's key, seen or raised, until the task moves on from
// it or it runs again, so each stop is raised once.
func stopped(b *app.Barn, s *state, probes map[string]model.Probe) ([]model.Event, error) {
	tasks, err := b.Store.List([]model.Status{model.InProgress})
	if err != nil {
		return nil, err
	}
	var order []string
	groups := map[string][]*model.Task{}
	current := map[string]string{}
	for _, task := range tasks {
		ref := task.State.Current()
		if ref == nil {
			continue
		}
		current[task.Name] = ref.ID
		if _, seen := groups[ref.On()]; !seen {
			order = append(order, ref.On())
		}
		groups[ref.On()] = append(groups[ref.On()], task)
	}
	running := map[string]bool{}
	events := []model.Event{}
	for _, on := range order {
		group := groups[on]
		refs := make([]model.SessionRef, len(group))
		for i, task := range group {
			refs[i] = *task.State.Current()
		}
		probe, known := probes[on]
		h, err := b.Harness(refs[0].Harness)
		if !known || err != nil || !harness.Can(h, "status", &probe) {
			continue
		}
		runs, err := h.(harness.StatusReader).Running(refs...)
		if err != nil {
			fmt.Fprintf(errs.Stderr, "barn: warning: %s: can't tell which sessions run: %s\n", on, err)
			continue
		}
		for i, task := range group {
			if runs[i] {
				running[task.Name] = true
				continue
			}
			seen := model.NewDict("kind", Stopped, "task", task.Name, "session", refs[i].ID, "raised", false)
			raised := model.NewDict("kind", Stopped, "task", task.Name, "session", refs[i].ID, "raised", true)
			switch {
			case s.has(raised):
			case s.has(seen):
				s.drop(func(k *model.Dict) bool { return same(k, seen) })
				s.raised = append(s.raised, raised)
				events = append(events, model.Event{Kind: Stopped, Source: "barn", At: clock.Now(), Task: task.Name,
					Account: on, Data: model.NewDict("path", task.Path, "session_id", refs[i].ID)})
			default:
				s.raised = append(s.raised, seen)
			}
		}
	}
	s.drop(func(k *model.Dict) bool {
		if !model.Equal(k.Get("kind"), Stopped) {
			return false
		}
		name := model.PyStr(k.Get("task"))
		return current[name] != model.PyStr(k.Get("session")) || running[name]
	})
	return events, nil
}

// onLimit runs the on_limit step of each task in progress on the limited account, with the task's own recipes; false
// when one failed. The limit is then raised again, so until none fails, s keeps the tasks whose step ran, which don't
// run it twice.
func onLimit(b *app.Barn, s *state, event model.Event) (bool, error) {
	tasks, err := b.Store.List([]model.Status{model.InProgress})
	if err != nil {
		return false, err
	}
	ok := true
	for _, task := range tasks {
		if task.State.On != event.Account {
			continue
		}
		done := key(event.Account, event)
		done.Set("task", task.Name)
		if s.has(done) {
			continue
		}
		handlers, err := b.Hooks.Handlers("on_limit", task.Name)
		if err != nil {
			errs.Warn(fmt.Sprintf("on_limit: can't tell what %s runs: %s", task.Name, err))
			ok = false
			continue
		}
		if len(handlers) == 0 {
			continue
		}
		if handler, err := runOnLimit(b, task, event, handlers); err != nil {
			failed(b, event, task.Name, handler, err)
			ok = false
			continue
		}
		s.raised = append(s.raised, stamp(done, clock.Now()))
	}
	if ok {
		k := key(event.Account, event)
		s.drop(func(x *model.Dict) bool {
			k.Set("task", x.Get("task"))
			return x.Has("task") && same(x, k)
		})
	}
	return ok, nil
}

// runOnLimit runs task's on_limit from the latest of handlers, going on to the one before while a shell handler prints
// nothing. A switch or a prompt is always the last. With an error, it gives the handler that failed.
func runOnLimit(b *app.Barn, task *model.Task, limit model.Event, handlers []hooks.Handler) (hooks.Handler, error) {
	data := limit.Data.Copy()
	data.Set("path", task.Path)
	event := model.Event{Kind: "step.on_limit", Source: "barn", At: clock.Now(), Task: task.Name, Account: limit.Account, Data: data}
	session := ""
	if ref := task.State.Current(); ref != nil {
		session = ref.ID
	}
	for i := len(handlers) - 1; i >= 0; i-- {
		handler := handlers[i]
		if handler.Spec.Kind == "switch_to" {
			if handler.Spec.Value == limit.Account {
				return handler, nil
			}
			_, err := switchTask(b, task.Name, handler.Spec.Value, false, nil)
			return handler, err
		}
		answer, err := b.Hooks.RunLayer("on_limit", handler, event, session)
		if err != nil || answer != "" || handler.Spec.Kind == "prompt" {
			return handler, err
		}
	}
	return hooks.Handler{}, nil
}

func failed(b *app.Barn, event model.Event, task string, handler hooks.Handler, err error) {
	if handler.Spec.Kind == "switch_to" {
		errs.Warn(fmt.Sprintf("on_limit: switching %s to %s failed: %s", task, handler.Spec.Value, err))
	} else {
		errs.Warn(fmt.Sprintf("%s failed: %s", handler.Where, hooks.FailureReason(err)))
	}
	b.Hooks.Emit(model.Event{
		Kind:    failedKind,
		Source:  "barn",
		At:      clock.Now(),
		Task:    task,
		Account: event.Account,
		Data:    hooks.FailureData(handler.Where, "step", "on_limit", err),
	})
}

func number(v any) (float64, bool) {
	switch v := v.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

func truthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case string:
		return v != ""
	case bool:
		return v
	case float64:
		return v != 0
	case int:
		return v != 0
	case int64:
		return v != 0
	case []any:
		return len(v) > 0
	case *model.Dict:
		return v.Len() > 0
	}
	return true
}

// Line is one human line for an event: a limit's window, use and reset, or the event's data as k=v.
func Line(event model.Event) string {
	at := event.At.Local().Format("15:04")
	who := event.Account
	if who == "" {
		who = event.Task
	}
	if who == "" {
		who = "-"
	}
	data := event.Data
	if data == nil {
		data = model.NewDict()
	}
	var resetsAt time.Time
	hasReset := false
	if truthy(data.Get("resets_at")) {
		resetsAt, hasReset = parse(data.Get("resets_at"))
	}
	used, isNumber := number(data.Get("used_percent"))
	if event.Kind == Limit && truthy(data.Get("window")) && isNumber && hasReset {
		return fmt.Sprintf("%s %s %s %s %.0f%%, resets %s", at, event.Kind, who, model.PyStr(data.Get("window")), math.Floor(used),
			resetsAt.Local().Format("Mon 15:04"))
	}
	pairs := make([]string, 0, data.Len())
	for _, it := range data.Items() {
		pairs = append(pairs, model.PyStr(it.Key)+"="+model.PyStr(it.Value))
	}
	line := fmt.Sprintf("%s %s %s", at, event.Kind, who)
	if len(pairs) > 0 {
		line += " " + strings.Join(pairs, " ")
	}
	return line
}

// Loop polls, shows each new event, and sleeps every seconds (0: the config's watch.interval) between polls;
// with once, it polls once. After a poll it returns when lock was lost, or, for a watcher that
// Barn started in the background, when no task in progress needs it.
func Loop(b *app.Barn, once bool, interval float64, show func(model.Event), lock *Lock) error {
	pause := interval
	if interval == 0 {
		pause = b.Config.WatchInterval
	}
	for {
		found, err := Poll(b)
		if err != nil {
			return err
		}
		for _, event := range found {
			show(event)
		}
		if once || lock.lost() {
			return nil
		}
		if lock != nil && lock.background {
			if need, err := Needs(b); err != nil || need == "" {
				return err
			}
		}
		Sleep(seconds(pause))
	}
}

// Watch is Loop that prints each event's Line to out.
func Watch(b *app.Barn, once bool, interval float64, out io.Writer) error {
	return Loop(b, once, interval, func(e model.Event) { fmt.Fprintln(out, Line(e)) }, nil)
}
