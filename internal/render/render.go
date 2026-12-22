// Package render is text output: tables, durations, the dashboard. Plain, or for a terminal with bold titles and
// dim headers, never colour (Accessibility notes).
package render

import (
	"cmp"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Aydin-ab/barn/internal/accounts"
	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/model"
)

const unknown = "unknown"

// Table is left-aligned columns, two spaces apart, a header line, no borders; widths are terminal columns.
func Table(headers []string, rows [][]string) string {
	return StyledTable(headers, rows, false)
}

// StyledTable is Table with the header line dim when styled. Styled text goes to the terminal as it is, so its
// cells are made Printable here.
func StyledTable(headers []string, rows [][]string, styled bool) string {
	cells := append([][]string{headers}, rows...)
	if styled {
		for i, r := range cells {
			cells[i] = printableCells(r)
		}
	}
	widths := make([]int, len(headers))
	for _, r := range cells {
		if len(r) != len(headers) {
			panic(fmt.Sprintf("render.Table: a row has %d cells for %d headers", len(r), len(headers)))
		}
		for i, c := range r {
			widths[i] = max(widths[i], columns(c))
		}
	}
	lines := make([]string, len(cells))
	for j, r := range cells {
		padded := make([]string, len(r))
		for i, c := range r {
			padded[i] = c + strings.Repeat(" ", widths[i]-columns(c))
		}
		lines[j] = strings.TrimRight(strings.Join(padded, "  "), " \t\n\r\v\f")
	}
	lines[0] = style(styled, dim, lines[0])
	return strings.Join(lines, "\n")
}

// Duration is a duration as 45m, 2h 05m or 3d 4h.
func Duration(d time.Duration) string {
	minutes := int(math.Floor(d.Seconds() / 60))
	if minutes < 60 {
		return fmt.Sprintf("%dm", minutes)
	}
	hours, minutes := minutes/60, minutes%60
	if hours < 24 {
		return fmt.Sprintf("%dh %02dm", hours, minutes)
	}
	return fmt.Sprintf("%dd %dh", hours/24, hours%24)
}

// UsageColumns is the usage columns of a table of accounts: the headers, then each account's cells.
//
// There is one column per window name any of the accounts reports, shortest window first, and one without a
// length last. A cell is - when the account reports usage but not that window, and unknown when its usage
// couldn't be read. When no account reports a window, there is one Usage column of unknown.
func UsageColumns(views []accounts.AccountView) ([]string, [][]string) {
	var found []model.UsageWindow
	for _, v := range views {
		if v.Usage == nil {
			continue
		}
		for _, w := range v.Usage.Windows {
			if !slices.ContainsFunc(found, func(f model.UsageWindow) bool { return f.Name == w.Name }) {
				found = append(found, w)
			}
		}
	}
	cells := make([][]string, len(views))
	if len(found) == 0 {
		for i := range cells {
			cells[i] = []string{unknown}
		}
		return []string{"Usage"}, cells
	}
	slices.SortStableFunc(found, func(a, b model.UsageWindow) int {
		if (a.Minutes > 0) != (b.Minutes > 0) {
			return cmp.Compare(b.Minutes, a.Minutes)
		}
		return cmp.Compare(a.Minutes, b.Minutes)
	})
	headers := make([]string, len(found))
	for i, f := range found {
		headers[i] = capitalized(f.Name)
		for j, v := range views {
			cells[j] = append(cells[j], usageCell(v.Usage, f.Name))
		}
	}
	return headers, cells
}

func capitalized(name string) string {
	first, size := utf8.DecodeRuneInString(name)
	if size == 0 {
		return name
	}
	return string(unicode.ToUpper(first)) + name[size:]
}

func usageCell(usage *model.Usage, name string) string {
	if usage == nil {
		return unknown
	}
	for _, w := range usage.Windows {
		if w.Name == name {
			return UsageCell(w)
		}
	}
	return "-"
}

// UsageCell is 81% · Sat 11:00: the percent used, rounded down, and when the window resets, local time.
func UsageCell(window model.UsageWindow) string {
	text := fmt.Sprintf("%.0f%%", math.Floor(window.UsedPct))
	if !window.ResetsAt.IsZero() {
		at := window.ResetsAt.Local()
		if d := at.Sub(clock.Now()); d < 7*24*time.Hour && d > -7*24*time.Hour {
			text += " · " + at.Format("Mon 15:04")
		} else {
			text += " · " + at.Format("2006-01-02")
		}
	}
	return text
}

// Tilde is the path with the home folder shortened to ~.
func Tilde(path string) string {
	path = cleanPath(path)
	home := os.Getenv("HOME")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	home = cleanPath(home)
	if path == home {
		return "~"
	}
	prefix := home + "/"
	if home == "/" {
		prefix = "/"
	}
	if strings.HasPrefix(path, prefix) {
		return "~/" + path[len(prefix):]
	}
	return path
}

// cleanPath is str(Path(p)): repeated slashes and "." parts go, as does a trailing slash.
func cleanPath(p string) string {
	lead := ""
	switch {
	case strings.HasPrefix(p, "//") && !strings.HasPrefix(p, "///"):
		lead = "//"
	case strings.HasPrefix(p, "/"):
		lead = "/"
	}
	var parts []string
	for _, part := range strings.Split(p, "/") {
		if part != "" && part != "." {
			parts = append(parts, part)
		}
	}
	if out := lead + strings.Join(parts, "/"); out != "" {
		return out
	}
	return "."
}

// The helpers below are for Board, the dashboard, in internal/board.

func date(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case model.Date:
		return v.IsoFormat()
	}
	return model.PyStr(value)
}

// finished is when a task finished, as Barn writes dates: Fri 17:10 within the last week
// of now, 2026-12-10 before that; ~ marks an estimate.
func finished(at, estimate, now time.Time) string {
	prefix := ""
	if at.IsZero() {
		at, prefix = estimate, "~"
	}
	if at.IsZero() {
		return unknown
	}
	if now.Sub(at) < 7*24*time.Hour {
		return prefix + at.Local().Format("Mon 15:04")
	}
	return prefix + at.Local().Format("2006-01-02")
}

func signedIn(value *bool) string {
	switch {
	case value == nil:
		return unknown
	case *value:
		return "yes"
	}
	return "no"
}

// section is a title, then its table or its empty line, indented under it.
func section(title string, headers []string, rows [][]string, empty string, styled bool) string {
	body := empty
	if len(rows) > 0 {
		body = StyledTable(headers, rows, styled)
	}
	return style(styled, bold, title) + "\n" + indent + strings.ReplaceAll(body, "\n", "\n"+indent)
}
