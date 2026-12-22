package render

import (
	"github.com/Aydin-ab/barn/internal/clock"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/testutil"
)

func berlin(t *testing.T) {
	t.Helper()
	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	saved := time.Local
	time.Local = zone
	t.Setenv("TZ", "Europe/Berlin")
	t.Cleanup(func() { time.Local = saved })
}

func iso(t *testing.T, text string) time.Time {
	t.Helper()
	at, err := model.FromIsoFormat(text)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func check(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRender(t *testing.T) {
	check(t, Duration(2*time.Hour+5*time.Minute), "2h 05m")
	check(t, strings.Split(Table([]string{"A", "B"}, [][]string{{"x", "yy"}}), "\n")[1], "x  yy")
}

func TestDuration(t *testing.T) {
	check(t, Duration(45*time.Minute+59*time.Second), "45m")
	check(t, Duration(7500*time.Second), "2h 05m")
	check(t, Duration(76*time.Hour+30*time.Minute), "3d 4h")
}

func TestUsageCell(t *testing.T) {
	berlin(t)
	at := iso(t, "2026-12-19T10:00:00+00:00")
	check(t, UsageCell(&model.UsageWindow{Name: "weekly", UsedPct: 80.6, ResetsAt: at, Status: "allowed"}), "80% · Sat 11:00")
	check(t, UsageCell(&model.UsageWindow{Name: "weekly", UsedPct: 99.6, Status: "allowed"}), "99%")
	check(t, UsageCell(&model.UsageWindow{Name: "weekly", UsedPct: 100, Status: "rejected"}), "100%")
	check(t, UsageCell(&model.UsageWindow{Name: "5-hour", UsedPct: 2.4, Status: "unknown"}), "2%")
	check(t, UsageCell(nil), "unknown")
}

func TestUsageCellWritesADateBeyondAWeek(t *testing.T) {
	berlin(t)
	clock.Set(testutil.FixedNow)
	t.Cleanup(func() { clock.Set(time.Time{}) })
	soon := iso(t, "2026-12-19T10:00:00+00:00")
	later := iso(t, "2027-01-15T09:00:00+00:00")
	check(t, UsageCell(&model.UsageWindow{Name: "weekly", UsedPct: 40, ResetsAt: soon}), "40% · Sat 11:00")
	check(t, UsageCell(&model.UsageWindow{Name: "weekly", UsedPct: 40, ResetsAt: later}), "40% · 2027-01-15")
}

func TestTilde(t *testing.T) {
	home := testutil.Isolated(t)
	tmp := t.TempDir()
	check(t, Tilde(home), "~")
	check(t, Tilde(filepath.Join(home, "Tasks", "a")), "~/Tasks/a")
	check(t, Tilde(home+"/b"), "~/b")
	check(t, Tilde(filepath.Join(tmp, "x")), filepath.Join(tmp, "x"))
}

func TestBoardHelpers(t *testing.T) {
	berlin(t)
	check(t, date(model.Date{Year: 2027, Month: 1, Day: 5}), "2027-01-05")
	check(t, date(nil), "")
	now := testutil.FixedNow
	check(t, finished(iso(t, "2026-12-17T09:30:00+01:00"), time.Time{}, now), "Thu 09:30")
	check(t, finished(time.Time{}, iso(t, "2026-12-18T14:02:00+01:00"), now), "~Fri 14:02")
	check(t, finished(iso(t, "2026-12-11T23:00:01+01:00"), time.Time{}, now), "Fri 23:00")
	check(t, finished(iso(t, "2026-12-11T23:00:00+01:00"), time.Time{}, now), "2026-12-11")
	check(t, finished(time.Time{}, iso(t, "2026-11-30T08:00:00+01:00"), now), "~2026-11-30")
	check(t, finished(time.Time{}, time.Time{}, now), "unknown")
	yes, no := true, false
	check(t, signedIn(&yes)+signedIn(&no)+signedIn(nil), "yesnounknown")
	check(t, section("Done", []string{"Task"}, nil, "Nothing done yet."), "Done\nNothing done yet.")
	check(t, section("Done", []string{"Task", "Finished"}, [][]string{{"z", "—"}}, ""), "Done\nTask  Finished\nz     —")

	account := model.NewDict("usage", model.NewDict("windows", []any{
		model.NewDict("name", "5-hour", "used_pct", 12.0, "resets_at", "2026-12-19T02:00:00+01:00"),
		model.NewDict("name", "weekly", "used_pct", 100.0, "resets_at", "2026-12-19T11:00:00+01:00"),
	}))
	w, err := window(account, "weekly")
	if err != nil {
		t.Fatal(err)
	}
	check(t, UsageCell(w), "100% · Sat 11:00")
	w, err = window(model.NewDict("usage", nil), "weekly")
	if err != nil || w != nil {
		t.Fatalf("window %v, %v", w, err)
	}
}
