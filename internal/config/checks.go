package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/harness/registry"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// ownKinds are every task.* and barn.* event kind Barn raises. Other kinds are open: a harness can add its own.
var ownKinds = []string{"task.created", "task.started", "task.switched", "task.finished", "task.reopened",
	"task.restored", "task.restarted", "task.reset", "task.removed", "task.stopped", "barn.handler_failed"}

// EventKinds are the kinds Barn and its adapters raise.
func EventKinds() []string { return append(append([]string{}, ownKinds...), registry.EventKinds...) }

func isOwnKind(kind string) bool {
	return strings.HasPrefix(kind, "task.") || strings.HasPrefix(kind, "barn.")
}

// unknownKind refuses a task.* or barn.* event kind that Barn never raises.
func unknownKind(kind string) error {
	if !isOwnKind(kind) || contains(ownKinds, kind) {
		return nil
	}
	return problem(fmt.Sprintf("unknown event kind %s%s in [events]; Barn's kinds are %s",
		Repr(kind), errs.DidYouMean(kind, EventKinds()), strings.Join(ownKinds, ", ")))
}

// unknownAccount refuses an account at where that isn't under [accounts].
func (c *Config) unknownAccount(where, on string) error {
	if _, err := c.Account(on); err == nil {
		return nil
	}
	names := []string{}
	for _, a := range c.AllAccounts() {
		names = append(names, a.On())
	}
	defined := "none is defined"
	if len(names) > 0 {
		defined = "the accounts are " + strings.Join(names, ", ")
	}
	return problem(fmt.Sprintf("%s: no account %s%s under [accounts]; %s", where, Repr(on), likeAccount(on, names), defined))
}

// likeAccount suggests an account whose harness and name are each on's or close to it: compared whole, a short
// name would be close to every other on its harness.
func likeAccount(on string, names []string) string {
	harness, name, _ := strings.Cut(on, ":")
	like := func(a, b string) bool { return a == b || errs.DidYouMean(a, []string{b}) != "" }
	var close []string
	for _, known := range names {
		if h, n, _ := strings.Cut(known, ":"); like(harness, h) && like(name, n) {
			close = append(close, known)
		}
	}
	return errs.DidYouMean(on, close)
}

// reservedArg refuses a flag in args, the ones at where, that Barn sets itself on harness.
func reservedArg(where, harness string, args []string) error {
	if flag := registry.ReservedArg(harness, args); flag != "" {
		return problem(fmt.Sprintf("%s: %s is set by Barn; remove it", where, flag))
	}
	return nil
}

// expandOwn is args with a recipe's own values filled in, everything else as written.
func expandOwn(args []string, env map[string]string) []string {
	out := make([]string, len(args))
	for i, arg := range args {
		out[i] = run.Expand(arg, func(name string) (string, bool) { v, ok := env[name]; return v, ok })
	}
	return out
}

// place is where a handler is: the index of count handlers under key in the table steps or events.
type place struct {
	table, key   string
	index, count int
}

// String is the place as messages show it, such as steps.open_session or events."task.finished"[1].
func (p place) String() string {
	where := p.table + "." + tomlKey(p.key)
	if p.count > 1 {
		where += fmt.Sprintf("[%d]", p.index)
	}
	return where
}

// eachHandler calls f on every handler of steps and events, until f gives an error.
func eachHandler(steps, events *model.Dict, f func(at place, spec HandlerSpec) error) error {
	each := func(table, key string, specs []HandlerSpec) error {
		for i, spec := range specs {
			if err := f(place{table, key, i, len(specs)}, spec); err != nil {
				return err
			}
		}
		return nil
	}
	for _, it := range steps.Items() {
		if err := each("steps", fmt.Sprint(it.Key), it.Value.(RecipeStep).Handlers); err != nil {
			return err
		}
	}
	for _, it := range events.Items() {
		if err := each("events", fmt.Sprint(it.Key), it.Value.([]HandlerSpec)); err != nil {
			return err
		}
	}
	return nil
}

// pending reports whether an account still names an input with no value: the command that uses the recipe
// refuses it for the missing input.
func pending(on string) bool {
	for _, name := range run.Names(on) {
		if run.IsRecipeValue(name) {
			return true
		}
	}
	return false
}

// handlerAccount is the account spec names and the field that names it; "" for none, or for one still pending.
func handlerAccount(spec HandlerSpec) (field, on string) {
	switch {
	case spec.Kind == "switch_to":
		field, on = "switch_to", spec.Value
	case spec.Session != "":
		field, on = "account", spec.On
	}
	if pending(on) {
		return field, ""
	}
	return field, on
}

// sessionless are the event kinds whose handlers never have a task with a session: a new task has none yet, a
// removed one took its record along, and a limit and its reset are an account's.
var sessionless = []string{"task.created", "task.removed", "harness.limit", "harness.reset"}

