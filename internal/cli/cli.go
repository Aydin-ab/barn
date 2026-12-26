// Package cli is barn's command line: every command and its flags. Each command's body lives in internal/commands.
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/commands"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/hooks"
	"github.com/Aydin-ab/barn/internal/model"
)

// Version is Barn's version, in semver.
const Version = "0.1.0"

// Commands maps each command to its function.
var Commands = map[string]commands.Func{
	"new":      commands.New,
	"list":     commands.List,
	"show":     commands.Show,
	"cd":       commands.Cd,
	"validate": commands.Validate,
	"rm":       commands.Rm,
	"start":    commands.Start,
	"attach":   commands.Attach,
	"switch":   commands.Switch,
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
var TakesArgs = map[string]bool{"start": true, "switch": true, "reopen": true}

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

// checked is a value option whose value must pass check; a value that doesn't is a usage error, with the
// command's usage line.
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

func choice(names []string, choices []string, set func(a *commands.Args, v string)) *option {
	o := value(names, "", set)
	o.choices = choices
	return o
}

// completes sets what a tab offers for o's value, and returns o.
func (o *option) completes(c completer) *option {
	o.complete = c
	return o
}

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
		flag([]string{"--json"}, "print one JSON object", func(a *commands.Args) { a.JSON = true }),
		value([]string{"--config"}, "config file (default: BARN_CONFIG, then XDG)", func(a *commands.Args, v string) { a.Config = v }).completes(anyFile),
	}}
	var subs []*parser
	cmd := func(name, help string, opts []*option, pos ...*positional) *parser {
		common := []*option{
			helpOption(),
			flag([]string{"--json"}, "print one JSON object", func(a *commands.Args) { a.JSON = true }),
			value([]string{"--config"}, "config file (default: BARN_CONFIG, then XDG)", func(a *commands.Args, v string) { a.Config = v }).completes(anyFile),
		}
		p := &parser{out: out, prog: "barn " + name, help: help, opts: append(common, opts...), pos: pos}
		subs = append(subs, p)
		return p
	}
	noOpen := func(help string) *option {
		return flag([]string{"--no-open"}, help, func(a *commands.Args) { a.NoOpen = true })
	}
	vars := func() *option {
		o := &option{flags: []string{"--var"}, value: true, metavar: "KEY=VALUE", repeat: true, complete: varKeys, help: "a value for this command's handlers: $BARN_VAR_KEY, or vars on stdin (repeatable)",
			set: func(a *commands.Args, v string) error {
				key, val, ok := strings.Cut(v, "=")
				if !ok || !hooks.ValidVarKey(key) {
					return fmt.Errorf("invalid value: '%s' (want KEY=VALUE, KEY of a-z, 0-9 and _)", v)
				}
				if a.Vars == nil {
					a.Vars = model.NewDict()
				}
				a.Vars.Set(key, val)
				return nil
			}}
		return o
	}
	recipe := func() []*option {
		pick := value([]string{"--recipe"}, "use this recipe too (repeatable)", func(a *commands.Args, v string) { a.Recipes = append(a.Recipes, v) })
		drop := value([]string{"--no-recipe"}, "leave out this default recipe (repeatable)", func(a *commands.Args, v string) { a.NoRecipes = append(a.NoRecipes, v) })
		for _, o := range []*option{pick, drop} {
			o.metavar, o.repeat, o.complete = "NAME", true, recipeNames
		}
		return []*option{pick, drop}
	}
	keepSession := func() *option {
		return flag([]string{"--keep-session"}, "leave the session running", func(a *commands.Args) { a.KeepSession = true })
	}

	news := cmd("new", "runs the intake step, which creates the task's folder", append([]*option{
		flag([]string{"--start"}, "start the task once it is created", func(a *commands.Args) { a.Start = true }),
		value([]string{"--account"}, "harness:account, with --start", func(a *commands.Args, v string) { a.Account = v }).completes(accountNames),
		value([]string{"--work-dir"}, "folder the session works in, with --start", func(a *commands.Args, v string) { a.WorkDir = v }).completes(anyFolder),
		noOpen("don't open the session, with --start"),
		vars(),
	}, recipe()...),
		&positional{name: "name", complete: nothing, set: func(a *commands.Args, vs []string) { a.Name = vs[0] }},
		&positional{name: "text", nargs: "?", help: "what the task is, in quotes", complete: nothing, set: func(a *commands.Args, vs []string) {
			if len(vs) > 0 {
				a.Text = vs[0]
			}
		}},
	)
	which := func(all string) []*option {
		return []*option{
			flag([]string{"--all"}, all, func(a *commands.Args) { a.All = true }),
			choice([]string{"--status"}, statuses, func(a *commands.Args, v string) { a.Status = v }),
		}
	}
	cmd("list", "lists to do and in progress; --all adds done", which("include done tasks")).aliases = []string{"ls"}
	cmd("show", "shows TASK.md, plus status, account, folder, time since start, sessions and recipes in effect", nil, taskArg())
	cmd("cd", "prints the folder's path, for cd \"$(barn cd x)\"", nil, taskArg())
	attached := taskArg()
	attached.complete = tasksIn(model.InProgress)
	session := value([]string{"--session"}, "an earlier session: its id, or a unique start of one", func(a *commands.Args, v string) { a.Session = v })
	session.metavar, session.complete = "ID", taskSessions
	cmd("attach", "opens the task's current session here, or an earlier one with --session", []*option{session}, attached)
	cmd("validate", "checks TASK.md in to do and in progress; --all adds done; or one task's", which("check done tasks too"),
		&positional{name: "task", nargs: "?", complete: taskNames, set: func(a *commands.Args, vs []string) {
			if len(vs) > 0 {
				a.Task = vs[0]
			}
		}})
	removed := taskArg()
	removed.complete = taskFolders
	cmd("rm", "deletes a task from to do or done", []*option{}, removed)
	starts := cmd("start", "to do → in progress: steps choose, launch, setup, prompt; launches; then open", append([]*option{
		value([]string{"--account"}, "harness:account", func(a *commands.Args, v string) { a.Account = v }).completes(accountNames),
		value([]string{"--work-dir"}, "folder the session works in", func(a *commands.Args, v string) { a.WorkDir = v }).completes(anyFolder),
		noOpen("don't open the session after launching it"),
		vars(),
	}, recipe()...), taskArg())
	switches := cmd("switch", "stays in progress: handoff, stops the current session if it can, launches on the account in the same folder", append([]*option{noOpen(""), vars()}, recipe()...), taskArg(),
		&positional{name: "account", help: "harness:account", complete: accountNames, set: func(a *commands.Args, vs []string) { a.Account = vs[0] }})
	cmd("finish", "in progress → done: finish step; stops the current session unless --keep-session; then the move", append([]*option{
		flag([]string{"--force"}, "finish even when the finish step fails", func(a *commands.Args) { a.Force = true }),
		keepSession(),
		vars(),
	}, recipe()...), taskArg())
	reopens := cmd("reopen", "done → in progress: resumes the last session with the handoff prompt where it can; else, or with --fresh, a new one", append([]*option{
		flag([]string{"--fresh"}, "a new session instead of resuming the last one", func(a *commands.Args) { a.Fresh = true }),
		noOpen(""),
		vars(),
	}, recipe()...), taskArg())
	cmd("restore", "stays in progress: resumes each session that stopped, such as after a reboot; names limit it to those tasks", []*option{vars()},
		&positional{name: "task", nargs: "*", help: "task name, or a unique start of one", complete: taskNames, set: func(a *commands.Args, vs []string) { a.Tasks = vs }})
	cmd("reset", "in progress → to do: stops the current session as finish does, unless --keep-session", append([]*option{keepSession(), vars()}, recipe()...), taskArg())
	view := value([]string{"--view"}, "show this view (default: default_view)", func(a *commands.Args, v string) { a.View = v })
	view.metavar, view.complete = "NAME", viewNames
	cmd("status", "the dashboard: In progress, To do, Done, Accounts", []*option{
		view,
		flag([]string{"--live"}, "redraw until Ctrl-C", func(a *commands.Args) { a.Live = true }),
		checked([]string{"--interval"}, "redraw this often, as --live: 30s, 15m (default: the view's interval, or 30s)", func(v string) error {
			_, err := config.ParseDuration(v)
			return err
		}, func(a *commands.Args, v string) { a.Interval = &v }).completes(nothing),
	})
	cmd("accounts", "each account: installed, signed in, usage and limits; --refresh skips the cache", []*option{
		flag([]string{"--refresh"}, "read usage now instead of using the cache", func(a *commands.Args) { a.Refresh = true }),
	})
	tail := &option{flags: []string{"--tail"}, value: true, metavar: "N", complete: nothing, help: "the last N (default 20, or all of them with --since or --until)", set: func(a *commands.Args, v string) error {
		n, err := pyInt(v)
		if err == nil && n < 0 {
			return errors.New("must be 0 or more")
		}
		a.Tail = &n
		return err
	}}
	when := func(name, help string, set func(a *commands.Args, at time.Time)) *option {
		return &option{flags: []string{name}, value: true, metavar: "WHEN", complete: nothing, help: help, set: func(a *commands.Args, v string) error {
			at, err := parseWhen(v)
			if err == nil {
				set(a, at)
			}
			return err
		}}
	}
	cmd("events", "the event log, newest last", []*option{
		tail,
		when("--since", "from WHEN on: "+whenForms, func(a *commands.Args, at time.Time) { a.Since = at }),
		when("--until", "before WHEN", func(a *commands.Args, at time.Time) { a.Until = at }),
		value([]string{"--kind"}, "", func(a *commands.Args, v string) { a.Kind = v }).completes(eventKinds),
		value([]string{"--task"}, "", func(a *commands.Args, v string) { a.Task = v }).completes(taskNames),
		flag([]string{"--follow"}, "keep printing new events", func(a *commands.Args) { a.Follow = true }),
	})
	cmd("watch", "polls each account's harness events, logs them and runs their handlers", []*option{
		flag([]string{"--once"}, "", func(a *commands.Args) { a.Once = true }),
		checked([]string{"--interval"}, "30s, 15m, 2h40m (default: [watch] interval, or 60s)", func(v string) error {
			_, err := config.ParseDuration(v)
			return err
		}, func(a *commands.Args, v string) { a.Interval = &v }).completes(nothing),
	})
	cmd("init", "writes a starter config and makes the tasks folder", []*option{
		flag([]string{"--force"}, "overwrite an existing config", func(a *commands.Args) { a.Force = true }),
	})
	cmd("doctor", "checks config, tasks folder, accounts, handlers, recipes, views and every TASK.md", nil)
	cmd("config", "prints the effective config, its path or its JSON Schema, or opens it in $EDITOR", []*option{
		flag([]string{"--path"}, "print the config file's path", func(a *commands.Args) { a.Path = true }),
		flag([]string{"--edit"}, "open the config in $EDITOR", func(a *commands.Args) { a.Edit = true }),
		flag([]string{"--schema"}, "print the JSON Schema of config.toml, for editors", func(a *commands.Args) { a.Schema = true }),
	})
	var recipes *parser
	recipes = cmd("recipe", "recipe show <name>: prints a recipe as it would run, running nothing; recipe schema: prints recipe.toml's JSON Schema", nil,
		&positional{name: "action", help: "show or schema", choices: []allowed{
			{"show", "prints a recipe as it would run, running nothing"},
			{"schema", "prints the JSON Schema of recipe.toml, for editors"},
		}, set: func(a *commands.Args, vs []string) { a.Action = vs[0] }},
		&positional{name: "name", nargs: "?", help: "for show: recipe name, or <cookbook>/<recipe>", complete: shownRecipe, set: func(a *commands.Args, vs []string) {
			switch {
			case a.Action == "show" && len(vs) == 0:
				recipes.require(recipes.pos[1])
			case a.Action == "schema" && len(vs) > 0:
				recipes.fail("argument name: not allowed with action schema")
			case len(vs) > 0:
				a.Name = vs[0]
			}
		}},
	)
	var books *parser
	books = cmd("cookbook", "cookbook add <repo> [<name>]: clones a cookbook; cookbook update [<name>...]: pulls cookbooks; cookbook rm <name>: deletes one", []*option{
		flag([]string{"-f", "--force"}, "for rm: even when its recipes are in use", func(a *commands.Args) { a.Force = true }),
	},
		&positional{name: "action", help: "add, update or rm", choices: []allowed{
			{"add", "clones a cookbook into your cookbooks folder"},
			{"update", "pulls each cookbook, or the ones named"},
			{"rm", "deletes a cookbook"},
		}, set: func(a *commands.Args, vs []string) { a.Action = vs[0] }},
		&positional{name: "arg", nargs: "*", help: "add: <repo> [<name>]; update: [<name>...]; rm: <name>", complete: cookbookArg,
			set: func(a *commands.Args, vs []string) {
				if most := map[string]int{"add": 2, "rm": 1}[a.Action]; most > 0 && len(vs) > most {
					books.fail("unrecognized arguments: %s", strings.Join(vs[most:], " "))
				}
				if a.Action == "add" && len(vs) > 0 {
					a.Repo, vs = vs[0], vs[1:]
				}
				if len(vs) > 0 {
					a.Cookbooks = vs
				}
			}},
	)
	cmd("completion", "prints the tab completion script for a shell: fish or zsh", nil,
		&positional{name: "shell", help: "fish or zsh", choices: []allowed{{"fish", "for fish"}, {"zsh", "for zsh"}},
			set: func(a *commands.Args, vs []string) { a.Shell = vs[0] }})
	const toHarness = "args passed to the harness as they are"
	starts.harness, switches.harness, reopens.harness = toHarness, toHarness, toHarness
	news.harness = toHarness + ", with --start"
	main.subs = subs
	return main, subs
}

