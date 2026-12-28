package commands

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/board"
	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/render"
	"github.com/Aydin-ab/barn/internal/run"
)

// viewTimeout is how long a view has to print before Barn shows its own board instead.
var viewTimeout = 10 * time.Second

// wait is the pause between two frames of barn status --live; tests replace it.
var wait = time.After

// clearScreen puts the cursor home and clears the terminal, before each new frame of barn status --live.
const clearScreen = "\x1b[H\x1b[2J"

// shownView is the view barn status shows: --view's, else default_view's, nil for Barn's board. It refuses one
// that doesn't load or has an input with no value.
func shownView(b *app.Barn, args *Args) (*config.View, error) {
	name, from := args.View, "--view"
	if name == "" {
		name, from = b.Config.DefaultView, "default_view"
	}
	if name == "" {
		return nil, nil
	}
	v, err := b.Config.LoadView(name, from)
	if err != nil {
		return nil, err
	}
	if err := b.Config.MissingViewInput(v); err != nil {
		return nil, err
	}
	return v, nil
}

// frame is what barn status shows once: what v prints, or Barn's board with why when v fails or v is nil.
func frame(b *app.Barn, v *config.View, args *Args) (text, warning string, err error) {
	if v != nil {
		if text, warning, err = runView(b, v, args); err != nil || warning == "" {
			return text, warning, err
		}
	}
	shown, err := board.BuildBoard(b, false)
	if err != nil {
		return "", warning, err
	}
	return render.FitBoard(shown, args.Width, args.Styled != nil) + "\n", warning, nil
}

// runView runs v with the view input on its stdin, and returns what it printed, or why it failed.
func runView(b *app.Barn, v *config.View, args *Args) (string, string, error) {
	input, err := viewInput(b)
	if err != nil {
		return "", "", err
	}
	stdin := model.Dumps(input)
	env := map[string]*string{"BARN_VIEW": text(v.Dir)}
	for _, in := range v.Inputs {
		env["BARN_INPUT_"+strings.ToUpper(in.Name)] = text(in.Value)
	}
	if args.Width > 0 {
		env["COLUMNS"] = text(strconv.Itoa(args.Width))
	}
	if args.Styled == nil {
		env["NO_COLOR"] = text("1")
	}
	done := b.Runner.Run([]string{run.Shell, "-c", v.Shell}, run.Options{Cwd: v.Dir, Env: env, Stdin: &stdin, Timeout: viewTimeout})
	if done.Returncode != 0 {
		return "", "view " + v.Name + " failed: " + failure(done), nil
	}
	printed := done.Stdout
	if printed != "" && !strings.HasSuffix(printed, "\n") {
		printed += "\n"
	}
	return printed, "", nil
}

func text(s string) *string { return &s }

// failure is why a run failed: its timeout, or its exit code and the last line it wrote to stderr.
func failure(done run.Completed) string {
	stderr := strings.TrimSpace(done.Stderr)
	if done.TimedOut() {
		return stderr
	}
	reason := fmt.Sprintf("exit %d", done.Returncode)
	if stderr != "" {
		lines := strings.Split(stderr, "\n")
		reason += ": " + strings.TrimSpace(lines[len(lines)-1])
	}
	return reason
}

// viewInput is what a view reads: every task as barn list --all --json gives it, plus running, whether its
// session still runs (null when Barn can't tell or it isn't in progress), and every account as barn accounts
// --json gives it.
func viewInput(b *app.Barn) (*model.Dict, error) {
	tasks, err := b.Store.List(model.Statuses)
	if err != nil {
		return nil, err
	}
	views, err := board.AccountViews(b)
	if err != nil {
		return nil, err
	}
	items := make([]any, len(tasks))
	var doing []*model.Task
	var rows []*model.Dict
	for i, t := range tasks {
		item := taskItem(t)
		item.Set("running", nil)
		items[i] = item
		if t.Status == model.InProgress {
			doing, rows = append(doing, t), append(rows, item)
		}
	}
	board.MarkRunning(b, doing, rows, views)
	accts := make([]any, len(views))
	for i, v := range views {
		accts[i] = v.ToJSON()
	}
	return model.NewDict("api_version", ApiVersion, "generated_at", model.IsoFormat(clock.Now()), "tasks", items, "accounts", accts), nil
}

// show prints warning as Barn's warning, then text: as it is when the output is styled, else made printable.
func show(args *Args, warning, text string) {
	if warning != "" {
		errs.Warn(warning)
	}
	fmt.Fprint(screenText(args), text)
}

func screenText(args *Args) io.Writer {
	if args.Styled != nil {
		return args.Styled
	}
	return args.Stdout
}

// live redraws barn status every interval seconds until Ctrl-C, whenever what it shows changes: over the last
// frame on a terminal, else after it with a blank line between.
func live(b *app.Barn, v *config.View, args *Args, interval float64) (int, error) {
	stop, done := interrupted()
	defer done()
	last, drawn := "", false
	for {
		text, warning, err := frame(b, v, args)
		if err != nil {
			return 1, err
		}
		select {
		case <-stop:
			// A Ctrl-C reaches the view too: what it printed isn't a frame.
			return 130, nil
		default:
		}
		if shown := warning + "\x00" + text; !drawn || shown != last {
			switch {
			case args.Screen != nil:
				fmt.Fprint(args.Screen, clearScreen)
			case drawn:
				fmt.Fprintln(screenText(args))
			}
			show(args, warning, text)
			last, drawn = shown, true
		}
		select {
		case <-stop:
			return 130, nil
		case <-wait(time.Duration(interval * float64(time.Second))):
		}
	}
}
