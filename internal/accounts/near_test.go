package accounts

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/model"
)

const (
	fiveHours = 300
	week      = 10080
)

// win is a window of the given length, read at fixedNow, that started this long before.
func win(pct float64, minutes int, started time.Duration) model.UsageWindow {
	return model.UsageWindow{Name: "w", UsedPct: pct, Status: "allowed", Minutes: minutes,
		ResetsAt: fixedNow.Add(time.Duration(minutes)*time.Minute - started)}
}

func TestNearLimit(t *testing.T) {
	before := func(w model.UsageWindow, pct float64) *model.UsageWindow {
		w.UsedPct = pct
		return &w
	}
	fiveHour, weekly := win(75, fiveHours, 2*time.Hour), win(95, week, 6*24*time.Hour)
	late := win(95, fiveHours, 4*time.Hour)
	reset := before(late, 94)
	reset.ResetsAt = late.ResetsAt.Add(-5 * time.Hour)
	other := before(late, 95)
	other.Name = "other"
	rejected := win(80, fiveHours, time.Hour)
	rejected.Status = "rejected"
	noReset := func(pct float64) model.UsageWindow {
		return model.UsageWindow{Name: "w", UsedPct: pct, Status: "allowed", Minutes: fiveHours}
	}
	noLength := win(90, 0, -48*time.Hour)

	for name, c := range map[string]struct {
		window   model.UsageWindow
		previous *model.UsageWindow // read 15 minutes before
		want     bool
	}{
		"5-hour, 60% to 75%":                   {fiveHour, before(fiveHour, 60), true},
		"weekly, 94% to 95%":                   {weekly, before(weekly, 94), false},
		"exactly 30 minutes left":              {win(70, fiveHours, 2*time.Hour), before(win(70, fiveHours, 2*time.Hour), 55), true},
		"no rise":                              {late, before(late, 95), false},
		"a fall":                               {late, before(late, 96), false},
		"first read, 5-hour at 95%":            {late, nil, true},
		"first read, weekly at 95%":            {weekly, nil, false},
		"first read at 0%":                     {win(0, fiveHours, time.Hour), nil, false},
		"at 100%":                              {win(100, fiveHours, 4*time.Hour), before(win(100, fiveHours, 4*time.Hour), 80), false},
		"rejected":                             {rejected, before(rejected, 10), false},
		"previous from before a reset":         {late, reset, true},
		"previous of another window":           {late, other, true},
		"no resets_at, 89.9%":                  {noReset(89.9), nil, false},
		"no resets_at, 90%":                    {noReset(90), nil, true},
		"no resets_at, 100%":                   {noReset(100), nil, false},
		"no length, 90%":                       {noLength, nil, true},
		"low after a reset, high previous one": {win(2, fiveHours, 10*time.Minute), reset, false},
	} {
		t.Run(name, func(t *testing.T) {
			var previous *model.Usage
			if c.previous != nil {
				previous = &model.Usage{Windows: []model.UsageWindow{*c.previous}, ReadAt: fixedNow.Add(-15 * time.Minute)}
			}
			if got := nearLimit(c.window, fixedNow, previous); got != c.want {
				t.Fatalf("near %v, want %v", got, c.want)
			}
		})
	}
}

// report is what the fake harness answers from now on, read at the current time.
func report(t *testing.T, b *app.Barn, windows ...model.UsageWindow) {
	t.Helper()
	folder := fakeDir(t, b)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	usage := model.Usage{Windows: windows, ReadAt: clock.Now()}
	if err := os.WriteFile(filepath.Join(folder, "usage-work.json"), []byte(model.Dumps(usage.CacheJSON())), 0o644); err != nil {
		t.Fatal(err)
	}
}

// nextRead is how long after the read in the cache View reads again, to the second.
func nextRead(t *testing.T, b *app.Barn) time.Duration {
	t.Helper()
	at := view(t, b, "fake:work", false, true).ReadAt
	for _, d := range []time.Duration{time.Minute, 2 * time.Minute, 15 * time.Minute} {
		clock.Set(at.Add(d - time.Second))
		if !view(t, b, "fake:work", false, true).ReadAt.Equal(at) {
			t.Fatalf("read again before %v", d)
		}
		clock.Set(at.Add(d))
		if !view(t, b, "fake:work", false, true).ReadAt.Equal(at) {
			return d
		}
	}
	t.Fatal("not read again after 15 minutes")
	return 0
}

func TestAReadNearALimitIsReusedForTwoMinutes(t *testing.T) {
	fiveHour, weekly := win(60, fiveHours, 2*time.Hour), win(94, week, 6*24*time.Hour)
	for name, c := range map[string]struct {
		extra         string
		first, second model.UsageWindow
		want          time.Duration
	}{
		"5-hour":           {"", fiveHour, win(75, fiveHours, 2*time.Hour), 2 * time.Minute},
		"weekly":           {"", weekly, win(95, week, 6*24*time.Hour), 15 * time.Minute},
		"usage_every = 1m": {"[harness.fake]\nusage_every = \"1m\"\n", fiveHour, win(75, fiveHours, 2*time.Hour), time.Minute},
	} {
		t.Run(name, func(t *testing.T) {
			b, _ := makeBarn(t, c.extra)
			report(t, b, c.first)
			view(t, b, "fake:work", false, true)
			clock.Set(fixedNow.Add(15 * time.Minute))
			report(t, b, c.second)
			if got := nextRead(t, b); got != c.want {
				t.Fatalf("read again after %v, want %v", got, c.want)
			}
		})
	}
}

func TestTheCacheKeepsThePreviousGoodRead(t *testing.T) {
	b, _ := makeBarn(t, "")
	captureStderr(t)
	previousPct := func() any {
		t.Helper()
		d, ok := readJSON(t, cacheFile(b, "work")).Get("previous").(*model.Dict)
		if !ok {
			return nil
		}
		w := d.Get("windows").([]any)[0].(*model.Dict)
		if w.Get("minutes") != week {
			t.Fatalf("no length in %s", model.Dumps(w))
		}
		return w.Get("used_pct")
	}
	step := func(pct float64, failing, refresh, withUsage bool, want any) {
		t.Helper()
		report(t, b, win(pct, week, 24*time.Hour))
		if failing {
			if err := os.WriteFile(filepath.Join(fakeDir(t, b), "usage-work.json"), []byte("{nope"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		v := view(t, b, "fake:work", refresh, withUsage)
		if got := previousPct(); got != want {
			t.Fatalf("previous %v, want %v", got, want)
		}
		if v.ToJSON().Has("previous") {
			t.Fatal("--json shows the previous read")
		}
		clock.Set(clock.Now().Add(time.Minute))
	}
	step(10, false, true, true, nil)
	step(11, false, true, true, 10.0)
	step(12, false, true, false, 10.0) // a probe alone keeps both reads
	step(12, true, true, true, 11.0)
	step(12, true, true, true, 11.0)
	step(13, false, true, true, 11.0)
	clock.Set(clock.Now().Add(time.Hour))
	step(14, false, false, false, 13.0) // a probe alone, once the read is stale
}
