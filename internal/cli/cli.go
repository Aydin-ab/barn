// Package cli is barn's command line: every command and its flags. Each command's body lives in internal/commands.
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"

	"github.com/Aydin-ab/barn/internal/commands"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/store"
)

// Version is Barn's version, in semver.
const Version = "0.2.0"

// Commands maps each command to its function.
var Commands = map[string]commands.Func{
	"new":      commands.New,
	"list":     commands.List,
	"show":     commands.Show,
	"edit":     commands.Edit,
	"cd":       commands.Cd,
	"remove":   commands.Remove,
	"start":    commands.Start,
	"attach":   commands.Attach,
	"switch":   commands.Switch,
	"restart":  commands.Restart,
	"finish":   commands.Finish,
	"reopen":   commands.Reopen,
	"restore":  commands.Restore,
	"reset":    commands.Reset,
	"status":   commands.Status,
	"accounts": commands.Accounts,
	"watch":    commands.Watch,
	"events":   commands.Events,
	"init":     commands.Init,
	"doctor":   commands.Doctor,
	"config":   commands.Config,
	"recipe":   commands.Recipe,
	"cookbook": commands.Cookbook,

	"completion": commands.Completion,
}

// TakesArgs are the commands that take harness args after "--".
var TakesArgs = map[string]bool{"start": true, "switch": true, "restart": true, "reopen": true}

// takesArgs is whether command takes harness args: one of TakesArgs, or new with --start.
func takesArgs(command string, start bool) bool {
	return TakesArgs[command] || command == "new" && start
}

var statuses = []string{string(model.Todo), string(model.InProgress), string(model.Done)}

func flag(names []string, help string, set func(a *commands.Args)) *option {
	return &option{flags: names, help: help, set: func(a *commands.Args, _ string) error { set(a); return nil }}
}

func value(names []string, help string, set func(a *commands.Args, v string)) *option {
	return &option{flags: names, value: true, help: help, set: func(a *commands.Args, v string) error { set(a, v); return nil }}
}

// checked is a value option whose value must pass check. A value that fails is a usage error, with the command's
// usage line.
func checked(names []string, help string, check func(string) error, set func(a *commands.Args, v string)) *option {
	o := value(names, help, set)
	o.set = func(a *commands.Args, v string) error {
		if err := check(v); err != nil {
			return err
		}
		set(a, v)
		return nil
	}
	return o
}

func choice(names []string, help string, choices []string, set func(a *commands.Args, v string)) *option {
	o := value(names, help, set)
	o.choices = choices
	return o
}

// completes sets what a tab offers for o's value, and returns o.
func (o *option) completes(c completer) *option {
	o.complete = c
	return o
}

// as names o's value in usage and help, such as DIR, and returns o.
func (o *option) as(metavar string) *option {
	o.metavar = metavar
	return o
}

// defaultCommand is what a bare barn runs.
const defaultCommand = "status"

const (
	jsonHelp   = "print JSON for scripts"
	configHelp = "use this config file instead of BARN_CONFIG or the default path"
)

func taskArg() *positional {
	return &positional{name: "task", help: "task name, or a unique start of one", complete: taskNames, set: func(a *commands.Args, vs []string) { a.Task = vs[0] }}
}

func helpOption() *option {
	return &option{flags: []string{"-h", "--help"}, help: "show this help message and exit"}
}

