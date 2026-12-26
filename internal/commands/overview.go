package commands

import (
	"fmt"
	"slices"

	"github.com/Aydin-ab/barn/internal/accounts"
	"github.com/Aydin-ab/barn/internal/board"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/render"
)

// Status prints the dashboard: the view --view or default_view names, else Barn's board, which --json prints as
// data. With --live or --interval it redraws until Ctrl-C.
func Status(args *Args) (int, error) {
	interval := 0.0
	if args.Interval != nil {
		var err error
		if interval, err = config.ParseDuration(*args.Interval); err != nil {
			fmt.Fprintf(args.Stderr, "barn: status: --interval: %s\n", err)
			return 2, nil
		}
	}
	barn, err := load(args)
	if err != nil {
		return 1, err
	}
	if args.JSON {
		b, err := board.BuildBoard(barn, false)
		if err != nil {
			return 1, err
		}
		return Reply(args, b.ToJSON(), ""), nil
	}
	v, err := shownView(barn, args)
	if err != nil {
		return 1, err
	}
	if !args.Live && args.Interval == nil {
		text, warning, err := frame(barn, v, args)
		if err != nil {
			return 1, err
		}
		show(args, warning, text)
		return 0, nil
	}
	every := config.DefaultViewInterval
	if v != nil {
		every = v.Interval
	}
	if args.Interval != nil {
		every = interval
	}
	return live(barn, v, args, every)
}

func signedIn(view accounts.AccountView) string {
	switch {
	case view.Probe.SignedIn == nil:
		return "unknown"
	case *view.Probe.SignedIn:
		return "yes"
	}
	return "no"
}

// installed is the harness's version, no, or unknown when the probe can't tell: an adapter's failed
// probe still fills in what it found, so a probe holding only a detail is one Barn couldn't run.
func installed(view accounts.AccountView) string {
	p := view.Probe
	switch {
	case p.Installed && p.Version != "":
		return p.Version
	case p.Installed, p.SignedIn == nil && p.Version == "" && len(p.Capabilities) == 0 && len(p.EventKinds) == 0:
		return "unknown"
	}
	return "no"
}

func Accounts(args *Args) (int, error) {
	barn, err := load(args)
	if err != nil {
		return 1, err
	}
	found, err := accounts.Views(barn, args.Refresh, true)
	if err != nil {
		return 1, err
	}
	var rows [][]string
	items := []any{}
	usage, usageCells := render.UsageColumns(found)
	for i, v := range found {
		note := label(v.Probe)
		if v.AtLimit() {
			note = "at limit"
		}
		rows = append(rows, slices.Concat([]string{v.Account.On(), installed(v), signedIn(v)}, usageCells[i], []string{note}))
		items = append(items, v.ToJSON())
	}
	text := "No accounts in config."
	if len(rows) > 0 {
		text = render.StyledTable(slices.Concat([]string{"Account", "Installed", "Signed in"}, usage, []string{"Note"}), rows, args.Styled != nil)
	}
	return ReplyTable(args, model.NewDict("accounts", items), text), nil
}
