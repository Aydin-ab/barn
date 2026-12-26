// Package commands holds every command's body, one file per command group. Each command is a Func.
//
// tasks: new, list, show, cd, validate, rm · setup: init, config, doctor · events: events
// lifecycle: start, attach, finish, reopen, reset, switch · overview: status, accounts · watch: watch
// completion: completion
package commands

import (
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/watch"
)

// ApiVersion is the api_version every --json object carries.
const ApiVersion = 1

// Args is a parsed command line: the command, the global options and each command's own.
// An option that wasn't given holds its zero value; Interval is nil unless --interval was given.
type Args struct {
	Command     string
	JSON        bool
	Config      string
	HarnessArgs []string // the harness args after "--"

	Name        string
	Text        string
	All         bool
	Status      string
	Task        string
	Session     string
	Tasks       []string
	Force       bool
	Account     string // harness:account, for start, switch and new --start
	Folder      string
	NoOpen      bool
	KeepSession bool
	Fresh       bool
	Refresh     bool
	Tail        *int      // events --tail, nil unless given
	Since       time.Time // events --since, zero unless given
	Until       time.Time // events --until, zero unless given
	Kind        string
	Follow      bool
	Once        bool
	Interval    *string
	Path        bool
	Edit        bool
	Schema      bool // config --schema
	Start       bool
	Vars        *model.Dict // --var key=value, for this command's handlers only; never written anywhere
	Action      string      // barn recipe's subcommand, show or schema, and barn cookbook's: add, update or rm
	Repo        string      // barn cookbook add's repo
	Cookbooks   []string    // barn cookbook's cookbook names
	Shell       string      // barn completion's shell: fish or zsh
	Recipes     []string    // --recipe, in the order given
	NoRecipes   []string    // --no-recipe
	View        string      // status --view
	Live        bool        // status --live

	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Styled io.Writer // stdout as it is, for tables render has styled; nil when the output is plain
	Width  int       // the terminal's width that human text fits, 0 when stdout isn't a terminal or with --json
	Screen io.Writer // stdout as it is when it's a terminal, which barn status --live clears; nil otherwise
}

// Func is a command: it returns the exit code, or an error that the CLI prints.
type Func func(args *Args) (int, error)

// load builds the Barn a command works through; tests replace it.
var load = func(args *Args) (*app.Barn, error) {
	b, err := app.Load(args.Config, nil)
	if err != nil {
		return nil, err
	}
	b.Hooks.Stderr = args.Stderr
	return b, nil
}

// loadStarts is loadVars for a command that puts a task in progress: barn watch then runs in the background, when
// a task's on_limit needs it. The task has started, so a watcher that can't is only a warning.
func loadStarts(args *Args) (*app.Barn, error) {
	b, err := loadVars(args)
	if err != nil {
		return nil, err
	}
	b.Started = func() {
		if err := watch.Ensure(b); err != nil {
			errs.Warn(fmt.Sprintf("can't start barn watch in the background: %s", err))
		}
	}
	return b, nil
}

// loadVars is load, with the command's vars given to its handlers. It warns about a var that no recipe or
// config declares, since no handler gets it.
func loadVars(args *Args) (*app.Barn, error) {
	b, err := load(args)
	if err != nil {
		return nil, err
	}
	b.Hooks.Vars = args.Vars
	if args.Vars != nil {
		var declared []string
		for _, v := range b.Config.DeclaredVars() {
			declared = append(declared, v.Name)
		}
		for _, item := range args.Vars.Items() {
			if key := model.PyStr(item.Key); !slices.Contains(declared, key) {
				errs.Warn(fmt.Sprintf("--var %s reaches no handler: nothing declares it under [vars]%s", key, errs.DidYouMean(key, declared)))
			}
		}
	}
	return b, nil
}

// picks gives the Barn the command's --recipe and --no-recipe names.
func picks(b *app.Barn, args *Args) *app.Barn {
	b.RecipePicks = append([]string{}, args.Recipes...)
	b.RecipeDrops = append([]string{}, args.NoRecipes...)
	return b
}

// Reply prints data as one JSON object (with api_version) under --json, else text. It returns 0.
func Reply(args *Args, data *model.Dict, text string) int {
	if args.JSON {
		out := model.NewDict("api_version", ApiVersion)
		for _, item := range data.Items() {
			out.Set(item.Key, item.Value)
		}
		fmt.Fprintln(args.Stdout, model.Dumps(out))
	} else if text != "" {
		fmt.Fprintln(args.Stdout, text)
	}
	return 0
}

// ReplyTable is Reply for text that render styled when args.Styled is set: it goes there with its codes. render
// has made its cells printable, so text from anywhere else must go through Reply.
func ReplyTable(args *Args, data *model.Dict, text string) int {
	if args.JSON || args.Styled == nil {
		return Reply(args, data, text)
	}
	fmt.Fprintln(args.Styled, text)
	return 0
}