// buildParsers is build_parser: the main parser and one per command, in the order --help lists them.
func buildParsers(out io.Writer) (*parser, []*parser) {
	main := &parser{out: out, prog: "barn", tail: "<command> ...", help: "Organize, launch and watch agent tasks.", opts: []*option{
		helpOption(),
		{flags: []string{"--version"}, help: "show program's version number and exit"},
		flag([]string{"--json"}, jsonHelp, func(a *commands.Args) { a.JSON = true }),
		value([]string{"--config"}, configHelp, func(a *commands.Args, v string) { a.Config = v }).completes(anyFile),
	}}
	var subs []*parser
	cmd := func(name, help string, opts []*option, pos ...*positional) *parser {
		common := []*option{
			helpOption(),
			flag([]string{"--json"}, jsonHelp, func(a *commands.Args) { a.JSON = true }),
			value([]string{"--config"}, configHelp, func(a *commands.Args, v string) { a.Config = v }).completes(anyFile),
		}
		p := &parser{out: out, prog: "barn " + name, help: help, opts: append(common, opts...), pos: pos}
		subs = append(subs, p)
		return p
	}
	noOpen := func(help string) *option {
		return flag([]string{"--no-open"}, help, func(a *commands.Args) { a.NoOpen = true })
	}
	recipe := func() []*option {
		pick := value([]string{"--recipe"}, "add this recipe to the ones that match (repeatable)", func(a *commands.Args, v string) { a.Recipes = append(a.Recipes, v) })
		drop := value([]string{"--no-recipe"}, "leave out this recipe and its includes (repeatable)", func(a *commands.Args, v string) { a.NoRecipes = append(a.NoRecipes, v) })
		for _, o := range []*option{pick, drop} {
			o.metavar, o.repeat, o.complete = "NAME", true, recipeNames
		}
		return []*option{pick, drop}
	}
	setKey := func() *option {
		o := checked([]string{"--set"}, "set a key in its TASK.md, such as repo=web (repeatable)", checkSet, func(a *commands.Args, v string) { a.Sets = append(a.Sets, v) })
		o.metavar, o.repeat, o.complete = "KEY=VALUE", true, nothing
		return o
	}
	keepSession := func() *option {
		return flag([]string{"--keep-session"}, "leave the session running", func(a *commands.Args) { a.KeepSession = true })
	}

	news := cmd("new", "creates a task", append([]*option{
		setKey(),
		flag([]string{"--start"}, "start the task once it is created", func(a *commands.Args) { a.Start = true }),
		value([]string{"--account"}, "the account to start it on, such as claude-code:work, with --start", func(a *commands.Args, v string) { a.Account = v }).completes(accountNames),
		value([]string{"--work-dir"}, "the folder its session works in, with --start", func(a *commands.Args, v string) { a.WorkDir = v }).as("DIR").completes(anyFolder),
		noOpen("don't open the session, with --start"),
	}, recipe()...),
		&positional{name: "name", help: "the task's name, or its text alone", complete: nothing, set: func(a *commands.Args, vs []string) { a.Name = vs[0] }},
		&positional{name: "text", nargs: "?", help: "what the task is, in quotes", complete: nothing, set: func(a *commands.Args, vs []string) {
			if len(vs) > 0 {
				a.Text = vs[0]
			}
		}},
	)
	which := func(all string) []*option {
		return []*option{
			flag([]string{"--all"}, all, func(a *commands.Args) { a.All = true }),
			choice([]string{"--status"}, "show only the tasks with this status", statuses, func(a *commands.Args, v string) { a.Status = v }),
		}
	}
	cmd("list", "lists the tasks to do and in progress", which("add the done tasks"))
	cmd("show", "shows a task", nil, taskArg())
	cmd("edit", "opens a task's TASK.md in your editor", nil, taskArg())
	cmd("cd", "prints a task's folder", nil, taskArg())
	attached := taskArg()
	attached.complete = tasksIn(model.InProgress)
	session := value([]string{"--session"}, "an earlier session: its id, or a unique start of one", func(a *commands.Args, v string) { a.Session = v })
	session.metavar, session.complete = "ID", taskSessions
	cmd("attach", "opens a task's session in this terminal", []*option{session}, attached)
	removed := taskArg()
	removed.help, removed.complete = "the task's exact name", taskFolders
	cmd("remove", "deletes a task", []*option{}, removed)
	starts := cmd("start", "starts a task", append([]*option{
		value([]string{"--account"}, "the account to start it on, such as claude-code:work", func(a *commands.Args, v string) { a.Account = v }).completes(accountNames),
		value([]string{"--work-dir"}, "the folder its session works in", func(a *commands.Args, v string) { a.WorkDir = v }).as("DIR").completes(anyFolder),
		noOpen("don't open the session once it starts"),
	}, recipe()...), taskArg())
	switches := cmd("switch", "moves a task to another account", append([]*option{noOpen("don't open the new session")}, recipe()...), taskArg(),
		&positional{name: "account", help: "the account to move it to, such as codex:work", complete: accountNames, set: func(a *commands.Args, vs []string) { a.Account = vs[0] }})
	restarts := cmd("restart", "stops a task's session and resumes it", append([]*option{
		flag([]string{"--fresh"}, "start a new session instead of resuming this one", func(a *commands.Args) { a.Fresh = true }),
		noOpen("don't open the session"),
	}, recipe()...), taskArg())
	cmd("finish", "marks a task done", append([]*option{
		flag([]string{"--force"}, "finish even when the check_finish step refuses", func(a *commands.Args) { a.Force = true }),
		keepSession(),
	}, recipe()...), taskArg())
	reopens := cmd("reopen", "takes a done task back to in progress", append([]*option{
		flag([]string{"--fresh"}, "start a new session, and stop the last one if it still runs", func(a *commands.Args) { a.Fresh = true }),
		noOpen("don't open the session"),
	}, recipe()...), taskArg())
	cmd("restore", "brings back sessions that stopped", []*option{},
		&positional{name: "task", nargs: "*", help: "task name, or a unique start of one", complete: taskNames, set: func(a *commands.Args, vs []string) { a.Tasks = vs }})
	cmd("reset", "puts a task back in to do", append([]*option{keepSession()}, recipe()...), taskArg())
	view := value([]string{"--view"}, "show this view instead of default_view", func(a *commands.Args, v string) { a.View = v })
	view.metavar, view.complete = "NAME", viewNames
	cmd("status", "prints the dashboard", []*option{
		view,
		flag([]string{"--live"}, "redraw whenever the dashboard changes, until Ctrl-C", func(a *commands.Args) { a.Live = true }),
		checked([]string{"--interval"}, "check this often, such as 30s or 15m, which turns on --live (default: the view's interval, or 30s)", func(v string) error {
			_, err := config.ParseDuration(v)
			return err
		}, func(a *commands.Args, v string) { a.Interval = &v }).as("DURATION").completes(nothing),
	})
	cmd("accounts", "shows each account's usage and limits", []*option{
		flag([]string{"--refresh"}, "read usage now instead of reusing the last read", func(a *commands.Args) { a.Refresh = true }),
	})
	tail := &option{flags: []string{"--tail"}, value: true, metavar: "N", complete: nothing, help: "print the last N events (default 20)", set: func(a *commands.Args, v string) error {
		n, err := pyInt(v)
		if err == nil && n < 0 {
			return errors.New("must be 0 or more")
		}
		a.Tail = &n
		return err
	}}
	cmd("events", "prints the event log", []*option{
		tail,
		value([]string{"--task"}, "print only this task's events, even after it was removed", func(a *commands.Args, v string) { a.Task = v }).completes(taskNames),
		flag([]string{"--follow"}, "then print new events as they come, or only new ones with --tail 0", func(a *commands.Args) { a.Follow = true }),
	})
	cmd("watch", "watches for usage limits and stopped sessions", []*option{
		flag([]string{"--once"}, "check once and stop", func(a *commands.Args) { a.Once = true }),
	})
	cmd("init", "writes a starter config", []*option{
		flag([]string{"--force"}, "replace an existing config", func(a *commands.Args) { a.Force = true }),
	})
	cmd("doctor", "checks your setup, or one task's TASK.md", nil,
		&positional{name: "task", nargs: "?", help: "check only this task's TASK.md", complete: taskNames, set: func(a *commands.Args, vs []string) {
			if len(vs) > 0 {
				a.Task = vs[0]
			}
		}})
	cmd("config", "prints your config", []*option{
		flag([]string{"--path"}, "print the config file's path", func(a *commands.Args) { a.Path = true }),
		flag([]string{"--edit"}, "open the config in $EDITOR", func(a *commands.Args) { a.Edit = true }),
	})
	var recipes *parser
	dir := value([]string{"--dir"}, "make it in this folder, not your recipes folder", func(a *commands.Args, v string) { a.Dir = v }).as("DIR").completes(anyFolder)
	dir.only = []string{"new"}
	recipes = cmd("recipe", "lists, shows or creates recipes", []*option{dir},
		&positional{name: "action", help: "list, show or new", choices: []allowed{
			{"list", "lists every recipe with its description", "[<cookbook>]"},
			{"show", "shows what a recipe would run", "<name>"},
			{"new", "creates a recipe", "<name>"},
		}, set: func(a *commands.Args, vs []string) { a.Action = vs[0] }},
		&positional{name: "name", nargs: "?", help: "for show: a recipe, or <cookbook>/<recipe>. For list: a cookbook. For new: a name", complete: recipeArg, set: func(a *commands.Args, vs []string) {
			switch {
			case (a.Action == "show" || a.Action == "new") && len(vs) == 0:
				recipes.require(recipes.pos[1])
			case len(vs) > 0:
				a.Name = vs[0]
			}
		}},
	)
	var books *parser
	force := flag([]string{"-f", "--force"}, "delete it even when its recipes are in use", func(a *commands.Args) { a.Force = true })
	force.only = []string{"remove"}
	bookActions := []allowed{
		{"add", "installs a cookbook", "<repo> [<name>]"},
		{"update", "updates cookbooks", "[<name>...]"},
		{"remove", "deletes a cookbook", "<name>"},
		{"check", "checks a cookbook before you share it", "[<folder>] [<name>]"},
	}
	books = cmd("cookbook", "installs, updates, deletes or checks cookbooks", []*option{force},
		&positional{name: "action", help: "add, update, remove or check", choices: bookActions, set: func(a *commands.Args, vs []string) { a.Action = vs[0] }},
		&positional{name: "arg", nargs: "*", help: "the arguments its action takes", complete: cookbookArg,
			set: func(a *commands.Args, vs []string) {
				if most := map[string]int{"add": 2, "remove": 1, "check": 2}[a.Action]; most > 0 && len(vs) > most {
					books.fail("unrecognized arguments: %s", strings.Join(vs[most:], " "))
				}
				switch {
				case a.Action == "add" && len(vs) > 0:
					a.Repo, vs = vs[0], vs[1:]
				case a.Action == "check" && len(vs) > 0:
					a.Folder, vs = vs[0], vs[1:]
				}
				if len(vs) > 0 {
					a.Cookbooks = vs
				}
			}},
	)
	cmd("completion", "prints a tab-completion script", nil,
		&positional{name: "shell", help: "fish or zsh", choices: []allowed{{value: "fish", help: "for fish"}, {value: "zsh", help: "for zsh"}},
			set: func(a *commands.Args, vs []string) { a.Shell = vs[0] }})
	const toHarness = "arguments for the harness, passed as they are"
	starts.harness, switches.harness, restarts.harness, reopens.harness = toHarness, toHarness, toHarness, toHarness
	news.harness = toHarness + ", with --start"
	main.subs = subs
	return main, subs
}

