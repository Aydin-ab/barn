// Package config is Barn's config: config.toml read into a Config, with every key optional.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"os/user"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/BurntSushi/toml"

	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/harness/registry"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// Steps are the steps a [steps] handler can replace, in the order a task meets them.
// hooks.Steps is this list; it lives here because config checks [steps] and hooks imports config.
var Steps = []string{"intake", "queue", "choose", "setup", "prompt", "open", "handoff", "on_limit", "finish"}

// keys are the config's top-level keys, in the Configuration reference's order.
var keys = []string{"tasks_dir", "state_dir", "cache_dir", "default_account", "recent_done", "accounts", "harness", "steps", "events",
	"recipes", "recipes_dir", "cookbooks_dir", "recipe", "watch"}

// HandlerSpec is one handler from config. Kind is "shell", "prompt" or "switch_to"; Value is the shell
// command, the prompt or "harness:account"; On is the harness:account a prompt handler launches on ("" for
// none); Args are a prompt handler's own arguments for its session, after the harness's. Session is where a prompt
// handler's prompt goes: "" for a new session, "task" for the task's current one or "fork" for a copy of it.
//
// On prompt and handoff it's the session's message: Skill is what it starts with ("" for none), and Kind is
// where its text comes from, "shell", "text" or "file" with Value the command, the text or the path, or
// "skill" when there's only the skill.
type HandlerSpec struct {
	Kind  string
	Value string
	On    string
	Args  []string
	// Session is never "new", which reads as "".
	Session string
	Skill   string
	// Env are a recipe's own values, from when it loaded: BARN_RECIPE and BARN_INPUT_<NAME>. A shell command gets
	// them as variables, a prompt, a text and a file path fill them in with the run's, args with the launch's, and
	// a skill takes only them.
	Env map[string]string
}

// Config is the config file as read. DefaultOn is default_account, "" when it isn't set.
//
// Accounts maps harness to a *model.Dict of account name to model.Account; Harness maps a name to its
// [harness.<name>] table as a *model.Dict; Steps maps a step to its RecipeStep; Events maps a kind, or "*",
// to []HandlerSpec. All keep the file's order. RecipesDir holds the recipes; Recipes are the default ones,
// in order. CookbooksDir holds the cookbooks, each a folder of recipes named <cookbook>/<recipe>.
type Config struct {
	Path         string
	TasksDir     string
	StateDir     string
	CacheDir     string
	DefaultOn    string
	RecentDone   int
	Accounts     *model.Dict
	Harness      *model.Dict
	Steps        *model.Dict
	Events       *model.Dict
	WatchEvery   float64
	WatchAuto    bool
	RecipesDir   string
	Recipes      []string
	CookbooksDir string
	Raw          *model.Dict
	loaded       map[string]*Recipe
	inputs       *model.Dict
	env          map[string]string
}

// Account is the account for "harness:account", or E007.
func (c *Config) Account(on string) (model.Account, error) {
	harness, name, err := model.ParseOn(on)
	if err != nil {
		return model.Account{}, err
	}
	named, _ := c.Accounts.Get(harness).(*model.Dict)
	found, ok := named.Get(name).(model.Account)
	if !ok {
		return model.Account{}, errs.New("E007", on)
	}
	return found, nil
}

// AllAccounts are every account, sorted by harness:account.
func (c *Config) AllAccounts() []model.Account {
	var out []model.Account
	for _, h := range c.Accounts.Items() {
		named, _ := h.Value.(*model.Dict)
		for _, a := range named.Items() {
			out = append(out, a.Value.(model.Account))
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].On() < out[j].On() })
	return out
}

// HarnessSettings is a copy of the [harness.<name>] table; empty when there's none.
func (c *Config) HarnessSettings(name string) map[string]any {
	out := map[string]any{}
	table, _ := c.Harness.Get(name).(*model.Dict)
	for _, it := range table.Items() {
		out[fmt.Sprint(it.Key)] = it.Value
	}
	return out
}

func getenv(env map[string]string, key string) string {
	if env == nil {
		return os.Getenv(key)
	}
	return env[key]
}

