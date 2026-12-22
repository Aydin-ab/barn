// Package accounts is each configured account as the dashboard and `barn accounts` show it: probe plus
// usage, cached.
//
// The cache is <cache>/accounts/<harness>-<account>.json, reused for [harness.<h>] usage_every (default 15m),
// so `barn` and `barn status` don't run the harness on every call. A probe that found the harness not
// installed or the account not signed in isn't reused, so signing in shows at once. Adapters read live;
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

const DefaultUsageEvery = "15m"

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

// ToJSON is {"account", "harness", "name", "config_dir", "installed", "signed_in", "version", "detail",
// "usage" (Usage.ToJSON() or nil), "at_limit", "read_at"}.
func (v AccountView) ToJSON() *model.Dict {
	p := v.Probe.ToJSON()
	var usage any
	if v.Usage != nil {
		usage = v.Usage.ToJSON()
	}
	return model.NewDict(
		"account", v.Account.On(),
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
	usageRead bool
	readAt    time.Time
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
	if u := data.Get("usage"); truthy(u) {
		ud, ok := u.(*model.Dict)
		if !ok {
			return nil
		}
		usage, err := model.UsageFromJSON(ud)
		if err != nil {
			return nil
		}
		c.usage = &usage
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

// UsageEvery is the account harness's usage_every in seconds, which the config checked when it loaded, or the
// default.
func UsageEvery(b *app.Barn, account model.Account) float64 {
	seconds, err := config.ParseDuration(b.Config.HarnessSettings(account.Harness)["usage_every"])
	if err != nil {
		seconds, _ = config.ParseDuration(DefaultUsageEvery)
	}
	return seconds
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

// View is the account's probe and, when the adapter declares usage and withUsage is set, its usage.
//
// From the cache when it is younger than usage_every, its probe is reusable and refresh is false; otherwise
// read live and cached.
func View(b *app.Barn, account model.Account, refresh, withUsage bool) (AccountView, error) {
	path := cachePath(b, account)
	c := readCache(path)
	fresh := c != nil && clock.Now().Sub(c.readAt).Seconds() < UsageEvery(b, account)
	if c != nil && fresh && !refresh && reusable(c.probe) {
		if c.usageRead || c.usage != nil || !withUsage || !c.probe.Capabilities["usage"] {
			return AccountView{account, c.probe, c.usage, c.readAt}, nil
		}
	}
	probe, usage, usageRead := live(b, account, withUsage)
	readAt := clock.Now()
	if c != nil && fresh && !withUsage && (c.usageRead || c.usage != nil) {
		usage, usageRead, readAt = c.usage, c.usageRead, c.readAt
	}
	var usageJSON any
	if usage != nil {
		usageJSON = usage.CacheJSON()
	}
	err := writeAtomic(path, model.NewDict(
		"probe", probe.ToJSON(),
		"usage", usageJSON,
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