func (p *parser) command() string { return strings.TrimPrefix(p.prog, "barn ") }

// find is the parser whose name or alias is word, or nil.
func find(subs []*parser, word string) *parser {
	for _, p := range subs {
		if p.command() == word || contains(p.aliases, word) {
			return p
		}
	}
	return nil
}

func names(subs []*parser) []string {
	var out []string
	for _, p := range subs {
		out = append(out, p.command())
		out = append(out, p.aliases...)
	}
	return out
}

// allWords is whether p's leftover args are one or more words and no options.
func allWords(p *parser, args []string) bool {
	for _, arg := range args {
		if _, _, _, _, isOpt := p.lookup(arg); isOpt {
			return false
		}
	}
	return len(args) > 0
}

// parseArgs is parse_args: it fills a, or panics with usageError or exit.
func parseArgs(a *commands.Args, argv []string, out io.Writer) {
	main, subs := buildParsers(out)
	main.opts[1].set = func(*commands.Args, string) error {
		fmt.Fprintf(out, "barn %s\n", Version)
		panic(exit{})
	}
	var extras []string
	for i := 0; i < len(argv); i++ {
		o, _, explicit, has, isOpt := main.lookup(argv[i])
		switch {
		case !isOpt:
			sub := find(subs, argv[i])
			if sub == nil {
				main.fail("argument <command>: invalid choice: '%s' (choose from %s)", argv[i], strings.Join(names(subs), ", "))
			}
			a.Command = argv[i]
			left := sub.parse(a, argv[i+1:])
			if a.Command == "new" && (allWords(sub, left) || a.Text != "" && len(strings.Fields(a.Name)) > 1) {
				sub.fail(`quote the text, as in barn new fix-login "Fix the login redirect"`)
			}
			extras = append(extras, left...)
			if a.Command == "new" && !a.Start {
				for _, given := range []struct {
					flag string
					set  bool
				}{{"--account", a.Account != ""}, {"--work-dir", a.WorkDir != ""}, {"--no-open", a.NoOpen}} {
					if given.set {
						sub.fail("argument %s: not allowed without argument --start", given.flag)
					}
				}
			}
			if a.Command == "new" {
				seen := map[string]bool{}
				for _, kv := range a.Sets {
					key, _, _ := strings.Cut(kv, "=")
					if seen[key] {
						sub.fail("argument --set: %s is set twice", key)
					}
					seen[key] = true
				}
			}
			if a.Command == "status" && a.JSON {
				for _, given := range []struct {
					flag string
					set  bool
				}{{"--view", a.View != ""}, {"--live", a.Live}, {"--interval", a.Interval != nil}} {
					if given.set {
						sub.fail("argument %s: not allowed with argument --json", given.flag)
					}
				}
			}
			for _, o := range sub.given {
				if len(o.only) > 0 && !contains(o.only, a.Action) {
					sub.fail("argument %s: not allowed with action %s", o.name(), a.Action)
				}
			}
			if a.Command == "cookbook" {
				switch {
				case a.Action == "add" && a.Repo == "":
					sub.fail("the following arguments are required: repo")
				case a.Action == "remove" && len(a.Cookbooks) == 0:
					sub.fail("the following arguments are required: name")
				}
			}
			i = len(argv)
		case o == nil:
			extras = append(extras, argv[i])
		case !o.value && has:
			main.fail("argument %s: ignored explicit argument '%s'", o.name(), explicit)
		case !o.value:
			main.apply(a, o, "")
		case has:
			main.apply(a, o, explicit)
		default:
			if i+1 >= len(argv) {
				main.fail("argument %s: expected one argument", o.name())
			}
			if _, _, _, _, nextOpt := main.lookup(argv[i+1]); nextOpt {
				main.fail("argument %s: expected one argument", o.name())
			}
			main.apply(a, o, argv[i+1])
			i++
		}
	}
	if len(extras) > 0 {
		main.fail("unrecognized arguments: %s", strings.Join(extras, " "))
	}
}