func (p *parser) command() string { return strings.TrimPrefix(p.prog, "barn ") }

// find is the parser of the command word names, by its name or an alias, or nil.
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

// allWords is whether args, the ones p left over, are some words and no options.
func allWords(p *parser, args []string) bool {
	for _, arg := range args {
		if _, _, _, _, isOpt := p.lookup(arg); isOpt {
			return false
		}
	}
	return len(args) > 0
}

const whenForms = "how long ago, such as 30m, 3d or 2h40m, or a time, such as 2026-12-20, 2026-12-20T14:30 or 2026-12-20T14:30:15+01:00"

// moment is a date, or a date and time with seconds, a fraction and a zone each optional; its group is the zone.
var moment = regexp.MustCompile(`^\d{4}-\d\d-\d\d(?:[T ]\d\d:\d\d(?::\d\d(?:\.\d+)?)?(Z|[+-]\d\d:\d\d)?)?$`)

var bareNumber = regexp.MustCompile(`^[0-9]+(?:\.[0-9]*)?$`)

// firstEpoch is the least bare number taken for an epoch time, in 2001; as seconds ago it would be over 31 years.
const firstEpoch = 1_000_000_000

// parseWhen is the time an event option names: a duration, that long ago, or a date, its midnight, or a date and
// time, each local without a zone.
func parseWhen(v string) (time.Time, error) {
	now := clock.Now()
	bad := fmt.Errorf("invalid value: '%s' (want %s)", v, whenForms)
	if m := moment.FindStringSubmatch(v); m != nil {
		at, err := model.FromIsoFormat(v)
		if err != nil {
			return time.Time{}, bad
		}
		if m[1] == "" {
			at = time.Date(at.Year(), at.Month(), at.Day(), at.Hour(), at.Minute(), at.Second(), at.Nanosecond(), now.Location())
		}
		return at, nil
	}
	if n, err := strconv.ParseFloat(v, 64); bareNumber.MatchString(v) && err == nil && n >= firstEpoch {
		return time.Time{}, fmt.Errorf("%s looks like an epoch time: give a date or timestamp, such as 2026-12-21T23:00:00Z, or a duration with a unit", v)
	}
	seconds, err := config.ParseDuration(v)
	if err != nil {
		return time.Time{}, bad
	}
	return now.Add(-time.Duration(seconds * float64(time.Second))), nil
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
			if a.Command == "cookbook" {
				switch {
				case a.Force && a.Action != "rm":
					sub.fail("argument -f/--force: not allowed with action %s", a.Action)
				case a.Action == "add" && a.Repo == "":
					sub.fail("the following arguments are required: repo")
				case a.Action == "rm" && len(a.Cookbooks) == 0:
					sub.fail("the following arguments are required: name")
				}
			}
			if a.Command == "validate" && a.Task != "" {
				switch {
				case a.Status != "":
					sub.fail("argument --status: not allowed with argument task")
				case a.All:
					sub.fail("argument --all: not allowed with argument task")
				}
			}
			if a.Command == "events" && a.Follow && !a.Until.IsZero() {
				sub.fail("argument --until: not allowed with argument --follow")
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
	switch command {
	case "ls":
		command = "list"
	case "":
		command = "status"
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

// parse fills a from argv. done is after --help or --version, which it printed on out; bad is a usage error.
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