// ConfigPath is BARN_CONFIG, else $XDG_CONFIG_HOME/barn/config.toml, else ~/.config/barn/config.toml.
// A nil env reads the process environment.
func ConfigPath(env map[string]string) string {
	if v := getenv(env, "BARN_CONFIG"); v != "" {
		return expandUser(cleanPath(v))
	}
	if v := getenv(env, "XDG_CONFIG_HOME"); v != "" {
		return cleanPath(v + "/barn/config.toml")
	}
	return cleanPath(home(env) + "/.config/barn/config.toml")
}

// StateDir is $XDG_STATE_HOME/barn, else ~/.local/state/barn. A nil env reads the process environment.
func StateDir(env map[string]string) string {
	if v := getenv(env, "XDG_STATE_HOME"); v != "" {
		return cleanPath(v + "/barn")
	}
	return cleanPath(home(env) + "/.local/state/barn")
}

// CacheDir is $XDG_CACHE_HOME/barn, else ~/.cache/barn. A nil env reads the process environment.
func CacheDir(env map[string]string) string {
	if v := getenv(env, "XDG_CACHE_HOME"); v != "" {
		return cleanPath(v + "/barn")
	}
	return cleanPath(home(env) + "/.cache/barn")
}

func home(env map[string]string) string {
	if v := getenv(env, "HOME"); v != "" {
		return cleanPath(v)
	}
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		return h
	}
	if u, err := user.Current(); err == nil {
		return u.HomeDir
	}
	return "/"
}

// cleanPath normalizes a path as Python's Path does: no repeated slashes, no "." parts, no trailing slash.
func cleanPath(p string) string {
	if p == "" {
		return "."
	}
	abs := strings.HasPrefix(p, "/")
	var parts []string
	for _, part := range strings.Split(p, "/") {
		if part != "" && part != "." {
			parts = append(parts, part)
		}
	}
	joined := strings.Join(parts, "/")
	switch {
	case abs:
		lead := "/"
		if strings.HasPrefix(p, "//") && !strings.HasPrefix(p, "///") {
			lead = "//"
		}
		return lead + joined
	case joined == "":
		return "."
	}
	return joined
}

func expandUser(p string) string {
	if !strings.HasPrefix(p, "~") {
		return p
	}
	name, rest, _ := strings.Cut(p[1:], "/")
	var dir string
	if name == "" {
		dir = home(nil)
	} else if u, err := user.Lookup(name); err == nil {
		dir = u.HomeDir
	} else {
		return p
	}
	if rest == "" {
		return cleanPath(dir)
	}
	return cleanPath(dir + "/" + rest)
}

func expand(text string, env map[string]string) string {
	if text == "~" || strings.HasPrefix(text, "~/") {
		if len(text) <= 2 {
			return home(env)
		}
		return cleanPath(home(env) + "/" + text[2:])
	}
	return expandUser(cleanPath(text))
}

var envVar = regexp.MustCompile(`\$(\w+|\{[^}]*\})`)

// expandPath is a config path with its $VARS expanded, as Python's os.path.expandvars does (a variable that
// isn't set stays as written), then ~.
func expandPath(text string, env map[string]string) string {
	text = envVar.ReplaceAllStringFunc(text, func(m string) string {
		name := m[1:]
		if strings.HasPrefix(name, "{") {
			name = name[1 : len(name)-1]
		}
		if v, ok := lookupEnv(env, name); ok {
			return v
		}
		return m
	})
	return expand(text, env)
}

func lookupEnv(env map[string]string, name string) (string, bool) {
	if env == nil {
		return os.LookupEnv(name)
	}
	v, ok := env[name]
	return v, ok
}

var units = map[string]float64{"s": 1, "m": 60, "h": 3600, "d": 86400}

// unitOrder is the units largest first, the order a compound duration takes them in.
const unitOrder = "dhms"

// DurationForms are the ways to write a duration, for messages.
const DurationForms = "20s, 30m, 2h, 3d, 2h40m50s, or a number of seconds"

// longestDuration is the most seconds a time.Duration holds, about 292 years.
const longestDuration = float64(math.MaxInt64 / int64(time.Second))