// Main runs barn with argv (without the program name) and returns the exit code.
func Main(argv []string, stdin io.Reader, stdout, stderr io.Writer) (code int) {
	if len(argv) > 0 && argv[0] == completeCommand {
		return complete(argv[1:], stdout)
	}
	var harnessArgs []string
	for i, arg := range argv {
		if arg == "--" {
			argv, harnessArgs = argv[:i], argv[i+1:]
			break
		}
	}
	out := &pipeGuard{w: stdout}
	terminal := stderr
	stderr = &printable{w: stderr}
	oldStderr := errs.Stderr
	errs.Stderr = stderr
	defer func() { errs.Stderr = oldStderr }()
	a := &commands.Args{Stdin: stdin, Stdout: out, Stderr: stderr}
	done, bad := parse(a, argv, out)
	if done {
		return 0
	}
	if bad != nil {
		switch code, next := pickMissing(a, argv, harnessArgs, bad, stdin, terminal); next {
		case picked:
		case stopped:
			return code
		default:
			bad.print(stderr)
			return 2
		}
	}
	command := a.Command
	if command == "" {
		command = defaultCommand
	}
	if !a.JSON && (command != "cd" || isTerminal(stdout)) {
		out.w = &printable{w: stdout}
	}
	if !a.JSON {
		a.Width = width(stdout)
		if styled(stdout) {
			a.Styled = &pipeGuard{w: stdout}
		}
		if isTerminal(stdout) && os.Getenv("TERM") != "dumb" {
			a.Screen = &pipeGuard{w: stdout}
		}
	}
	a.Command = command
	a.HarnessArgs = harnessArgs
	if len(harnessArgs) > 0 && !takesArgs(command, a.Start) {
		return usageFail(stderr, command, "takes no args after --")
	}
	run, ok := Commands[command]
	if !ok {
		fmt.Fprintf(stderr, "barn: %s isn't built yet\n", command)
		return 1
	}

	pipes := make(chan os.Signal, 1)
	signal.Notify(pipes, syscall.SIGPIPE)
	defer signal.Stop(pipes)
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		if _, broken := r.(brokenPipe); broken {
			code = 0
			return
		}
		code = fail(a, stderr, errs.New("E000", fmt.Sprintf("panic: %v", r)))
	}()
	code, err := run(a)
	if out.broken {
		return 0
	}
	if err != nil {
		var bad interface {
			error
			Usage() string
		}
		if errors.As(err, &bad) {
			return usageFail(stderr, command, bad.Usage())
		}
		return fail(a, stderr, errs.Of(err))
	}
	return code
}

