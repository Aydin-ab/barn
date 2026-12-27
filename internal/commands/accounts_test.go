package commands_test

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/accounts"
	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/commands"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

var (
	reset5h   = time.Date(2026, 12, 19, 2, 0, 0, 0, time.FixedZone("", 3600))
	resetWeek = time.Date(2026, 12, 19, 11, 0, 0, 0, time.FixedZone("", 3600))
)

func accountsBarn(t *testing.T) *app.Barn {
	t.Helper()
	return overviewBarn(t, func(tmp string) string {
		return "[accounts.fake]\nwork = \"" + filepath.Join(tmp, "w") + "\"\nsecond = \"" + filepath.Join(tmp, "s") + "\"\n" +
			"[harness.fake]\nsigned_out = [\"second\"]\n"
	})
}

func writeUsage(t *testing.T, b *app.Barn, account string, weeklyPct float64, weeklyStatus string) model.Usage {
	t.Helper()
	usage := model.Usage{Windows: []model.UsageWindow{
		{Name: "5-hour", UsedPct: 2.4, ResetsAt: reset5h, Status: "allowed"},
		{Name: "weekly", UsedPct: weeklyPct, ResetsAt: resetWeek, Status: weeklyStatus},
	}, ReadAt: clock.Now()}
	write(t, filepath.Join(fakeFolder(t, b), "usage-"+account+".json"), model.Dumps(usage.CacheJSON()))
	return usage
}

func cell(pct string, at time.Time) string {
	return pct + " · " + at.In(time.Local).Format("Mon 15:04")
}

func cells(line string) []string {
	out := []string{}
	for _, c := range strings.Split(line, "  ") {
		if c = strings.TrimSpace(c); c != "" {
			out = append(out, c)
		}
	}
	return out
}

func TestAccountsTable(t *testing.T) {
	b := accountsBarn(t)
	writeUsage(t, b, "work", 81, "allowed_warning")
	code, out, _ := barn(t, "accounts")
	got := lines(out)
	if code != 0 || !reflect.DeepEqual(strings.Fields(got[0]), []string{"Account", "Installed", "Signed", "in", "5-hour", "Weekly", "Note"}) {
		t.Fatalf("got %d %q", code, out)
	}
	if strings.Split(got[1], "  ")[0] != "fake:second" || !reflect.DeepEqual(cells(got[1]), []string{"fake:second", "fake", "no", "unknown", "unknown", "not signed in"}) {
		t.Errorf("second: %q", got[1])
	}
	if want := []string{"fake:work", "fake", "yes", cell("2%", reset5h), cell("81%", resetWeek)}; !reflect.DeepEqual(cells(got[2]), want) {
		t.Errorf("work: %q", got[2])
	}
}

// The columns are ordered by window length on a live read and on the cached one after it, in both tables,
// and --json doesn't show the length.
func TestUsageColumnsFollowTheWindows(t *testing.T) {
	b := accountsBarn(t)
	usage := model.Usage{Windows: []model.UsageWindow{
		{Name: "spend limit", UsedPct: 2, Status: "allowed"},
		{Name: "5-hour", UsedPct: 12, Status: "allowed", Minutes: 300},
		{Name: "60-minute", UsedPct: 7, Status: "allowed", Minutes: 60},
	}, ReadAt: clock.Now()}
	write(t, filepath.Join(fakeFolder(t, b), "usage-work.json"), model.Dumps(usage.CacheJSON()))
	for _, read := range []string{"live", "cached"} {
		_, out, _ := barn(t, "accounts")
		got := lines(out)
		if want := []string{"Account", "Installed", "Signed in", "60-minute", "5-hour", "Spend limit", "Note"}; !reflect.DeepEqual(cells(got[0]), want) {
			t.Errorf("%s: header %q", read, got[0])
		}
		if want := []string{"fake:second", "fake", "no", "unknown", "unknown", "unknown", "not signed in"}; !reflect.DeepEqual(cells(got[1]), want) {
			t.Errorf("%s: second %q", read, got[1])
		}
		if want := []string{"fake:work", "fake", "yes", "7%", "12%", "2%"}; !reflect.DeepEqual(cells(got[2]), want) {
			t.Errorf("%s: work %q", read, got[2])
		}
	}
	_, out, _ := barn(t, "status")
	if got := lines(out); !reflect.DeepEqual(cells(got[len(got)-3]), []string{"Account", "Signed in", "60-minute", "5-hour", "Spend limit", "Limit"}) {
		t.Errorf("status: %q", out)
	}
	for _, command := range []string{"accounts", "status"} {
		_, data := runJSON(t, command)
		if got := model.Dumps(dig(data, "accounts", 1, "usage")); got != model.Dumps(usage.ToJSON()) {
			t.Errorf("%s --json: %s", command, got)
		}
	}
}