// ParseDuration is seconds from "20s", "30m", "2h" or "3d", a decimal such as "1.5h" included, from several units
// such as "2h40m50s", or from a number of seconds. A string holds nothing else: no space, sign, _ or exponent.
func ParseDuration(value any) (float64, error) {
	bad := fmt.Errorf("not a duration: %s (write %s)", Repr(value), DurationForms)
	var seconds float64
	switch v := value.(type) {
	case int:
		seconds = float64(v)
	case int64:
		seconds = float64(v)
	case float64:
		seconds = v
	case string:
		if m := oneUnit.FindStringSubmatch(v); m != nil {
			// Digits alone can only be out of range, which gives +Inf.
			number, _ := strconv.ParseFloat(m[1], 64)
			unit, ok := units[strings.ToLower(m[2])]
			if !ok {
				unit = 1
			}
			seconds = number * unit
		} else {
			var ok bool
			if seconds, ok = compoundDuration(v); !ok {
				return 0, bad
			}
		}
	default:
		return 0, bad
	}
	if math.IsNaN(seconds) || math.Abs(seconds) > longestDuration {
		return 0, bad
	}
	if seconds <= 0 {
		return 0, fmt.Errorf("not a duration: %s (it must be more than 0: write %s)", Repr(value), DurationForms)
	}
	return seconds, nil
}

var (
	oneUnit      = regexp.MustCompile(`^([0-9]+\.?[0-9]*|\.[0-9]+)([dhmsDHMS]?)$`)
	compound     = regexp.MustCompile(`^(?:[0-9]+[dhms])+[0-9]*$`)
	compoundPart = regexp.MustCompile(`([0-9]+)([dhms]?)`)
)

// compoundDuration is seconds from whole numbers with units, largest first and each at most once. The last may
// drop its unit, which is then the one after the unit before it: 3h40 is 3h40m.
func compoundDuration(text string) (float64, bool) {
	text = strings.ToLower(text)
	if !compound.MatchString(text) {
		return 0, false
	}
	seconds, next := 0.0, 0
	for _, part := range compoundPart.FindAllStringSubmatch(text, -1) {
		at := next
		if part[2] != "" {
			at = strings.Index(unitOrder, part[2])
		}
		if at < next || at == len(unitOrder) {
			return 0, false
		}
		n, _ := strconv.ParseFloat(part[1], 64)
		seconds += n * units[unitOrder[at:at+1]]
		next = at + 1
	}
	return seconds, true
}

// problem is a problem in the config file, reported as E005 once the path is known.
type problem string

func (p problem) Error() string { return string(p) }

// oldField is a placeholder from before the values had one name each; ${...} isn't one.
var oldField = regexp.MustCompile(`(^|[^$])\{(task|path|on|session|text|link|attach|recipe|var\.[a-z0-9_]+|input\.[a-z0-9_]+)\}`)

// oldDollarField is an old placeholder after a literal $, as in ${var.budget}. The dot tells it from a shell
// variable, such as ${task}.
var oldDollarField = regexp.MustCompile(`\$\{((?:var|input)\.[a-z0-9_]+)\}`)

// renamed refuses s when it holds $BARN_ON or an old placeholder, naming the value to write instead.
func renamed(s string, inRecipe bool) error {
	for _, m := range oldAccount.FindAllString(s, -1) {
		if m != "$$" {
			return problem("$BARN_ON was renamed: write $BARN_ACCOUNT")
		}
	}
	if m := oldField.FindStringSubmatch(s); m != nil {
		return problem(fmt.Sprintf("{%s} was renamed: write %s", m[2], newName(m[2], inRecipe)))
	}
	return nil
}

// newName is the name to write for an old placeholder, saying so when it works only in a recipe and this isn't one.
func newName(field string, inRecipe bool) string {
	name := envName(field)
	if run.IsRecipeValue(name) && !inRecipe {
		return "$" + name + ", which works only in a recipe"
	}
	return "$" + name
}

// oldAccount is $BARN_ON as a prompt or a shell command writes it, ${BARN_ON%%:*} included; $$ comes first, so
// that $$BARN_ON isn't one.
var oldAccount = regexp.MustCompile(`\$\$|\$(?:\{[#!]?)?BARN_ON\b`)