// parse fills a from argv. done means it printed --help or --version on out. bad is a usage error.
func parse(a *commands.Args, argv []string, out io.Writer) (done bool, bad *usageError) {
	defer func() {
		switch r := recover().(type) {
		case nil:
		case exit:
			done = true
		case usageError:
			bad = &r
		default:
			panic(r)
		}
	}()
	parseArgs(a, argv, out)
	return false, nil
}

// usageFail prints command's usage and message as a bad argument does, and returns exit code 2.
func usageFail(stderr io.Writer, command, message string) int {
	_, subs := buildParsers(io.Discard)
	for _, p := range subs {
		if p.prog == "barn "+command {
			fmt.Fprintln(stderr, p.usage())
			break
		}
	}
	fmt.Fprintf(stderr, "barn %s: error: %s\n", command, message)
	return 2
}

func fail(a *commands.Args, stderr io.Writer, e *errs.Error) int {
	fmt.Fprintf(stderr, "barn: %s %s\n", e.Code, e.Message)
	jsonError(a, e)
	return 1
}

func jsonError(a *commands.Args, e *errs.Error) {
	if a.JSON {
		data := model.NewDict("api_version", commands.ApiVersion, "error", model.NewDict("code", e.Code, "message", e.Message))
		fmt.Fprintln(a.Stdout, model.Dumps(data))
	}
}

