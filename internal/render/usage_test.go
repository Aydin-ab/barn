package render

import (
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/accounts"
	"github.com/Aydin-ab/barn/internal/board"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/testutil"
)

// unread is a signed-in account whose usage couldn't be read.
func unread(harness, name string) accounts.AccountView {
	yes := true
	return accounts.AccountView{Account: model.Account{Harness: harness, Name: name}, Probe: model.Probe{Installed: true, SignedIn: &yes}}
}

// account is a signed-in account that reports windows.
func account(harness, name string, windows ...model.UsageWindow) accounts.AccountView {
	v := unread(harness, name)
	v.Usage = &model.Usage{Windows: windows, ReadAt: testutil.FixedNow}
	return v
}

func TestUsageColumns(t *testing.T) {
	testutil.Isolated(t)
	fiveHour := model.UsageWindow{Name: "5-hour", UsedPct: 12, Minutes: 300}
	weekly := model.UsageWindow{Name: "weekly", UsedPct: 30, Minutes: 10080}
	hour := model.UsageWindow{Name: "60-minute", UsedPct: 7, Minutes: 60}
	spend := model.UsageWindow{Name: "spend limit", UsedPct: 2}
	claude := account("claude-code", "work", fiveHour, weekly)
	grok := unread("grok", "work")
	for _, c := range []struct {
		name  string
		views []accounts.AccountView
		want  []string // the headers, then each account's cells
	}{
		{"Claude Code alone", []accounts.AccountView{claude}, []string{"5-hour|Weekly", "12%|30%"}},
		{"a spend limit goes last", []accounts.AccountView{account("codex", "work", spend), claude},
			[]string{"5-hour|Weekly|Spend limit", "-|-|2%", "12%|30%|-"}},
		{"Grok Build alone", []accounts.AccountView{grok}, []string{"Usage", "unknown"}},
		{"an unreadable account in a mix", []accounts.AccountView{claude, account("codex", "work", spend), grok},
			[]string{"5-hour|Weekly|Spend limit", "12%|30%|-", "-|-|2%", "unknown|unknown|unknown"}},
		{"a 60-minute window goes first", []accounts.AccountView{claude, account("codex", "work", weekly, hour)},
			[]string{"60-minute|5-hour|Weekly", "-|12%|30%", "7%|-|30%"}},
		{"usage with no windows in a mix", []accounts.AccountView{claude, account("codex", "work")},
			[]string{"5-hour|Weekly", "12%|30%", "-|-"}},
		{"usage with no windows alone", []accounts.AccountView{account("codex", "work")}, []string{"Usage", "unknown"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			headers, cells := UsageColumns(c.views)
			got := []string{strings.Join(headers, "|")}
			for _, row := range cells {
				got = append(got, strings.Join(row, "|"))
			}
			check(t, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		})
	}
}

func TestBoardUsageColumns(t *testing.T) {
	testutil.Isolated(t)
	accts := func(views ...accounts.AccountView) string {
		_, table, _ := strings.Cut(Board(board.Board{At: testutil.FixedNow, Accounts: views}), "\n\nAccounts\n")
		return table
	}
	grok := unread("grok", "work")
	check(t, accts(grok), "  Account    Signed in  Usage    Limit\n  grok:work  yes        unknown")
	check(t, accts(account("codex", "work", model.UsageWindow{Name: "spend limit", UsedPct: 100}), grok),
		"  Account     Signed in  Spend limit  Limit\n"+
			"  codex:work  yes        100%         at limit\n"+
			"  grok:work   yes        unknown")
}
