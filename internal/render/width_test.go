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

func wideBoard(home string) board.Board {
	return board.Board{
		At: testutil.FixedNow,
		InProgress: []*model.Dict{
			model.NewDict("name", "fix-the-login-redirect-loop", "account", "claude-code:work",
				"folder", filepath.Join(home, "Coding", "some", "deeply", "nested", "barn", "feature1"), "since", 7500),
		},
		Todo: []*model.Dict{
			model.NewDict("name", "write-the-quarterly-planning-post", "priority", "medium", "due", model.Date{Year: 2027, Month: 1, Day: 5},
				"waiting_on", []string{"fix-the-login-redirect-loop", "review-the-onboarding-guide"}),
		},
	}
}

func widest(text string) int {
	n := 0
	for _, line := range strings.Split(text, "\n") {
		n = max(n, columns(line))
	}
	return n
}

// At 80 columns the folder loses its start and Waiting on its end; Task, On, Since and the headers stay whole.
func TestBoardFitsEighty(t *testing.T) {
	home := testutil.Isolated(t)
	got := FitBoard(wideBoard(home), 80, false)
	want := "In progress\n" +
		"  Task                         Account           Folder                   Since\n" +
		"  fix-the-login-redirect-loop  claude-code:work  …y/nested/barn/feature1  2h 05m\n" +
		"\n" +
		"To do\n" +
		"  Task                               Priority  Due         Waiting on\n" +
		"  write-the-quarterly-planning-post  medium    2027-01-05  fix-the-login-redire…\n" +
		"\n" +
		"Done\n  Nothing done yet.\n\nAccounts\n  No accounts in config."
	check(t, got, want)
	if widest(got) != 80 {
		t.Fatalf("widest line %d", widest(got))
	}
}

// At 40 columns Folder and Waiting on reach their least (8 characters, or the header's width); Task is
// never cut, so the tables still don't fit and wrap as before.
func TestBoardAtFortyCutsToTheLeast(t *testing.T) {
	home := testutil.Isolated(t)
	want := "In progress\n" +
		"  Task                         Account           Folder    Since\n" +
		"  fix-the-login-redirect-loop  claude-code:work  …eature1  2h 05m\n" +
		"\n" +
		"To do\n" +
		"  Task                               Priority  Due         Waiting on\n" +
		"  write-the-quarterly-planning-post  medium    2027-01-05  fix-the-l…\n" +
		"\n" +
		"Done\n  Nothing done yet.\n\nAccounts\n  No accounts in config."
	check(t, FitBoard(wideBoard(home), 40, false), want)
}

// A table that already fits isn't cut, and Folder goes first: here cutting it is enough.
func TestBoardCutsOnlyWhatItMust(t *testing.T) {
	home := testutil.Isolated(t)
	b := wideBoard(home)
	wide := FitBoard(b, 0, false)
	if !strings.Contains(wide, "~/Coding/some/deeply/nested/barn/feature1") || strings.Contains(wide, "…") {
		t.Fatalf("width 0 cut:\n%s", wide)
	}
	check(t, FitBoard(b, widest(wide), false), wide)
	b.Todo = nil
	got := FitBoard(b, 81, false)
	if !strings.Contains(got, "fix-the-login-redirect-loop  claude-code:work  …ly/nested/barn/feature1  2h 05m") {
		t.Fatalf("got\n%s", got)
	}
}

// Done and Accounts have no column to cut.
func TestDoneAndAccounts(t *testing.T) {
	berlin(t)
	b := board.Board{
		At:       testutil.FixedNow,
		Done:     []*model.Dict{model.NewDict("name", "a-very-long-finished-task-name", "finished_at", iso(t, "2026-12-17T09:30:00+01:00"))},
		Accounts: []accounts.AccountView{unread("claude-code", "a-very-long-account-name")},
	}
	got := FitBoard(b, 30, false)
	if !strings.Contains(got, "a-very-long-finished-task-name  Thu 09:30") || !strings.Contains(got, "claude-code:a-very-long-account-name  yes") {
		t.Fatalf("got\n%s", got)
	}
}