// valuesProblem refuses an old placeholder in s, and a $BARN_ name that isn't one of Barn's values.
func valuesProblem(s string, inRecipe bool) error {
	if err := renamed(s, inRecipe); err != nil {
		return err
	}
	if m := oldDollarField.FindStringSubmatch(s); m != nil {
		return problem(fmt.Sprintf("${%s} was renamed: write %s; put $$ before it for a literal $", m[1], newName(m[1], inRecipe)))
	}
	for _, name := range run.Names(s) {
		if strings.HasPrefix(name, "BARN_") && !run.IsValue(name, inRecipe) {
			return problem(fmt.Sprintf("unknown $%s; the names are %s", name, run.ValueList(inRecipe)))
		}
	}
	return nil
}

// fieldsProblem refuses what a handler's fields can't hold: valuesProblem's, and in a field that's filled when
// the config loads, a value known only when a task runs. The shell reads a command's own names.
func fieldsProblem(handler *model.Dict, inRecipe bool) error {
	for _, it := range handler.Items() {
		key := fmt.Sprint(it.Key)
		values, isList := it.Value.([]any)
		if !isList {
			values = []any{it.Value}
		}
		for _, v := range values {
			s, ok := v.(string)
			if !ok {
				continue
			}
			if key == "shell" {
				if err := renamed(s, inRecipe); err != nil {
					return err
				}
				continue
			}
			if err := valuesProblem(s, inRecipe); err != nil {
				return err
			}
			if !contains(loadFields, key) {
				continue
			}
			for _, name := range run.Names(s) {
				switch {
				case run.IsRecipeValue(name):
				case key == "skill":
					return problem(fmt.Sprintf("skill takes no $%s: put it in text", name))
				case run.IsValue(name, false):
					return problem(fmt.Sprintf("%s takes no $%s: only a recipe's $BARN_RECIPE and $BARN_INPUT_<NAME>", key, name))
				}
			}
		}
	}
	return nil
}

// envName is the name of an old placeholder's value.
func envName(field string) string {
	if field == "path" {
		return "BARN_TASK_PATH"
	}
	if field == "on" {
		return "BARN_ACCOUNT"
	}
	if key, isVar := strings.CutPrefix(field, "var."); isVar {
		return "BARN_VAR_" + strings.ToUpper(key)
	}
	if key, isInput := strings.CutPrefix(field, "input."); isInput {
		return "BARN_INPUT_" + strings.ToUpper(key)
	}
	return "BARN_" + strings.ToUpper(field)
}

func handler(value any) (HandlerSpec, error) {
	switch v := value.(type) {
	case string:
		return HandlerSpec{}, stringHandler(v)
	case *model.Dict:
		if v.Has("skill") || v.Has("text") || v.Has("file") {
			return HandlerSpec{}, problem("bad handler " + Repr(value) + ": skill, text and file work only on the prompt and handoff steps")
		}
		if s, ok := v.Get("python").(string); ok && v.Len() == 1 {
			module, _, _ := strings.Cut(s, ":")
			return HandlerSpec{}, problem(fmt.Sprintf(
				"bad handler %s: python handlers were removed; run it as a shell handler, such as { shell = %s }",
				Repr(value), Repr("python3 -m "+module)))
		}
		for _, kind := range []string{"shell", "switch_to"} {
			if !v.Has(kind) {
				continue
			}
			s, ok := v.Get(kind).(string)
			if v.Len() != 1 || !ok {
				return HandlerSpec{}, badHandler(value)
			}
			if kind == "switch_to" {
				if _, _, err := model.ParseOn(s); err != nil {
					return HandlerSpec{}, err
				}
			}
			return HandlerSpec{Kind: kind, Value: s}, nil
		}
		if v.Has("python") {
			return HandlerSpec{}, badHandler(value)
		}
		if v.Has("prompt") && v.Has("on") {
			return HandlerSpec{}, problem("a prompt handler's on was renamed: write account")
		}
		prompt, ok := v.Get("prompt").(string)
		extra := false
		for _, k := range v.Keys() {
			if k != "prompt" && k != "account" && k != "args" && k != "session" {
				extra = true
			}
		}
		if ok && !extra {
			spec := HandlerSpec{Kind: "prompt", Value: prompt}
			args, err := argsList(v, "")
			if err != nil {
				return HandlerSpec{}, badHandler(value)
			}
			spec.Args = args
			if spec.Session, err = promptSession(v); err != nil {
				return HandlerSpec{}, err
			}
			if on, has := v.Lookup("account"); has {
				s, isStr := on.(string)
				if !isStr {
					return HandlerSpec{}, problem("bad handler " + Repr(value))
				}
				if _, _, err := model.ParseOn(s); err != nil {
					return HandlerSpec{}, err
				}
				spec.On = s
			}
			return spec, nil
		}
	}
	return HandlerSpec{}, badHandler(value)
}

