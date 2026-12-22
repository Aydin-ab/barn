package render

import (
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/board"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/testutil"
)

// unstyled is text without the codes that styled output adds.
func unstyled(text string) string {
	return strings.NewReplacer(bold, "", dim, "", reset, "").Replace(text)
}

func TestStyledBoard(t *testing.T) {
	b := board.Board{At: testutil.FixedNow, Todo: []*model.Dict{
		model.NewDict("name", "t", "priority", "high", "due", nil, "waiting_on", []string{}),
	}}
	check(t, FitBoard(b, 0, true),
		"\x1b[1mIn progress\x1b[0m\n  Nothing in progress.\n\n"+
			"\x1b[1mTo do\x1b[0m\n"+
			"  \x1b[2mTask  Priority  Due  Waiting on\x1b[0m\n"+
			"  t     high\n\n"+
			"\x1b[1mDone\x1b[0m\n  Nothing done yet.\n\n"+
			"\x1b[1mAccounts\x1b[0m\n  No accounts in config.")
}

// The codes take no room: without them, a styled board is the plain one at every width.
func TestStyleKeepsWidthsAndFitting(t *testing.T) {
	home := testutil.Isolated(t)
	for _, b := range []board.Board{wideBoard(home), cjkFolderBoard(home)} {
		for _, width := range []int{0, 1, 2, 40, 53, 80, 200} {
			check(t, unstyled(FitBoard(b, width, true)), FitBoard(b, width, false))
		}
	}
}

// A width no wider than the indent still cuts to the least; it doesn't turn cutting off.
func TestBoardNarrowerThanTheIndent(t *testing.T) {
	home := testutil.Isolated(t)
	for _, width := range []int{1, 2} {
		check(t, FitBoard(wideBoard(home), width, false), FitBoard(wideBoard(home), 40, false))
	}
}

// Only render's own codes are in a styled table: those in a cell or a header become ?.
func TestStyledTableCleansItsCells(t *testing.T) {
	check(t, StyledTable([]string{"Name", "a\x1b[1m"}, [][]string{{"evil\x1b[2J", "\u202ex"}}, true),
		"\x1b[2mName      a?[1m\x1b[0m\nevil?[2J  ?x")
	check(t, Table([]string{"Name"}, [][]string{{"x"}}), "Name\nx")
}
