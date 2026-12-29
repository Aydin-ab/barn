// Package accounts is each configured account as the dashboard and `barn accounts` show it: probe plus
// usage, cached.
//
// The cache is <cache>/accounts/<harness>-<account>.json, reused for [harness.<h>] usage (default 15m),
// or for 5 minutes near a limit, so `barn` and `barn status` don't run the harness on every call. It also keeps
// the last good read before the current one, which gives each window's pace. A probe that found the harness not
// installed or the account not signed in isn't reused, so signing in shows at once. Adapters read live, and
// caching is Barn's.
package accounts

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/frontmatter"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/model"
)

const DefaultUsageInterval = "15m"

const (
	// nearLimitEvery is how many seconds a read with a window near its limit is reused: the shortest usage interval.
	nearLimitEvery = config.ShortestUsageInterval
	// nearLimitMinutes is how soon a window near its limit would reach it, at its pace.
	nearLimitMinutes = 30
	// nearLimitPct is where a window whose pace can't be told is near its limit.
	nearLimitPct = 90
	// sameReset is how close the reset times of two reads of the same window are.
	sameReset = time.Minute
)

// Warned holds what accounts and watch have already warned about, so each warning shows once.
var Warned = map[string]bool{}

type AccountView struct {
	Account model.Account
	Probe   model.Probe
	Usage   *model.Usage
	ReadAt  time.Time
}

func (v AccountView) AtLimit() bool {
	return v.Usage != nil && v.Usage.AtLimit()
}

// ToJSON is {"id", "harness", "name", "config_dir", "installed", "signed_in", "version", "detail",
// "usage" (Usage.ToJSON() or nil), "at_limit", "read_at"}.
func (v AccountView) ToJSON() *model.Dict {
	p := v.Probe.ToJSON()
	var usage any
	if v.Usage != nil {
		usage = v.Usage.ToJSON()
	}
	return model.NewDict(
		"id", v.Account.On(),
		"harness", v.Account.Harness,
		"name", v.Account.Name,
		"config_dir", v.Account.ConfigDir,
		"installed", v.Probe.Installed,
		"signed_in", p.Get("signed_in"),
		"version", p.Get("version"),
		"detail", v.Probe.Detail,
		"usage", usage,
		"at_limit", v.AtLimit(),
		"read_at", model.IsoFormat(v.ReadAt),
	)
}

func cachePath(b *app.Barn, account model.Account) string {
	return filepath.Join(b.Config.CacheDir, "accounts", account.Harness+"-"+account.Name+".json")
}

func writeAtomic(path string, data *model.Dict) error {
	if err := frontmatter.MkdirPrivate(filepath.Dir(filepath.Dir(path)), filepath.Dir(path)); err != nil {
		return err
	}
	return frontmatter.WriteAtomic(path, []byte(model.DumpsIndent(data, 2)+"\n"))
}

type cached struct {
	probe     model.Probe
	usage     *model.Usage
	previous  *model.Usage // the last good read before usage
	usageRead bool
	readAt    time.Time
}

// lastGood is the newest read that gave usage, or nil.
func (c *cached) lastGood() *model.Usage {
	if c.usage != nil {
		return c.usage
	}
	return c.previous
}

func readCache(path string) *cached {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	data, err := model.LoadsDict(string(text))
	if err != nil {
		return nil
	}
	pd, ok := data.Get("probe").(*model.Dict)
	if !ok {
		return nil
	}
	c := &cached{}
	if c.probe, err = model.ProbeFromJSON(pd); err != nil {
		return nil
	}
	if c.usage, ok = cachedUsage(data.Get("usage")); !ok {
		return nil
	}
	if c.previous, ok = cachedUsage(data.Get("previous")); !ok {
		return nil
	}
	c.usageRead = truthy(data.Get("usage_read"))
	at, ok := data.Get("read_at").(string)
	if !ok {
		return nil
	}
	if c.readAt, err = model.FromIsoFormat(at); err != nil {
		return nil
	}
	return c
}

// cachedUsage is the usage in a cache value, nil for none, and false when it's malformed.
func cachedUsage(v any) (*model.Usage, bool) {
	if !truthy(v) {
		return nil, true
	}
	d, ok := v.(*model.Dict)
	if !ok {
		return nil, false
	}
	usage, err := model.UsageFromJSON(d)
	return &usage, err == nil
}

func cacheJSON(usage *model.Usage) any {
	if usage == nil {
		return nil
	}
	return usage.CacheJSON()
}

func truthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case *model.Dict:
		return v.Len() > 0
	case []any:
		return len(v) > 0
	case int:
		return v != 0
	case float64:
		return v != 0
	}
	return true
}

// UsageInterval is the account harness's usage in seconds, which the config checked when it loaded, or the default.
func UsageInterval(b *app.Barn, account model.Account) float64 {
	seconds, err := config.ParseDuration(b.Config.HarnessSettings(account.Harness)["usage"])
	if err != nil {
		seconds, _ = config.ParseDuration(DefaultUsageInterval)
	}
	return seconds
}

// reusedFor is how many seconds the cached read is reused: the usage interval, or nearLimitEvery when a window is near
// its limit, which is never longer.
func reusedFor(b *app.Barn, account model.Account, c *cached) float64 {
	interval := UsageInterval(b, account)
	if c.usage == nil {
		return interval
	}
	for _, w := range c.usage.Windows {
		if nearLimit(w, c.usage.ReadAt, c.previous) {
			return nearLimitEvery
		}
	}
	return interval
}