// promptSession is a prompt handler's session, "" for a new one. The other two run on the task's account, so they
// take no account.
func promptSession(d *model.Dict) (string, error) {
	value, has := d.Lookup("session")
	if !has || value == "new" {
		return "", nil
	}
	if value != "task" && value != "fork" {
		return "", problem(fmt.Sprintf(`a prompt handler's session is %s: write "new", "task" or "fork"`, Repr(value)))
	}
	session := value.(string)
	if d.Has("account") {
		return "", problem(fmt.Sprintf("a prompt handler with session = %s takes no account: it runs on the task's account", Repr(session)))
	}
	return session, nil
}

func badHandler(value any) error {
	return problem("bad handler " + Repr(value) + ": write a table with shell, prompt or switch_to")
}

// ParseHandler is a handler from config: {shell=…}, {prompt=…, account=…, args=…, session=…} or {switch_to=…}.
// A {python=…} handler is E005: python handlers were removed.
func ParseHandler(value any) (HandlerSpec, error) {
	spec, err := readHandler(value, nil, handler)
	if err != nil {
		return spec, errs.New("E005", message(err), ConfigPath(nil))
	}
	return spec, nil
}

func message(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Message
	}
	return err.Error()
}

// LoadConfig reads the config file, or E005. An empty path is ConfigPath(env); a nil env reads the process
// environment. A missing file means the defaults only at the default path: a file named by path or
// BARN_CONFIG must exist.
func LoadConfig(path string, env map[string]string) (*Config, error) {
	named := path != "" || getenv(env, "BARN_CONFIG") != ""
	if path == "" {
		path = ConfigPath(env)
	} else {
		path = expandUser(cleanPath(path))
	}
	raw := &model.Dict{}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if named {
			return nil, errs.New("E005", "no such file", path)
		}
	case err != nil:
		return nil, errs.New("E005", "can't read it: "+osMessage(err, path), path)
	case !utf8.Valid(data):
		return nil, errs.New("E005", "can't read it: "+decodeMessage(data), path)
	default:
		raw, err = decodeTOML(string(data))
		if err != nil {
			return nil, errs.New("E005", "bad TOML: "+err.Error(), path)
		}
	}
	cfg, err := build(path, raw, env)
	if err != nil {
		return nil, errs.New("E005", message(err), path)
	}
	return cfg, nil
}

// osMessage is an OS error in Python's words: "[Errno 21] Is a directory: '/path'".
func osMessage(err error, path string) string {
	var no syscall.Errno
	if !errors.As(err, &no) {
		return err.Error()
	}
	text := no.Error()
	if text != "" {
		text = strings.ToUpper(text[:1]) + text[1:]
	}
	return fmt.Sprintf("[Errno %d] %s: %s", int(no), text, pyRepr(path))
}

func decodeMessage(data []byte) string {
	for i := 0; i < len(data); {
		r, n := utf8.DecodeRune(data[i:])
		if r == utf8.RuneError && n <= 1 {
			return fmt.Sprintf("'utf-8' codec can't decode byte 0x%02x in position %d: invalid start byte", data[i], i)
		}
		i += n
	}
	return "invalid UTF-8"
}

func pyRepr(s string) string {
	r := model.PyStr([]any{s})
	return r[1 : len(r)-1]
}

func table(raw *model.Dict, key string) (*model.Dict, error) {
	value, ok := raw.Lookup(key)
	if !ok {
		return &model.Dict{}, nil
	}
	d, isDict := value.(*model.Dict)
	if !isDict {
		return nil, problem(key + " must be a table")
	}
	return d, nil
}