func TestAccountsAtLimitAndRefresh(t *testing.T) {
	b := accountsBarn(t)
	writeUsage(t, b, "work", 81, "allowed_warning")
	_, first, _ := barn(t, "accounts")
	writeUsage(t, b, "work", 60, "rejected")
	_, second, _ := barn(t, "accounts")
	if strings.Contains(first+second, "at limit") {
		t.Errorf("cached: %q %q", first, second)
	}
	_, out, _ := barn(t, "accounts", "--refresh")
	work := lines(out)[2]
	if !strings.Contains(work, cell("60%", resetWeek)) || !strings.HasSuffix(work, "at limit") {
		t.Errorf("refresh: %q", work)
	}
}

// The config refuses [accounts.<h>] for a harness Barn doesn't have, so the account is added in memory.
func TestAccountsUnknownSignedIn(t *testing.T) {
	b := overviewBarn(t, func(string) string { return "" })
	named := &model.Dict{}
	named.Set("work", model.Account{Harness: "nope", Name: "work", ConfigDir: filepath.Join(t.TempDir(), "n")})
	b.Config.Accounts.Set("nope", named)
	_, out, _ := barn(t, "accounts")
	if got := cells(lines(out)[1]); !reflect.DeepEqual(got, []string{"nope:work", "unknown", "unknown", "unknown", "not installed"}) || strings.Contains(out, "?") {
		t.Errorf("got %q", out)
	}
	_, out, _ = barn(t, "status")
	if !strings.HasSuffix(out, "\n  nope:work  unknown    unknown\n") || strings.Contains(out, "?") {
		t.Errorf("status: %q", out)
	}
}

func TestAccountsNotInstalled(t *testing.T) {
	overviewBarn(t, func(tmp string) string {
		return "[accounts.fake]\nwork = \"" + filepath.Join(tmp, "w") + "\"\n[harness.fake]\ninstalled = false\n"
	})
	_, out, _ := barn(t, "accounts")
	if got := cells(lines(out)[1]); !reflect.DeepEqual(got[:3], []string{"fake:work", "no", "yes"}) {
		t.Errorf("got %q", out)
	}
	_, data := runJSON(t, "accounts")
	if v, ok := dig(data, "accounts", 0).(*model.Dict).Get("installed").(bool); !ok || v {
		t.Errorf("json: %s", model.Dumps(data))
	}
}

func TestAccountsNoteSaysWhyAnAccountIsntUsable(t *testing.T) {
	overviewBarn(t, func(tmp string) string {
		return "[accounts.fake]\nwork = \"" + filepath.Join(tmp, "w") + "\"\n[harness.fake]\ninstalled = false\n"
	})
	_, out, _ := barn(t, "accounts")
	if got := lines(out); !strings.HasSuffix(got[0], "  Note") || !strings.HasSuffix(got[1], "  not installed") {
		t.Errorf("got %q", out)
	}
	yes, no := true, false
	for probe, want := range map[*model.Probe]string{
		{Installed: true, SignedIn: &yes, Detail: "my-org"}:    "",
		{Installed: false, Detail: "not installed"}:            "not installed",
		{Installed: true, SignedIn: &no, Detail: "signed out"}: "not signed in",
		{Installed: true}:                "can't tell if signed in",
		{Detail: "claude isn't on PATH"}: "not installed",
	} {
		if got := commands.Label(*probe); got != want {
			t.Errorf("%+v: got %q, want %q", *probe, got, want)
		}
	}
}