// sessionProblem refuses a message at where that goes to a task session there never is.
func sessionProblem(where string, spec HandlerSpec) error {
	if spec.Session != "task" {
		return nil
	}
	return problem(fmt.Sprintf(`%s can't take session = %s: there's no task session there; write session = "new"`, where, Repr(spec.Session)))
}

// handlerArgsProblem refuses a message that starts a new session with args that set a flag Barn sets on its
// account's harness, or without an account on default_account's. A task's session can be on any harness, so its args are checked only
// when the handler runs.
func (c *Config) handlerArgsProblem(steps, events *model.Dict) error {
	return eachHandler(steps, events, func(at place, spec HandlerSpec) error {
		if spec.Session != "new" || pending(spec.On) {
			return nil
		}
		on := spec.On
		if on == "" {
			on = c.DefaultOn
		}
		harness, _, _ := strings.Cut(on, ":")
		return reservedArg(at.String()+".args", harness, expandOwn(spec.Args, spec.Env))
	})
}

// UndefinedAccount is E005 for the first account in r's handlers that isn't under [accounts]. It names the inputs
// the account is made of, and the config as the file to fix when the user set one of them.
func (c *Config) UndefinedAccount(r *Recipe) error {
	return eachHandler(r.Steps, r.Events, func(at place, spec HandlerSpec) error {
		field, on := handlerAccount(spec)
		if on == "" {
			return nil
		}
		where, path := at.String()+"."+field, filepath.Join(r.Dir, RecipeFile)
		inputs, yours := r.inputsIn(r.written(at, field))
		if len(inputs) > 0 {
			where += " (input " + strings.Join(inputs, ", ") + ")"
		}
		if yours {
			path = c.Path
		}
		if err := c.unknownAccount(where, on); err != nil {
			return errs.New("E005", "recipe "+r.Name+": "+message(err), path)
		}
		return nil
	})
}

// written is the field of the handler at as recipe.toml has it, before its inputs were filled in.
func (r *Recipe) written(at place, field string) string {
	table, _ := r.raw.Get(at.table).(*model.Dict)
	value := table.Get(at.key)
	if list, ok := value.([]any); ok {
		value = list[at.index]
	}
	handler, _ := value.(*model.Dict)
	s, _ := handler.Get(field).(string)
	return s
}

// inputsIn are the inputs s names, quoted, and whether the user set the value of one.
func (r *Recipe) inputsIn(s string) (names []string, yours bool) {
	refs := run.Names(s)
	for _, in := range r.Inputs {
		if contains(refs, "BARN_INPUT_"+strings.ToUpper(in.Name)) {
			names = append(names, Repr(in.Name))
			yours = yours || in.Source == "yours"
		}
	}
	return names, yours
}

// unknownSetting refuses a key of the table at where, such as [watch], that isn't one of known.
func unknownSetting(table *model.Dict, where string, known []string) error {
	for _, k := range table.Keys() {
		if key := fmt.Sprint(k); !contains(known, key) {
			return problem(fmt.Sprintf("unknown key %s%s in [%s]; it has %s",
				Repr(key), errs.DidYouMean(key, known), where, strings.Join(known, ", ")))
		}
	}
	return nil
}

// undeclaredValue refuses a key of the config's table for r that r doesn't declare.
func (c *Config) undeclaredValue(r *Recipe, values *model.Dict) error {
	names := make([]string, len(r.Inputs))
	for i, in := range r.Inputs {
		names[i] = in.Name
	}
	for _, k := range values.Keys() {
		key := fmt.Sprint(k)
		if r.declares(key) {
			continue
		}
		inputs := "it has no inputs"
		if len(names) > 0 {
			inputs = "its inputs are " + strings.Join(names, ", ")
		}
		return problem(fmt.Sprintf("[recipe.%s] sets %s%s, which %s doesn't declare in [inputs]; %s",
			Repr(r.Name), Repr(key), errs.DidYouMean(key, names), r.Name, inputs))
	}
	return nil
}

// inputRefs are r's inputs as its fields write them: $BARN_INPUT_<NAME>.
func (r *Recipe) inputRefs() []string {
	return inputRefs(r.Inputs)
}

// inputRefs are inputs as a command writes them: $BARN_INPUT_<NAME>.
func inputRefs(inputs []RecipeInput) []string {
	out := make([]string, len(inputs))
	for i, in := range inputs {
		out[i] = "$BARN_INPUT_" + strings.ToUpper(in.Name)
	}
	return out
}

// ShortestUsageInterval is the shortest time in seconds that a usage read is reused, since each read runs the harness.
const ShortestUsageInterval = 300

