package render

import (
	"slices"
	"strings"
	"time"

	"github.com/Aydin-ab/barn/internal/board"
	"github.com/Aydin-ab/barn/internal/model"
)

// indent sets a section's table apart from its title.
const indent = "  "

// Board is the dashboard: In progress, To do, Done and Accounts, each a title and an indented table, blank lines
// between.
func Board(b board.Board) string {
	return FitBoard(b, 0, false)
}

// FitBoard is Board with each table cut so that it fits width with its indent, Folder first, then Waiting on; a
// width of 0 cuts nothing. When styled, the titles are bold and the headers dim.
func FitBoard(b board.Board, width int, styled bool) string {
	if width > 0 {
		width = max(1, width-len(indent))
	}
	var inProgress, todo, done, accts [][]string
	for _, r := range b.InProgress {
		since := ""
		if s, ok := r.Get("since").(int); ok {
			since = Duration(time.Duration(s) * time.Second)
		}
		on, _ := r.Get("account").(string)
		name := model.PyStr(r.Get("name"))
		if r.Get("running") == false {
			name += " (stopped)"
		}
		inProgress = append(inProgress, []string{name, on, Tilde(model.PyStr(r.Get("folder"))), since})
	}
	for _, r := range b.Todo {
		todo = append(todo, []string{model.PyStr(r.Get("name")), model.PyStr(r.Get("priority")), date(r.Get("due")), strings.Join(MarkMissing(stringList(r.Get("waiting_on")), stringList(r.Get("missing"))), ", ")})
	}
	for _, r := range b.Done {
		at, _ := r.Get("finished_at").(time.Time)
		estimate, _ := r.Get("finished_estimate").(time.Time)
		done = append(done, []string{model.PyStr(r.Get("name")), finished(at, estimate, b.At)})
	}
	usage, usageCells := UsageColumns(b.Accounts)
	for i, a := range b.Accounts {
		limit := ""
		if a.AtLimit() {
			limit = "at limit"
		}
		accts = append(accts, slices.Concat([]string{a.Account.On(), signedIn(a.Probe.SignedIn)}, usageCells[i], []string{limit}))
	}
	order := []string{"Folder", "Waiting on"}
	table := func(title string, headers []string, rows [][]string, empty string) string {
		return section(title, headers, fit(width, headers, rows, order), empty, styled)
	}
	return strings.Join([]string{
		table("In progress", []string{"Task", "Account", "Folder", "Since"}, inProgress, "Nothing in progress."),
		table("To do", []string{"Task", "Priority", "Due", "Waiting on"}, todo, "Nothing to do."),
		table("Done", []string{"Task", "Finished"}, done, "Nothing done yet."),
		table("Accounts", slices.Concat([]string{"Account", "Signed in"}, usage, []string{"Limit"}), accts, "No accounts in config."),
	}, "\n\n")
}

// MarkMissing is waiting with each name also in missing shown as "<name> (missing)".
func MarkMissing(waiting, missing []string) []string {
	out := make([]string, 0, len(waiting))
	for _, w := range waiting {
		if slices.Contains(missing, w) {
			w += " (missing)"
		}
		out = append(out, w)
	}
	return out
}

func stringList(v any) []string {
	switch v := v.(type) {
	case []string:
		return v
	case []any:
		out := make([]string, len(v))
		for i, x := range v {
			out[i] = model.PyStr(x)
		}
		return out
	}
	return nil
}