// nearLimit is whether the window, read at readAt, would reach its limit within nearLimitMinutes at its pace: the
// faster of its rise since the previous read of it and its average since it started. A window with no length or
// no reset time has no average, so its first read is near at nearLimitPct.
func nearLimit(w model.UsageWindow, readAt time.Time, previous *model.Usage) bool {
	if w.AtLimit() {
		return false
	}
	before := previousWindow(w, previous)
	hasStart := w.Minutes > 0 && !w.ResetsAt.IsZero()
	if before == nil && !hasStart {
		return w.UsedPct >= nearLimitPct
	}
	pace := 0.0
	if before != nil {
		pace = perMinute(w.UsedPct-before.UsedPct, readAt.Sub(previous.ReadAt))
	}
	if hasStart {
		start := w.ResetsAt.Add(-time.Duration(w.Minutes) * time.Minute)
		pace = max(pace, perMinute(w.UsedPct, readAt.Sub(start)))
	}
	return pace > 0 && 100-w.UsedPct <= pace*nearLimitMinutes
}

// previousWindow is the same window in the previous read, or nil: the same name, and a reset time less than
// sameReset away, as a harness can shift it by a few seconds.
func previousWindow(w model.UsageWindow, previous *model.Usage) *model.UsageWindow {
	if previous == nil {
		return nil
	}
	for i, p := range previous.Windows {
		if p.Name == w.Name && p.ResetsAt.Sub(w.ResetsAt).Abs() < sameReset {
			return &previous.Windows[i]
		}
	}
	return nil
}

// perMinute is the pace of a rise over a time, 0 when it didn't rise or no time passed.
func perMinute(rise float64, over time.Duration) float64 {
	if rise <= 0 || over <= 0 {
		return 0
	}
	return rise / over.Minutes()
}

func message(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Message
	}
	return err.Error()
}

func live(b *app.Barn, account model.Account, withUsage bool) (model.Probe, *model.Usage, bool) {
	h, err := b.Harness(account.Harness)
	var probe model.Probe
	if err == nil {
		probe, err = h.Probe(account)
	}
	if err != nil {
		return model.Probe{Detail: message(err)}, nil, false
	}
	if withUsage && probe.Installed && probe.SignedIn != nil && *probe.SignedIn && harness.Can(h, "usage", &probe) {
		usage, err := h.(harness.UsageReader).Usage(account)
		if err != nil {
			reason := err.Error()
			var e *errs.Error
			if errors.As(err, &e) {
				reason = e.Code + " " + e.Message
			}
			key := "usage " + account.On() + "\x00" + reason
			if !Warned[key] {
				Warned[key] = true
				errs.Warn(fmt.Sprintf("%s: reading usage failed: %s", account.On(), reason))
			}
			return probe, nil, true
		}
		return probe, usage, true
	}
	return probe, nil, false
}

// reusable is whether a cached probe may be shown again: not one that says the harness isn't installed or
// the account isn't signed in, which the user may have fixed since.
func reusable(probe model.Probe) bool {
	return probe.Installed && (probe.SignedIn == nil || *probe.SignedIn)
}

// recheckAfter is how long barn watch reuses a probe that found the harness missing or the account signed out.
// The dashboard probes such an account each time, so a fresh sign-in shows there at once.
const recheckAfter = 5 * time.Minute

// Unusable is whether the account's cached probe, younger than recheckAfter, found its harness missing or the
// account signed out, so barn watch can skip the account.
func Unusable(b *app.Barn, account model.Account) bool {
	c := readCache(cachePath(b, account))
	return c != nil && !reusable(c.probe) && clock.Now().Sub(c.readAt) < recheckAfter
}

// View is the account's probe and, when the adapter declares usage and withUsage is set, its usage.
//
// It uses the cache when that is younger than reusedFor, its probe is reusable and refresh is false, else reads live
// and caches.
func View(b *app.Barn, account model.Account, refresh, withUsage bool) (AccountView, error) {
	path := cachePath(b, account)
	c := readCache(path)
	fresh := c != nil && clock.Now().Sub(c.readAt).Seconds() < reusedFor(b, account, c)
	if c != nil && fresh && !refresh && reusable(c.probe) {
		if c.usageRead || c.usage != nil || !withUsage || !c.probe.Capabilities["usage"] {
			return AccountView{account, c.probe, c.usage, c.readAt}, nil
		}
	}
	probe, usage, usageRead := live(b, account, withUsage)
	readAt := clock.Now()
	var previous *model.Usage
	if c != nil {
		previous = c.lastGood()
	}
	if c != nil && fresh && !withUsage && (c.usageRead || c.usage != nil) {
		usage, previous, usageRead, readAt = c.usage, c.previous, c.usageRead, c.readAt
	}
	err := writeAtomic(path, model.NewDict(
		"probe", probe.ToJSON(),
		"usage", cacheJSON(usage),
		"previous", cacheJSON(previous),
		"usage_read", usageRead,
		"read_at", model.IsoFormat(readAt),
	))
	if err != nil {
		return AccountView{}, err
	}
	return AccountView{account, probe, usage, readAt}, nil
}

// Views is View for every configured account, sorted by harness:account.
func Views(b *app.Barn, refresh, withUsage bool) ([]AccountView, error) {
	all := b.Config.AllAccounts()
	out := make([]AccountView, 0, len(all))
	for _, a := range all {
		v, err := View(b, a, refresh, withUsage)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}