// A harness whose program isn't on PATH reads "not installed" in the table, and doctor and --json say why in plain
// words.
func TestAccountsWithAHarnessMissingFromPath(t *testing.T) {
	testutil.Isolated(t)
	t.Setenv("PATH", t.TempDir())
	tmp := t.TempDir()
	path := filepath.Join(tmp, "config.toml")
	write(t, path, "tasks_dir = \""+filepath.Join(tmp, "Tasks")+"\"\n[accounts.claude-code]\nwork = \""+filepath.Join(tmp, "c")+
		"\"\n[accounts.codex]\nwork = \""+filepath.Join(tmp, "x")+"\"\n")
	cfg, err := config.LoadConfig(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	commands.SetLoad(t, app.FromConfig(cfg, run.SubprocessRunner{}))
	_, out, _ := barn(t, "accounts")
	got := lines(out)
	if len(got) != 3 || !strings.HasSuffix(got[1], "  not installed") || !strings.HasSuffix(got[2], "  not installed") || strings.Contains(out, "Errno") {
		t.Errorf("got %q", out)
	}
	_, data := runJSON(t, "accounts")
	for i, program := range []string{"claude", "codex"} {
		want := program + " isn't on PATH"
		if detail := dig(data, "accounts", i, "detail"); detail != want {
			t.Errorf("%s: detail %v, want %q", program, detail, want)
		}
	}
	_, out, _ = barn(t, "doctor")
	if !strings.Contains(out, "account claude-code:work: not installed: claude isn't on PATH\n") {
		t.Errorf("doctor said %q", out)
	}
}

func TestAccountsNoAccounts(t *testing.T) {
	overviewBarn(t, func(string) string { return "" })
	if code, out, _ := barn(t, "accounts"); code != 0 || out != "No accounts in config.\n" {
		t.Errorf("got %d %q", code, out)
	}
}

func TestAccountsJSON(t *testing.T) {
	b := accountsBarn(t)
	usage := writeUsage(t, b, "work", 100, "allowed_warning")
	code, data := runJSON(t, "accounts")
	if code != 0 || dig(data, "accounts", 0, "id") != "fake:second" || dig(data, "accounts", 1, "id") != "fake:work" {
		t.Fatalf("got %d %s", code, model.Dumps(data))
	}
	if len(data.Get("accounts").([]any)) != 2 {
		t.Errorf("accounts: %s", model.Dumps(data))
	}
	work := dig(data, "accounts", 1).(*model.Dict)
	if model.Dumps(work.Get("usage")) != model.Dumps(usage.ToJSON()) || work.Get("at_limit") != true || work.Get("signed_in") != true {
		t.Errorf("work: %s", model.Dumps(work))
	}
	second := dig(data, "accounts", 0).(*model.Dict)
	if second.Get("usage") != nil || second.Get("signed_in") != false {
		t.Errorf("second: %s", model.Dumps(second))
	}
}

func TestAccountsStaleCacheAfterUsageInterval(t *testing.T) {
	b := accountsBarn(t)
	writeUsage(t, b, "work", 81, "allowed_warning")
	barn(t, "accounts")
	writeUsage(t, b, "work", 90, "allowed_warning")
	clock.Set(clock.Now().Add(16 * time.Minute))
	if _, out, _ := barn(t, "accounts"); !strings.Contains(out, cell("90%", resetWeek)) {
		t.Errorf("got %q", out)
	}
}

func TestAccountsInstalledCell(t *testing.T) {
	yes := true
	for want, probe := range map[string]model.Probe{
		"2.1.352": {Installed: true, Version: "2.1.352", SignedIn: &yes},
		"unknown": {Installed: true, SignedIn: &yes},
		"no":      {Installed: false, SignedIn: &yes},
	} {
		if got := commands.Installed(accounts.AccountView{Probe: probe}); got != want {
			t.Errorf("%+v: got %q, want %q", probe, got, want)
		}
	}
	if got := commands.Installed(accounts.AccountView{Probe: model.Probe{Detail: "boom"}}); got != "unknown" {
		t.Errorf("failed probe: got %q", got)
	}
}
