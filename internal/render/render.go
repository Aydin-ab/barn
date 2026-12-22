// Package render is plain-text output: tables, durations, the dashboard. No colour (Accessibility
// notes).
package render

import (
	"fmt"
	"github.com/Aydin-ab/barn/internal/clock"
	"math"
	"os"
	"strings"
	"time"

	"github.com/Aydin-ab/barn/internal/model"
)

const unknown = "unknown"

// Table is left-aligned columns, two spaces apart, a header line, no borders; widths are terminal columns.
func Table(headers []string, rows [][]string) string {
	cells := append([][]string{headers}, rows...)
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

// UsageCell is 81% · Sat 11:00: the percent used, rounded down, and when the window resets, local time; unknown
// when there's no window.
func UsageCell(window *model.UsageWindow) string {
	if window == nil {
		return unknown
	}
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

func window(account *model.Dict, name string) (*model.UsageWindow, error) {
	usage, _ := account.Get("usage").(*model.Dict)
	windows, _ := usage.Get("windows").([]any)
	for _, x := range windows {
		w, ok := x.(*model.Dict)
		if !ok || w.Get("name") != name {
			continue
		}
		found, err := model.UsageWindowFromJSON(w)
		if err != nil {
			return nil, err
		}
		return &found, nil
	}
	return nil, nil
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

func section(title string, headers []string, rows [][]string, empty string) string {
	if len(rows) == 0 {
		return title + "\n" + empty
	}
	return title + "\n" + Table(headers, rows)
}