// Warnings are what barn doctor warns about in the config and every recipe that loads, besides RecipeWarnings:
// accounts that are one login, a #:schema line that names a local copy, args that may hold a secret, and an event
// kind nothing raises.
func (c *Config) Warnings() []string {
	out := append(c.sharedFolders(), c.localSchema()...)
	for _, it := range c.Harness.Items() {
		name := fmt.Sprint(it.Key)
		out = append(out, secrets("harness."+tomlKey(name)+".args", c.HarnessArgs(name))...)
	}
	out = append(out, handlerWarnings("", c.Steps, c.Events)...)
	for _, name := range c.FoundRecipes() {
		r, err := c.LoadRecipe(name, "recipes")
		if err != nil {
			continue
		}
		in := "recipe " + name + " "
		for _, it := range r.Args.Items() {
			out = append(out, secrets(in+"harness."+tomlKey(fmt.Sprint(it.Key))+".args", expandOwn(it.Value.([]string), r.Env()))...)
		}
		out = append(out, handlerWarnings(in, r.Steps, r.Events)...)
	}
	return out
}

func handlerWarnings(in string, steps, events *model.Dict) []string {
	var out []string
	_ = eachHandler(steps, events, func(at place, spec HandlerSpec) error {
		out = append(out, secrets(in+at.String()+".args", expandOwn(spec.Args, spec.Env))...)
		return nil
	})
	for _, k := range events.Keys() {
		kind := fmt.Sprint(k)
		if kind == "*" || isOwnKind(kind) || contains(registry.EventKinds, kind) {
			continue
		}
		out = append(out, fmt.Sprintf("%sevents.%s never runs: no harness raises %s%s", in, tomlKey(kind), Repr(kind),
			errs.DidYouMean(kind, EventKinds())))
	}
	return out
}

// localSchema warns about a #:schema line that names a local copy of the schema, which goes stale as Barn changes.
func (c *Config) localSchema() []string {
	data, err := os.ReadFile(c.Path)
	if err != nil {
		return nil
	}
	first, _, _ := strings.Cut(string(data), "\n")
	target, ok := strings.CutPrefix(strings.TrimSpace(first), "#:schema ")
	if !ok || strings.Contains(target, "://") {
		return nil
	}
	return []string{fmt.Sprintf("#:schema %s is a local copy, which goes stale as Barn changes: write #:schema %s", target, SchemaURL)}
}

// sharedFolders warns about the accounts of one harness that sign in with the same folder.
func (c *Config) sharedFolders() []string {
	var out []string
	for _, h := range c.Accounts.Items() {
		seen := map[string]bool{}
		all := h.Value.(*model.Dict).Items()
		for i, it := range all {
			first := it.Value.(model.Account)
			if seen[first.Name] {
				continue
			}
			same := []string{first.On()}
			for _, other := range all[i+1:] {
				if a := other.Value.(model.Account); sameFolder(first.ConfigDir, a.ConfigDir) {
					same = append(same, a.On())
					seen[a.Name] = true
				}
			}
			if len(same) > 1 {
				out = append(out, fmt.Sprintf("%s share the sign-in folder %s, so they're one login; give each its own folder",
					strings.Join(same, " and "), first.ConfigDir))
			}
		}
	}
	return out
}

func sameFolder(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

var (
	// secretFlag is a flag whose value is a secret, such as --api-key or --github-token.
	secretFlag = regexp.MustCompile(`(?i)^--?(?:[a-z0-9]+[-_])*(?:api[-_]?key|access[-_]?key|secret[-_]?key|secret|token|password|passwd)$`)
	// secretValue is a token in one of the forms services give them.
	secretValue = regexp.MustCompile(`(?:^|[^A-Za-z0-9])(?:sk-[A-Za-z0-9_-]{16,}|xai-[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|xox[abeoprs]-[A-Za-z0-9-]{10,}|AKIA[A-Z0-9]{16})`)
)

// looksSecret reports whether value holds a token rather than a path.
func looksSecret(value string) bool {
	if strings.Contains(value, "/") || strings.HasPrefix(value, "~") || strings.HasPrefix(value, ".") {
		return false
	}
	return strings.ContainsAny(secretValue.FindString(value), "0123456789")
}

// secrets warns about each of args, the ones at where, that may be a secret. It never shows the value.
func secrets(where string, args []string) []string {
	const why = "args show in the process list, so keep secrets out of them"
	var out []string
	for i := 0; i < len(args); i++ {
		flag, value, joined := strings.Cut(args[i], "=")
		switch {
		case secretFlag.MatchString(flag) && joined && value != "":
			out = append(out, fmt.Sprintf("%s gives %s a value: %s", where, flag, why))
		case secretFlag.MatchString(flag) && !joined && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-"):
			out = append(out, fmt.Sprintf("%s gives %s a value: %s", where, flag, why))
			i++
		case !joined && looksSecret(args[i]) || joined && looksSecret(value):
			out = append(out, fmt.Sprintf("%s[%d] looks like a secret: %s", where, i, why))
		}
	}
	return out
}
