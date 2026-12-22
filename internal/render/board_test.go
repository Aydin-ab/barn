package render

import (
	"path/filepath"
	"strings"
	"testing"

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
			model.NewDict("name", "fix-auth", "account", "claude-code:work", "folder", filepath.Join(home, "src", "app"),
				"started_at", now, "since", 7500, "session", "s1"),
			model.NewDict("name", "x", "account", nil, "folder", "/srv/x", "started_at", nil, "since", nil, "session", nil),
		},
		Todo: []*model.Dict{
			model.NewDict("name", "write-post", "priority", "high", "due", model.Date{Year: 2027, Month: 1, Day: 5}, "created", nil, "waiting_on", []string{}),
			model.NewDict("name", "y", "priority", "medium", "due", nil, "created", nil, "waiting_on", []string{"fix-auth", "x"}),
		},
		Done: []*model.Dict{
			model.NewDict("name", "old", "finished_at", iso(t, "2026-12-17T09:30:00+01:00")),
			model.NewDict("name", "est", "finished_at", nil, "finished_estimate", iso(t, "2026-12-18T14:02:00+01:00")),
			model.NewDict("name", "z", "finished_at", nil),
			model.NewDict("name", "older", "finished_at", iso(t, "2026-12-10T09:30:00+01:00")),
		},
		Accounts: []*model.Dict{
			model.NewDict(
				"account", "claude-code:work",
				"signed_in", true,
				"usage", model.NewDict("windows", []any{
					model.NewDict("name", "5-hour", "used_pct", 12.0, "resets_at", "2026-12-19T02:00:00+01:00"),
					model.NewDict("name", "weekly", "used_pct", 100.0, "resets_at", "2026-12-19T11:00:00+01:00"),
				}),
				"at_limit", true,
			),
			model.NewDict("account", "claude-code:second", "signed_in", nil, "usage", nil, "at_limit", false),
		},
	}
	want := strings.TrimRight("In progress\n"+
		"Task      Account           Folder     Since\n"+
		"fix-auth  claude-code:work  ~/src/app  2h 05m\n"+
		"x                           /srv/x\n"+
		"\n"+
		"To do\n"+
		"Task        Priority  Due         Waiting on\n"+
		"write-post  high      2027-01-05\n"+
		"y           medium                fix-auth, x\n"+
		"\n"+
		"Done\n"+
		"Task   Finished\n"+
		"old    Thu 09:30\n"+
		"est    ~Fri 14:02\n"+
		"z      unknown\n"+
		"older  2026-12-10\n"+
		"\n"+
		"Accounts\n"+
		"Account             Signed in  5-hour           Weekly            Limit\n"+
		"claude-code:work    yes        12% · Sat 02:00  100% · Sat 11:00  at limit\n"+
		"claude-code:second  unknown    unknown          unknown\n", "\n")
	check(t, Board(b), want)
}

func TestEmptyBoard(t *testing.T) {
	check(t, Board(board.Board{At: testutil.FixedNow}),
		"In progress\nNothing in progress.\n\n"+
			"To do\nNothing to do.\n\n"+
			"Done\nNothing done yet.\n\n"+
			"Accounts\nNo accounts in config.")
}

func TestHomeItselfIsATilde(t *testing.T) {
	home := testutil.Isolated(t)
	row := model.NewDict("name", "h", "account", "fake:a", "folder", home, "started_at", nil, "since", 60, "session", nil)
	out := Board(board.Board{At: testutil.FixedNow, InProgress: []*model.Dict{row}})
	if !strings.Contains(out, "h     fake:a   ~       1m") {
		t.Fatal(out)
	}
}
