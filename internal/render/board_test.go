package render

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/accounts"
	"github.com/Aydin-ab/barn/internal/board"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/testutil"
)

func TestBoardText(t *testing.T) {
	home := testutil.Isolated(t)
	berlin(t)
	now := testutil.FixedNow
	b := board.Board{
		At: now,
		InProgress: []*model.Dict{
			model.NewDict("name", "fix-auth", "account", "claude-code:work", "work_dir", filepath.Join(home, "src", "app"),
				"started_at", now, "elapsed_seconds", 7500, "session_id", "s1"),
			model.NewDict("name", "x", "account", nil, "work_dir", "/srv/x", "started_at", nil, "elapsed_seconds", nil, "session_id", nil),
		},
		Todo: []*model.Dict{
			model.NewDict("name", "write-post", "created", model.Date{Year: 2026, Month: 12, Day: 1}),
			model.NewDict("name", "y", "created", nil),
		},
		Done: []*model.Dict{
			model.NewDict("name", "old", "finished_at", iso(t, "2026-12-17T09:30:00+01:00")),
			model.NewDict("name", "est", "finished_at", nil, "modified_at", iso(t, "2026-12-18T14:02:00+01:00")),
			model.NewDict("name", "z", "finished_at", nil),
			model.NewDict("name", "older", "finished_at", iso(t, "2026-12-10T09:30:00+01:00")),
		},
		Accounts: []accounts.AccountView{
			account("claude-code", "work",
				model.UsageWindow{Name: "5-hour", UsedPct: 12, ResetsAt: iso(t, "2026-12-19T02:00:00+01:00"), Minutes: 300},
				model.UsageWindow{Name: "weekly", UsedPct: 100, ResetsAt: iso(t, "2026-12-19T11:00:00+01:00"), Minutes: 10080}),
			{Account: model.Account{Harness: "claude-code", Name: "second"}},
		},
	}
	want := strings.TrimRight("In progress\n"+
		"  Task      Account           Folder     Since\n"+
		"  fix-auth  claude-code:work  ~/src/app  2h 05m\n"+
		"  x                           /srv/x\n"+
		"\n"+
		"To do\n"+
		"  Task\n"+
		"  write-post\n"+
		"  y\n"+
		"\n"+
		"Done\n"+
		"  Task   Finished\n"+
		"  old    Thu 09:30\n"+
		"  est    ~Fri 14:02\n"+
		"  z      unknown\n"+
		"  older  2026-12-10\n"+
		"\n"+
		"Accounts\n"+
		"  Account             Signed in  5-hour           Weekly            Limit\n"+
		"  claude-code:work    yes        12% · Sat 02:00  100% · Sat 11:00  at limit\n"+
		"  claude-code:second  unknown    unknown          unknown\n", "\n")
	check(t, Board(b), want)
}

func TestEmptyBoard(t *testing.T) {
	check(t, Board(board.Board{At: testutil.FixedNow}),
		"In progress\n  Nothing in progress.\n\n"+
			"To do\n  Nothing to do.\n\n"+
			"Done\n  Nothing done yet.\n\n"+
			"Accounts\n  No accounts in config.")
}

func TestHomeItselfIsATilde(t *testing.T) {
	home := testutil.Isolated(t)
	row := model.NewDict("name", "h", "account", "fake:a", "work_dir", home, "started_at", nil, "elapsed_seconds", 60, "session_id", nil)
	out := Board(board.Board{At: testutil.FixedNow, InProgress: []*model.Dict{row}})
	if !strings.Contains(out, "h     fake:a   ~       1m") {
		t.Fatal(out)
	}
}

// A task whose session stopped says so after its name. One that runs, or whose harness can't tell, doesn't.
func TestAStoppedSessionIsMarked(t *testing.T) {
	testutil.Isolated(t)
	row := func(name string, running any) *model.Dict {
		return model.NewDict("name", name, "account", "fake:work", "work_dir", "/w", "started_at", nil, "elapsed_seconds", nil, "session_id", "s", "running", running)
	}
	out := Board(board.Board{At: testutil.FixedNow, InProgress: []*model.Dict{row("a", false), row("b", true), row("c", nil)}})
	if !strings.Contains(out, "\n  a (stopped)  fake:work") || strings.Count(out, "(stopped)") != 1 {
		t.Errorf("got:\n%s", out)
	}
}