func TestCut(t *testing.T) {
	check(t, cut("~/Coding/barn/feature1", 15, true), "…/barn/feature1")
	check(t, cut("fix-the-login-redirect", 15, false), "fix-the-login-…")
	check(t, cut("short", 8, false), "short")
	check(t, cut("ünïcödé-tåsk-nåmé", 8, false), "ünïcödé…")
}

func TestColumns(t *testing.T) {
	for text, want := range map[string]int{
		"abc": 3, "プロジェクト": 12, "日本語": 6, "한국어": 6, "ＡＢ": 4, "🚀x": 3, "cafe\u0301": 4, "…": 1,
	} {
		if got := columns(text); got != want {
			t.Errorf("columns(%q) = %d, want %d", text, got, want)
		}
	}
}

func cjkFolderBoard(home string) board.Board {
	return board.Board{At: testutil.FixedNow, InProgress: []*model.Dict{
		model.NewDict("name", "fix-auth", "account", "fake:a", "folder",
			filepath.Join(home, "プロジェクト", "ウェブサイト", "フロントエンド", "コンポーネント"), "since", 60),
	}}
}

// A wide character counts two columns: the CJK folder is measured as too wide and cut to fit. At 53 the cut
// has room for 24 columns after the …; the next wide character would overflow, so it goes whole and the
// table is 52 wide. At 33 the cut asks for the least, 8 columns, and gets 7 for the same reason.
func TestWideFolderFits(t *testing.T) {
	home := testutil.Isolated(t)
	got := FitBoard(cjkFolderBoard(home), 53, false)
	want := "In progress\n" +
		"  Task      Account  Folder                    Since\n" +
		"  fix-auth  fake:a   …トエンド/コンポーネント  1m\n"
	if !strings.HasPrefix(got, want) {
		t.Fatalf("got\n%s", got)
	}
	if widest(got) != 52 {
		t.Fatalf("widest line %d", widest(got))
	}
	want = "In progress\n" +
		"  Task      Account  Folder   Since\n" +
		"  fix-auth  fake:a   …ネント  1m\n"
	if got := FitBoard(cjkFolderBoard(home), 33, false); !strings.HasPrefix(got, want) {
		t.Fatalf("got\n%s", got)
	}
}

func TestWideWaitingOnFits(t *testing.T) {
	b := board.Board{At: testutil.FixedNow, Todo: []*model.Dict{
		model.NewDict("name", "t", "priority", "high", "due", nil, "waiting_on", []string{"日本語のタスク名前と説明", "別のタスク"}),
	}}
	todo := func(width int) string { return strings.Split(FitBoard(b, width, false), "\n\n")[1] }
	got := todo(52)
	check(t, got, "To do\n"+
		"  Task  Priority  Due  Waiting on\n"+
		"  t     high           日本語のタスク名前と説明, 別…")
	if widest(got) != 52 {
		t.Fatalf("widest line %d", widest(got))
	}
	check(t, todo(32), "To do\n"+
		"  Task  Priority  Due  Waiting on\n"+
		"  t     high           日本語の…")
}

// The column after a wide or combined cell lines up.
func TestTableAlignsByColumns(t *testing.T) {
	check(t, Table([]string{"Name", "X"}, [][]string{{"日本", "a"}, {"cafe\u0301", "b"}, {"ab", "c"}}),
		"Name  X\n日本  a\ncafe\u0301  b\nab    c")
}

func TestCutByColumns(t *testing.T) {
	check(t, cut("日本語のタスク", 8, false), "日本語…")
	check(t, cut("日本語のタスク", 9, false), "日本語の…")
	check(t, cut("/日本語のタスク", 8, true), "…タスク")
	check(t, cut("/日本語のタスク", 9, true), "…のタスク")
	check(t, cut("cafe\u0301-and-more", 5, false), "cafe\u0301…")
	check(t, cut("abe\u0301cdef", 5, true), "…cdef")
	check(t, cut("abe\u0301cdef", 6, true), "…e\u0301cdef")
}
