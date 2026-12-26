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

// FitBoard is Board with each table cut so that it fits width with its indent, Folder first; a
// width of 0 cuts nothing. When styled, the titles are bold and the headers dim.
func FitBoard(b board.Board, width int, styled bool) string {
	if width > 0 {
		width = max(1, width-len(indent))
	}
	var inProgress, todo, done, accts [][]string
	for _, r := range b.InProgress {
		since := ""
		if s, ok := r.Get("elapsed_seconds").(int); ok {
			since = Duration(time.Duration(s) * time.Second)
		}
		on, _ := r.Get("account").(string)
		name := model.PyStr(r.Get("name"))
		if r.Get("running") == false {
			name += " (stopped)"
		}
		inProgress = append(inProgress, []string{name, on, Tilde(model.PyStr(r.Get("work_dir"))), since})
	}
	for _, r := range b.Todo {
		todo = append(todo, []string{model.PyStr(r.Get("name"))})
	}
	for _, r := range b.Done {
		at, _ := r.Get("finished_at").(time.Time)
		estimate, _ := r.Get("modified_at").(time.Time)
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
	order := []string{"Folder"}
	table := func(title string, headers []string, rows [][]string, empty string) string {
		return section(title, headers, fit(width, headers, rows, order), empty, styled)
	}
	return strings.Join([]string{
		table("In progress", []string{"Task", "Account", "Folder", "Since"}, inProgress, "Nothing in progress."),
		table("To do", []string{"Task"}, todo, "Nothing to do."),
		table("Done", []string{"Task", "Finished"}, done, "Nothing done yet."),
		table("Accounts", slices.Concat([]string{"Account", "Signed in"}, usage, []string{"Limit"}), accts, "No accounts in config."),
	}, "\n\n")
}