func build(path string, raw *model.Dict, env map[string]string) (*Config, error) {
	if raw.Has("default_on") {
		return nil, problem("default_on was renamed: write default_account")
	}
	for _, k := range raw.Keys() {
		if !contains(keys, fmt.Sprint(k)) {
			return nil, problem(fmt.Sprintf("unknown key %s%s; the config has %s", Repr(fmt.Sprint(k)),
				errs.DidYouMean(fmt.Sprint(k), keys), strings.Join(keys, ", ")))
		}
	}
	tasksDir := "~/barn-tasks"
	if v, ok := raw.Lookup("tasks_dir"); ok {
		s, isStr := v.(string)
		if !isStr || s == "" {
			return nil, problem("tasks_dir must be a folder path")
		}
		tasksDir = s
	}
	state := ""
	if v, ok := raw.Lookup("state_dir"); ok {
		s, isStr := v.(string)
		if !isStr || s == "" {
			return nil, problem("state_dir must be a folder path")
		}
		state = s
	}
	cache := ""
	if v, ok := raw.Lookup("cache_dir"); ok {
		s, isStr := v.(string)
		if !isStr || s == "" {
			return nil, problem("cache_dir must be a folder path")
		}
		cache = s
	}
	defaultOn := ""
	if v, ok := raw.Lookup("default_account"); ok {
		s, isStr := v.(string)
		if !isStr {
			return nil, problem("default_account must be harness:account")
		}
		if _, _, err := model.ParseOn(s); err != nil {
			return nil, err
		}
		defaultOn = s
	}
	recentDone := 5
	if v, ok := raw.Lookup("recent_done"); ok {
		n, isInt := v.(int)
		if !isInt || n < 0 {
			return nil, problem("recent_done must be a whole number, 0 or more")
		}
		recentDone = n
	}

	accountTables, err := table(raw, "accounts")
	if err != nil {
		return nil, err
	}
	accounts := &model.Dict{}
	for _, h := range accountTables.Items() {
		harness := fmt.Sprint(h.Key)
		if names := registry.HarnessNames(); !contains(names, harness) {
			return nil, problem(fmt.Sprintf("unknown harness %s%s in [accounts.%s]; the harnesses are %s",
				Repr(harness), errs.DidYouMean(harness, names), tomlKey(harness), strings.Join(names, ", ")))
		}
		named, ok := h.Value.(*model.Dict)
		if !ok {
			return nil, problem("accounts." + harness + " must be a table of account = folder")
		}
		for _, a := range named.Items() {
			name := fmt.Sprint(a.Key)
			if !validAccountName(name) {
				return nil, problem(fmt.Sprintf(`accounts.%s: %s isn't an account name (not empty, . or .., and no /, \ or NUL)`, harness, Repr(name)))
			}
			folder, isStr := a.Value.(string)
			if !isStr || folder == "" {
				return nil, problem("accounts." + harness + "." + name + " must be a folder path")
			}
			byName, ok := accounts.Get(harness).(*model.Dict)
			if !ok {
				byName = &model.Dict{}
				accounts.Set(harness, byName)
			}
			byName.Set(name, model.Account{Harness: harness, Name: name, ConfigDir: expandPath(folder, env)})
		}
	}

	harnessRaw, err := table(raw, "harness")
	if err != nil {
		return nil, err
	}
	harnessTables := &model.Dict{}
	for _, h := range harnessRaw.Items() {
		name := fmt.Sprint(h.Key)
		names := registry.HarnessNames()
		if !contains(names, name) {
			return nil, problem(fmt.Sprintf("unknown harness %s%s in [harness.%s]; the harnesses are %s",
				Repr(name), errs.DidYouMean(name, names), tomlKey(name), strings.Join(names, ", ")))
		}
		settings, ok := h.Value.(*model.Dict)
		if !ok {
			return nil, problem(fmt.Sprintf("harness.%v must be a table", h.Key))
		}
		if v, has := settings.Lookup("usage"); has && v != "probe" && v != "off" {
			return nil, problem(fmt.Sprintf("harness.%s.usage = %s: write \"probe\" or \"off\"", tomlKey(name), Repr(v)))
		}
		if v, has := settings.Lookup("usage_every"); has {
			if _, err := ParseDuration(v); err != nil {
				return nil, problem(fmt.Sprintf("harness.%s.usage_every: %s", tomlKey(name), err))
			}
		}
		if settings.Has("options") {
			return nil, problem(fmt.Sprintf("harness.%s.options was renamed: write args", tomlKey(name)))
		}
		if err := unknownSetting(settings, "harness."+tomlKey(name), registry.SettingKeys(name)); err != nil {
			return nil, err
		}
		if v, has := settings.Lookup("dir"); has {
			if _, isStr := v.(string); !isStr {
				return nil, problem(fmt.Sprintf("harness.%s.dir must be a folder path", tomlKey(name)))
			}
		}
		args, err := argsList(settings, "harness."+tomlKey(name)+".args")
		if err != nil {
			return nil, err
		}
		if err := argsProblem(args, false); err != nil {
			return nil, err
		}
		if err := reservedArg("harness."+tomlKey(name)+".args", name, args); err != nil {
			return nil, err
		}
		harnessTables.Set(h.Key, settings.Copy())
	}

	stepsRaw, err := table(raw, "steps")
	if err != nil {
		return nil, err
	}
	steps := &model.Dict{}
	for _, s := range stepsRaw.Items() {
		name := fmt.Sprint(s.Key)
		if err := stepName(name); err != nil {
			return nil, err
		}
		if !isStep(name) {
			return nil, unknownStep(name)
		}
		spec, err := stepHandlers(name, s.Value, "it answers", func(v any) (HandlerSpec, error) { return readHandler(v, nil, stepParser(name)) })
		if err != nil {
			return nil, err
		}
		steps.Set(name, spec)
	}

	eventsRaw, err := table(raw, "events")
	if err != nil {
		return nil, err
	}
	eventSpecs := &model.Dict{}
	for _, e := range eventsRaw.Items() {
		specs, err := eventHandlers(fmt.Sprint(e.Key), e.Value, func(v any) (HandlerSpec, error) { return readHandler(v, nil, handler) })
		if err != nil {
			return nil, err
		}
		eventSpecs.Set(e.Key, specs)
	}

	watch, err := table(raw, "watch")
	if err != nil {
		return nil, err
	}
	if err := unknownSetting(watch, "watch", []string{"every", "auto"}); err != nil {
		return nil, err
	}
	watchEvery := 60.0
	if v, ok := watch.Lookup("every"); ok {
		if watchEvery, err = ParseDuration(v); err != nil {
			return nil, err
		}
	}
	watchAuto := true
	if v, ok := watch.Lookup("auto"); ok {
		if watchAuto, ok = v.(bool); !ok {
			return nil, problem(fmt.Sprintf("watch.auto = %s: write true or false", Repr(v)))
		}
	}

	dir, err := recipesDir(raw, path, env)
	if err != nil {
		return nil, err
	}
	recipes, err := recipeList(raw)
	if err != nil {
		return nil, err
	}
	books, err := cookbooksDir(raw, path, env)
	if err != nil {
		return nil, err
	}
	tables, err := inputTables(raw)
	if err != nil {
		return nil, err
	}

	stateDir := StateDir(env)
	if state != "" {
		stateDir = expandPath(state, env)
	}
	cacheDir := CacheDir(env)
	if cache != "" {
		cacheDir = expandPath(cache, env)
	}
	cfg := &Config{
		Path:         path,
		TasksDir:     expandPath(tasksDir, env),
		StateDir:     stateDir,
		CacheDir:     cacheDir,
		DefaultOn:    defaultOn,
		RecentDone:   recentDone,
		Accounts:     accounts,
		Harness:      harnessTables,
		Steps:        steps,
		Events:       eventSpecs,
		WatchEvery:   watchEvery,
		WatchAuto:    watchAuto,
		RecipesDir:   dir,
		Recipes:      recipes,
		CookbooksDir: books,
		Raw:          raw,
		inputs:       tables,
		env:          env,
	}
	if defaultOn != "" {
		if err := cfg.unknownAccount("default_account", defaultOn); err != nil {
			return nil, err
		}
	}
	err = eachHandler(steps, eventSpecs, func(at place, spec HandlerSpec) error {
		if field, on := handlerAccount(spec); on != "" {
			return cfg.unknownAccount(at.String()+"."+field, on)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := cfg.handlerArgsProblem(steps, eventSpecs); err != nil {
		return nil, err
	}
	return cfg, nil
}

// validAccountName reports whether name is safe in a file name, since an account's cache file is named after it.
func validAccountName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00")
}

func isStep(name string) bool { return contains(Steps, name) }

func unknownStep(name string) error {
	return problem(fmt.Sprintf("unknown step %s%s; the steps are %s", Repr(name), errs.DidYouMean(name, Steps), strings.Join(Steps, ", ")))
}

// stepName refuses the removed options step, naming where its arguments go now.
func stepName(name string) error {
	if name == "options" {
		return problem("steps.options was removed: put the arguments in args under [harness.<h>]")
	}
	return nil
}

// argsList is table's args, a list of strings; nil when it has none. what names the key in the problem.
func argsList(table *model.Dict, what string) ([]string, error) {
	v, ok := table.Lookup("args")
	if !ok {
		return nil, nil
	}
	list, isList := v.([]any)
	bad := problem(what + " must be a list of strings, such as [\"--model\", \"opus\"]")
	if !isList {
		return nil, bad
	}
	out := make([]string, 0, len(list))
	for _, x := range list {
		s, isStr := x.(string)
		if !isStr {
			return nil, bad
		}
		out = append(out, s)
	}
	return out, nil
}

func argsProblem(args []string, inRecipe bool) error {
	for _, arg := range args {
		if err := valuesProblem(arg, inRecipe); err != nil {
			return err
		}
	}
	return nil
}

// HarnessArgs are the config's args for the harness name, as written.
func (c *Config) HarnessArgs(name string) []string {
	table, _ := c.Harness.Get(name).(*model.Dict)
	if table == nil {
		return nil
	}
	args, _ := argsList(table, "")
	return args
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// decodeTOML parses TOML into plain values, with tables as *model.Dict in the file's key order.
func decodeTOML(text string) (*model.Dict, error) {
	var m map[string]any
	md, err := toml.Decode(text, &m)
	if err != nil {
		return nil, errors.New(strings.TrimPrefix(err.Error(), "toml: "))
	}
	order := map[string]int{}
	for i, k := range md.Keys() {
		key := strings.Join(k, "\x00")
		if _, seen := order[key]; !seen {
			order[key] = i
		}
	}
	return plain(m, nil, order).(*model.Dict), nil
}

func plain(v any, path []string, order map[string]int) any {
	switch v := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		rank := func(k string) int {
			if i, ok := order[strings.Join(append(append([]string(nil), path...), k), "\x00")]; ok {
				return i
			}
			return math.MaxInt
		}
		sort.SliceStable(keys, func(i, j int) bool {
			ri, rj := rank(keys[i]), rank(keys[j])
			if ri != rj {
				return ri < rj
			}
			return keys[i] < keys[j]
		})
		d := &model.Dict{}
		for _, k := range keys {
			d.Set(k, plain(v[k], append(append([]string(nil), path...), k), order))
		}
		return d
	case []map[string]any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = plain(x, path, order)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = plain(x, path, order)
		}
		return out
	case int64:
		return int(v)
	case time.Time:
		switch v.Location().String() {
		case "date-local":
			return model.Date{Year: v.Year(), Month: v.Month(), Day: v.Day()}
		case "datetime-local":
			return time.Date(v.Year(), v.Month(), v.Day(), v.Hour(), v.Minute(), v.Second(), v.Nanosecond()/1000*1000, model.Naive)
		case "time-local":
			return v.Format("15:04:05.999999")
		}
		return v.Truncate(time.Microsecond)
	}
	return v
}

// Repr is a config value as it's written in TOML, for messages: "text", 3, 1.5, true, [1, 2], {shell = "x"}.
func Repr(v any) string {
	switch v := v.(type) {
	case nil:
		return "None"
	case string:
		return tomlString(v)
	case bool:
		return strconv.FormatBool(v)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return model.FloatRepr(v)
	case model.Date:
		return v.IsoFormat()
	case time.Time:
		return model.IsoFormat(v)
	case []any:
		parts := make([]string, len(v))
		for i, x := range v {
			parts[i] = Repr(x)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case *model.Dict:
		if v.Len() == 0 {
			return "{}"
		}
		parts := make([]string, 0, v.Len())
		for _, it := range v.Items() {
			parts = append(parts, tomlKey(fmt.Sprint(it.Key))+" = "+Repr(it.Value))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return fmt.Sprint(v)
}

func tomlKey(k string) string {
	if k == "" {
		return `""`
	}
	for _, r := range k {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return tomlString(k)
		}
	}
	return k
}

func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\r':
			b.WriteString(`\r`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
