package commands

import (
	"github.com/Aydin-ab/barn/internal/accounts"
	"github.com/Aydin-ab/barn/internal/board"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/render"
)

func Status(args *Args) (int, error) {
	barn, err := load(args)
	if err != nil {
		return 1, err
	}
	b, err := board.BuildBoard(barn, false)
	if err != nil {
		return 1, err
	}
	return Reply(args, b.ToJSON(), render.FitBoard(b, args.Width)), nil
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

func usageWindow(view accounts.AccountView, name string) *model.UsageWindow {
	if view.Usage == nil {
		return nil
	}
	for i := range view.Usage.Windows {
		if view.Usage.Windows[i].Name == name {
			return &view.Usage.Windows[i]
		}
	}
	return nil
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
	for _, v := range found {
		note := label(v.Probe)
		if v.AtLimit() {
			note = "at limit"
		}
		rows = append(rows, []string{
			v.Account.On(),
			installed(v),
			signedIn(v),
			render.UsageCell(usageWindow(v, "5-hour")),
			render.UsageCell(usageWindow(v, "weekly")),
			note,
		})
		items = append(items, v.ToJSON())
	}
	text := "No accounts in config."
	if len(rows) > 0 {
		text = render.Table([]string{"Account", "Installed", "Signed in", "5-hour", "Weekly", "Note"}, rows)
	}
	return Reply(args, model.NewDict("accounts", items), text), nil
}