type brokenPipe struct{}

// pipeGuard is stdout. Once a write finds the reader gone, the command stops and barn exits 0, quietly.
type pipeGuard struct {
	w      io.Writer
	broken bool
}

func (g *pipeGuard) Write(b []byte) (int, error) {
	if g.broken {
		panic(brokenPipe{})
	}
	n, err := g.w.Write(b)
	if errors.Is(err, syscall.EPIPE) {
		g.broken = true
		panic(brokenPipe{})
	}
	return n, err
}

// setKeyName is a key --set takes: one a recipe's match can name.
var setKeyName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// checkSet checks a --set value: KEY=VALUE on one line, with a key a recipe's match can name, and not a near miss of
// a key Barn reads, such as workdir for work_dir.
func checkSet(v string) error {
	key, value, ok := strings.Cut(v, "=")
	switch {
	case !ok || key == "":
		return errors.New("write KEY=VALUE, such as repo=web")
	case !setKeyName.MatchString(key):
		return fmt.Errorf("%q isn't a key: use letters, digits, - and _", key)
	case store.NearKey(key) != "":
		return fmt.Errorf("unknown key %s (did you mean %s?)", key, store.NearKey(key))
	case value == "":
		return fmt.Errorf("%s needs a value", key)
	case strings.ContainsAny(value, "\r\n"):
		return fmt.Errorf("%s's value must be one line", key)
	}
	return nil
}
