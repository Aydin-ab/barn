package commands

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"

	"github.com/Aydin-ab/barn/internal/accounts"
	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/frontmatter"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/harness/registry"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/render"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/store"
)

const template = `#:schema ./{schema}
# Barn's config. Every key is optional: ` + "`barn config`" + ` prints the effective values.
tasks_dir = "~/barn-tasks"
# state_dir = "~/.local/state/barn"   # the event log; default $XDG_STATE_HOME/barn
# cache_dir = "~/.cache/barn"         # account caches; default $XDG_CACHE_HOME/barn
{default_account}recent_done = 5
{accounts}
# Steps replace Barn's naive defaults. A handler is a shell command or a prompt.
# [steps]
# setup = { shell = "~/.config/barn/setup.sh" }
# prompt = { text = "Do the task in $BARN_TASK_PATH/TASK.md" }
# on_limit = { switch_to = "claude-code:second" }

# Event handlers run after a command's change. "*" gets every kind.
# [events]
# "task.finished" = { shell = "echo \"$BARN_TASK done\" >> ~/barn-done.log" }
`

// which finds a program on PATH, "" when it isn't there; tests replace it.
var which = func(name string) string {
	path, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	return path
}

// accountView is accounts.View; tests replace it.
var accountView = accounts.View

func configFile(args *Args) string {
	if args.Config != "" {
		return expandUser(args.Config)
	}
	return config.ConfigPath(nil)
}

func expandUser(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p
	}
	home := os.Getenv("HOME")
	if home == "" {
		return p
	}
	return strings.TrimSuffix(home, "/") + p[1:]
}

func starter() string {
	defaultOn, accountsTable := "", ""
	for _, p := range registry.Programs() {
		if which(p.Command) == "" {
			continue
		}
		if defaultOn == "" {
			defaultOn = "default_account = \"" + p.Harness + ":default\"\n"
		}
		accountsTable += "\n[accounts." + p.Harness + "]\ndefault = \"" + p.Home + "\"\n"
	}
	text := strings.Replace(template, "{schema}", config.SchemaFile, 1)
	text = strings.Replace(text, "{default_account}", defaultOn, 1)
	return strings.Replace(text, "{accounts}", accountsTable, 1)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func strerror(err error) string {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		err = pathErr.Err
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		s := errno.Error()
		return strings.ToUpper(s[:1]) + s[1:]
	}
	return err.Error()
}

// schemaFiles are the files next to the config at path that hold the schemas, each with its text.
func schemaFiles(path string) [][2]string {
	dir := filepath.Dir(path)
	return [][2]string{
		{filepath.Join(dir, config.SchemaFile), config.Schema},
		{filepath.Join(dir, config.RecipeSchemaFile), config.RecipeSchema},
	}
}

func Init(args *Args) (int, error) {
	path := configFile(args)
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		return 1, errs.New("E005", "can't write it: "+strerror(err), path)
	}
	wrote := []any{}
	for _, file := range schemaFiles(path) {
		if err := frontmatter.WriteAtomic(file[0], []byte(file[1])); err != nil {
			return 1, errs.New("E005", "can't write it: "+strerror(err), file[0])
		}
		wrote = append(wrote, file[0])
	}
	kept := exists(path) && !args.Force
	if !kept {
		if err := frontmatter.WriteAtomic(path, []byte(starter())); err != nil {
			return 1, errs.New("E005", "can't write it: "+strerror(err), path)
		}
		wrote = append(wrote, path)
	}
	cfg, err := config.LoadConfig(path, nil)
	if err != nil {
		return 1, err
	}
	if err := os.MkdirAll(cfg.TasksDir, 0o777); err != nil {
		return 1, err
	}
	text := fmt.Sprintf("Wrote %s.\nTasks folder: %s", path, cfg.TasksDir)
	if kept {
		text = fmt.Sprintf("Refreshed %s and %s; kept %s (--force replaces it).", config.SchemaFile, config.RecipeSchemaFile, path)
	}
	return Reply(args, model.NewDict("config", path, "tasks_dir", cfg.TasksDir, "wrote", wrote), text), nil
}

// handlerValue is a handler as it's shown: a shell command as written, else with a recipe's own values filled in.
func handlerValue(spec config.HandlerSpec) *model.Dict {
	value := spec.Value
	if spec.Kind != "shell" && spec.Env != nil {
		value = run.Preview(value, spec.Env)
	}
	out := model.NewDict()
	if spec.Skill != "" {
		out.Set("skill", run.Preview(spec.Skill, spec.Env))
	}
	if spec.Kind != "skill" {
		out.Set(spec.Kind, value)
	}
	if spec.On != "" {
		out.Set("account", spec.On)
	}
	if spec.Session != "" {
		out.Set("session", spec.Session)
	}
	return out
}

// stepValue is a step's value in [steps]: false, its handler, or the list of them.
func stepValue(step config.RecipeStep) any {
	if step.Off {
		return false
	}
	if len(step.Handlers) == 1 {
		return handlerValue(step.Handlers[0])
	}
	return handlerValues(step.Handlers)
}

func handlerValues(specs []config.HandlerSpec) []any {
	out := []any{}
	for _, s := range specs {
		out = append(out, handlerValue(s))
	}
	return out
}

func configData(cfg *config.Config) *model.Dict {
	var defaultOn any
	if cfg.DefaultOn != "" {
		defaultOn = cfg.DefaultOn
	}
	accountDirs := model.NewDict()
	for _, h := range cfg.Accounts.Keys() {
		named := model.NewDict()
		for _, item := range cfg.Accounts.Get(h).(*model.Dict).Items() {
			named.Set(item.Key, item.Value.(model.Account).ConfigDir)
		}
		accountDirs.Set(h, named)
	}
	steps := model.NewDict()
	for _, item := range cfg.Steps.Items() {
		steps.Set(item.Key, stepValue(item.Value.(config.RecipeStep)))
	}
	events := model.NewDict()
	for _, item := range cfg.Events.Items() {
		events.Set(item.Key, handlerValues(item.Value.([]config.HandlerSpec)))
	}
	vars := model.NewDict()
	for _, v := range cfg.Vars {
		vars.Set(v.Name, model.NewDict("description", v.Description))
	}
	return model.NewDict(
		"tasks_dir", cfg.TasksDir,
		"state_dir", cfg.StateDir,
		"cache_dir", cfg.CacheDir,
		"default_account", defaultOn,
		"recent_done", cfg.RecentDone,
		"accounts", accountDirs,
		"harness", cfg.Harness,
		"steps", steps,
		"events", events,
		"vars", vars,
		"watch", model.NewDict("interval", cfg.WatchInterval, "auto", cfg.WatchAuto),
		"recipes_dir", cfg.RecipesDir,
		"cookbooks_dir", cfg.CookbooksDir,
		"recipes", names(cfg.Recipes),
		"recipe", inputValues(cfg),
		"default_view", shownName(cfg),
		"views_dir", cfg.ViewsDir,
		"view", viewValues(cfg),
	)
}

func shownName(cfg *config.Config) any {
	if cfg.DefaultView == "" {
		return nil
	}
	return cfg.DefaultView
}

// viewValues are the config's [view."<name>"] tables, the values the user gives views' inputs.
func viewValues(cfg *config.Config) *model.Dict {
	if d, ok := cfg.Raw.Get("view").(*model.Dict); ok {
		return d
	}
	return model.NewDict()
}

// foundViews are the views there are, and default_view's when it has no folder, each with its description, or
// the error that stops it loading.
func foundViews(cfg *config.Config) []*model.Dict {
	all := cfg.FoundViews()
	if cfg.DefaultView != "" && !slices.Contains(all, cfg.DefaultView) {
		all = append(all, cfg.DefaultView)
	}
	out := []*model.Dict{}
	for _, name := range all {
		v, err := cfg.LoadView(name, "default_view")
		if err != nil {
			out = append(out, model.NewDict("name", name, "description", nil, "error", errMessage(err)))
			continue
		}
		var description any
		if v.Description != "" {
			description = v.Description
		}
		out = append(out, model.NewDict("name", name, "description", description, "error", nil))
	}
	return out
}

func viewLines(found []*model.Dict) []string {
	var lines []string
	for _, v := range found {
		line := fmt.Sprintf("# view %s", v.Get("name"))
		if e, ok := v.Get("error").(string); ok {
			line += ": can't load it: " + e
		} else if d, ok := v.Get("description").(string); ok {
			line += ": " + d
		}
		lines = append(lines, line)
	}
	return lines
}

// inputValues are the config's [recipe."<name>"] tables, the values the user gives recipes' inputs.
func inputValues(cfg *config.Config) *model.Dict {
	if d, ok := cfg.Raw.Get("recipe").(*model.Dict); ok {
		return d
	}
	return model.NewDict()
}

func names(list []string) []any {
	out := []any{}
	for _, n := range list {
		out = append(out, n)
	}
	return out
}

// matchValue is a recipe's match as TOML holds it.
func matchValue(r *config.Recipe) *model.Dict {
	out := model.NewDict()
	for _, it := range r.Match.Items() {
		if list, ok := it.Value.([]string); ok {
			out.Set(it.Key, names(list))
		} else {
			out.Set(it.Key, it.Value)
		}
	}
	return out
}

// foundRecipes is every recipe in recipes_dir, and each default one missing from it: its name,
// description and match, or the error that stops it loading.
func foundRecipes(cfg *config.Config) []*model.Dict {
	all := cfg.FoundRecipes()
	for _, name := range cfg.Recipes {
		if !slices.Contains(all, name) {
			all = append(all, name)
		}
	}
	out := []*model.Dict{}
	for _, name := range all {
		r, err := cfg.LoadRecipe(name, "recipes")
		if err != nil {
			var e *errs.Error
			message := err.Error()
			if errors.As(err, &e) {
				message = e.Message
			}
			out = append(out, model.NewDict("name", name, "description", nil, "match", nil, "error", message))
			continue
		}
		var description any
		if r.Description != "" {
			description = r.Description
		}
		out = append(out, model.NewDict("name", name, "description", description, "match", matchValue(r), "error", nil))
	}
	return out
}

func recipeLines(found []*model.Dict) []string {
	var lines []string
	for _, r := range found {
		line := fmt.Sprintf("# recipe %s", r.Get("name"))
		if e, ok := r.Get("error").(string); ok {
			lines = append(lines, line+": can't load it: "+e)
			continue
		}
		if d, ok := r.Get("description").(string); ok {
			line += ": " + d
		}
		if match := r.Get("match").(*model.Dict); match.Len() > 0 {
			line += " (match " + tomlValue(match) + ")"
		}
		lines = append(lines, line)
	}
	return lines
}

func tomlValue(value any) string {
	switch v := value.(type) {
	case *model.Dict:
		var parts []string
		for _, item := range v.Items() {
			parts = append(parts, fmt.Sprintf("%s = %s", tomlKey(model.PyStr(item.Key)), tomlValue(item.Value)))
		}
		return "{ " + strings.Join(parts, ", ") + " }"
	case []any:
		var parts []string
		for _, x := range v {
			parts = append(parts, tomlValue(x))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case bool:
		if v {
			return "true"
		}
		return "false"
	case string:
		return config.Repr(v)
	}
	return model.PyStr(value)
}

// tomlKey is a key bare when TOML allows it, else quoted.
func tomlKey(key string) string {
	if key == "" {
		return config.Repr(key)
	}
	for _, r := range key {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return config.Repr(key)
		}
	}
	return key
}

// seconds is a number of seconds as a duration takes it: in full, with no exponent.
func seconds(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func configText(path string, cfg *config.Config) string {
	head := "# " + path
	if !exists(path) {
		head += " (missing: defaults)"
	}
	defaultOn := "# default_account is unset"
	if cfg.DefaultOn != "" {
		defaultOn = "default_account = " + config.Repr(cfg.DefaultOn)
	}
	shownLine := "# default_view is unset"
	if cfg.DefaultView != "" {
		shownLine = "default_view = " + config.Repr(cfg.DefaultView)
	}
	lines := []string{
		head,
		"tasks_dir = " + config.Repr(render.Tilde(cfg.TasksDir)),
		"state_dir = " + config.Repr(render.Tilde(cfg.StateDir)),
		"cache_dir = " + config.Repr(render.Tilde(cfg.CacheDir)),
		defaultOn,
		fmt.Sprintf("recent_done = %d", cfg.RecentDone),
		fmt.Sprintf(`watch.interval = "%ss"`, seconds(cfg.WatchInterval)),
		fmt.Sprintf("watch.auto = %t", cfg.WatchAuto),
		"recipes_dir = " + config.Repr(render.Tilde(cfg.RecipesDir)),
		"cookbooks_dir = " + config.Repr(render.Tilde(cfg.CookbooksDir)),
		"recipes = " + tomlValue(names(cfg.Recipes)),
		shownLine,
		"views_dir = " + config.Repr(render.Tilde(cfg.ViewsDir)),
	}
	for _, account := range cfg.AllAccounts() {
		lines = append(lines, fmt.Sprintf("accounts.%s.%s = %s", tomlKey(account.Harness), tomlKey(account.Name), config.Repr(render.Tilde(account.ConfigDir))))
	}
	var names []string
	for _, k := range cfg.Harness.Keys() {
		names = append(names, k.(string))
	}
	sort.Strings(names)
	for _, name := range names {
		for _, item := range cfg.Harness.Get(name).(*model.Dict).Items() {
			lines = append(lines, fmt.Sprintf("harness.%s.%s = %s", tomlKey(name), tomlKey(model.PyStr(item.Key)), tomlValue(item.Value)))
		}
	}
	for _, item := range cfg.Steps.Items() {
		lines = append(lines, fmt.Sprintf("steps.%s = %s", tomlKey(model.PyStr(item.Key)), tomlValue(stepValue(item.Value.(config.RecipeStep)))))
	}
	for _, item := range cfg.Events.Items() {
		lines = append(lines, fmt.Sprintf("events.%s = %s", config.Repr(model.PyStr(item.Key)), tomlValue(handlerValues(item.Value.([]config.HandlerSpec)))))
	}
	for _, v := range cfg.Vars {
		lines = append(lines, fmt.Sprintf("vars.%s.description = %s", tomlKey(v.Name), config.Repr(v.Description)))
	}
	for _, table := range inputValues(cfg).Items() {
		for _, item := range table.Value.(*model.Dict).Items() {
			lines = append(lines, fmt.Sprintf("recipe.%s.%s = %s", tomlKey(model.PyStr(table.Key)), tomlKey(model.PyStr(item.Key)), tomlValue(item.Value)))
		}
	}
	for _, table := range viewValues(cfg).Items() {
		for _, item := range table.Value.(*model.Dict).Items() {
			lines = append(lines, fmt.Sprintf("view.%s.%s = %s", tomlKey(model.PyStr(table.Key)), tomlKey(model.PyStr(item.Key)), tomlValue(item.Value)))
		}
	}
	lines = append(lines, recipeLines(foundRecipes(cfg))...)
	lines = append(lines, viewLines(foundViews(cfg))...)
	return strings.Join(lines, "\n")
}

// printSchema prints a schema as it is, or under --json as the object's schema.
func printSchema(args *Args, schema string) (int, error) {
	value, err := model.Loads(schema)
	if err != nil {
		return 1, err
	}
	return Reply(args, model.NewDict("schema", value), strings.TrimSuffix(schema, "\n")), nil
}

func Config(args *Args) (int, error) {
	if args.Schema {
		return printSchema(args, config.Schema)
	}
	path := configFile(args)
	if args.Path {
		return Reply(args, model.NewDict("path", path), path), nil
	}
	if args.Edit {
		var runner run.Runner = run.SubprocessRunner{}
		if barn, err := load(args); err == nil {
			runner = barn.Runner
		}
		editor := os.Getenv("EDITOR")
		if editor == "" {
			editor = "vi"
		}
		argv, err := shlexSplit(editor)
		if err != nil {
			return 1, fmt.Errorf("ValueError: %w", err)
		}
		return runner.Exec(append(argv, path), run.Options{}), nil
	}
	barn, err := load(args)
	if err != nil {
		return 1, err
	}
	recipes := []any{}
	for _, r := range foundRecipes(barn.Config) {
		recipes = append(recipes, r)
	}
	views := []any{}
	for _, v := range foundViews(barn.Config) {
		views = append(views, v)
	}
	data := model.NewDict("path", path, "config", configData(barn.Config), "recipes", recipes, "views", views)
	return Reply(args, data, configText(path, barn.Config)), nil
}

func check(name string, ok bool, detail string) *model.Dict {
	return model.NewDict("name", name, "ok", ok, "detail", detail)
}

var shellWords = map[string]bool{
	"cd": true, "export": true, ":": true, ".": true, "source": true, "if": true, "for": true, "test": true,
	"[": true, "exec": true, "true": true, "false": true, "echo": true, "printf": true,
}

var shellSyntax = []string{";", "|", "&&", "$("}

var assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// barnRef is a reference to a BARN_ variable: $NAME or ${NAME}.
var barnRef = regexp.MustCompile(`\$(?:\{(BARN_[A-Z0-9_]+)\}|(BARN_[A-Z0-9_]+))`)

// shellCheck checks that a shell handler's program exists and can run, with the recipe's own variables (spec.Env), such
// as BARN_RECIPE, filled in.
func shellCheck(name string, spec config.HandlerSpec) *model.Dict {
	command := spec.Value
	for _, ref := range unknownNames(command, spec.Env != nil) {
		errs.Warn(fmt.Sprintf("%s uses $%s, which Barn doesn't set; the names are %s", name, ref, run.ValueList(spec.Env != nil)))
	}
	return commandCheck(name, command, spec.Env, "")
}

// commandCheck checks that command's program exists once the BARN_ values in env are filled in, a relative path
// starting from dir when dir isn't "".
func commandCheck(name, command string, env map[string]string, dir string) *model.Dict {
	if problem := quoting(command, env); problem != "" {
		return check(name, false, problem)
	}
	for _, mark := range shellSyntax {
		if strings.Contains(command, mark) {
			return check(name, true, "shell syntax, not checked")
		}
	}
	words, err := shlexSplit(command)
	if err != nil {
		return check(name, false, fmt.Sprintf("can't parse '%s': %s", command, err))
	}
	if len(words) == 0 {
		return check(name, false, "empty command")
	}
	if shellWords[words[0]] || assignment.MatchString(words[0]) {
		return check(name, true, words[0]+" is shell, not checked")
	}
	first := barnRef.ReplaceAllStringFunc(words[0], func(ref string) string {
		m := barnRef.FindStringSubmatch(ref)
		if value, ok := env[m[1]+m[2]]; ok {
			return value
		}
		return ref
	})
	if strings.Contains(first, "$BARN_") || strings.Contains(first, "${BARN_") {
		return check(name, true, words[0]+" is set when a task runs, not checked")
	}
	first = expandUser(expandVars(first))
	if strings.Contains(first, "/") {
		if dir != "" && !filepath.IsAbs(first) {
			first = filepath.Join(dir, first)
		}
		info, err := os.Stat(first)
		switch {
		case err != nil:
			return check(name, false, first+" doesn't exist")
		case info.Mode().Perm()&0o111 == 0:
			return check(name, false, first+" isn't executable (chmod +x)")
		}
		return check(name, true, first)
	}
	if where := which(first); where != "" {
		return check(name, true, where)
	}
	return check(name, false, first+" isn't on PATH")
}

// unknownNames are the $BARN_ names in a shell command that nothing sets: not a value of Barn's, a variable in
// Barn's environment or one Barn reads, nor a name the command also writes bare, as an assignment does.
func unknownNames(command string, inRecipe bool) []string {
	var out []string
	for _, name := range run.Names(command) {
		if !strings.HasPrefix(name, "BARN_") || run.IsValue(name, inRecipe) || name == "BARN_CONFIG" || name == "BARN_FAKE_DIR" ||
			slices.Contains(out, name) {
			continue
		}
		if _, ok := os.LookupEnv(name); ok || regexp.MustCompile(`(^|[^${\w])`+name+`\b`).MatchString(command) {
			continue
		}
		out = append(out, name)
	}
	return out
}

// quoting is why command's first word needs double quotes, or "": it uses a BARN_ variable from env outside
// quotes, and the value holds whitespace or a glob character, which the shell would split or expand.
func quoting(command string, env map[string]string) string {
	command = strings.TrimLeft(command, " \t\n")
	if strings.HasPrefix(command, `"`) {
		return ""
	}
	var quote byte
	var why string
	end := len(command)
	for i := 0; i < len(command); i++ {
		c := command[i]
		if quote == 0 && (c == ' ' || c == '\t' || c == '\n') {
			end = i
			break
		}
		switch {
		case c == '\\' && quote != '\'':
			i++
		case quote == 0 && (c == '\'' || c == '"'):
			quote = c
		case quote != 0 && c == quote:
			quote = 0
		case quote == 0 && c == '$' && why == "":
			ref := barnRef.FindStringSubmatch(command[i:])
			if ref == nil || !strings.HasPrefix(command[i:], ref[0]) {
				continue
			}
			if value, ok := env[ref[1]+ref[2]]; ok {
				if what := unquotable(value); what != "" {
					why = "$" + ref[1] + ref[2] + " holds " + what
				}
			}
		}
	}
	if why == "" {
		return ""
	}
	return command[:end] + " needs double quotes: " + why
}

// unquotable is what in value an unquoted reference would split or expand, such as "a space", or "".
func unquotable(value string) string {
	i := strings.IndexAny(value, " \t\n*?[")
	if i < 0 {
		return ""
	}
	if c := value[i]; c != ' ' && c != '\t' && c != '\n' {
		return "a " + string(c) + " character"
	}
	return "a space"
}

var shellVar = regexp.MustCompile(`\$(\w+|\{[^}]*\})`)

// expandVars is os.path.expandvars: $NAME and ${NAME} become the variable's value; unset ones stay as written.
func expandVars(s string) string {
	return shellVar.ReplaceAllStringFunc(s, func(m string) string {
		name := strings.TrimSuffix(strings.TrimPrefix(m[1:], "{"), "}")
		if value, ok := os.LookupEnv(name); ok {
			return value
		}
		return m
	})
}

// shlexSplit is Python's shlex.split: POSIX quoting, backslash escapes, no comments.
func shlexSplit(s string) ([]string, error) {
	words := []string{}
	var word strings.Builder
	inWord := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			if inWord {
				words = append(words, word.String())
				word.Reset()
				inWord = false
			}
		case c == '\\':
			if i+1 >= len(s) {
				return nil, errors.New("No escaped character")
			}
			i++
			word.WriteByte(s[i])
			inWord = true
		case c == '\'':
			end := strings.IndexByte(s[i+1:], '\'')
			if end < 0 {
				return nil, errors.New("No closing quotation")
			}
			word.WriteString(s[i+1 : i+1+end])
			i += end + 1
			inWord = true
		case c == '"':
			i++
			for ; i < len(s) && s[i] != '"'; i++ {
				if s[i] == '\\' && i+1 < len(s) && strings.IndexByte("\\\"$`\n", s[i+1]) >= 0 {
					i++
				}
				word.WriteByte(s[i])
			}
			if i >= len(s) {
				return nil, errors.New("No closing quotation")
			}
			inWord = true
		default:
			word.WriteByte(c)
			inWord = true
		}
	}
	if inWord {
		words = append(words, word.String())
	}
	return words, nil
}

// messageFileCheck checks that a message's file exists, unless its path has a value known only when a task
// runs, or an input with no value yet, which inputChecks reports.
func messageFileCheck(cfg *config.Config, name string, spec config.HandlerSpec) *model.Dict {
	for _, ref := range run.Names(spec.Value) {
		if _, ok := spec.Env[ref]; !ok && run.IsValue(ref, true) {
			return check(name, true, spec.Value+" is known when a task runs, not checked")
		}
	}
	path := cfg.MessageFile(spec, nil)
	info, err := os.Stat(path)
	switch {
	case err != nil:
		return check(name, false, path+" doesn't exist")
	case info.IsDir():
		return check(name, false, path+" is a folder")
	}
	return check(name, true, path)
}

func handlerChecks(cfg *config.Config) []*model.Dict {
	var checks []*model.Dict
	for _, item := range cfg.Steps.Items() {
		for _, spec := range item.Value.(config.RecipeStep).Handlers {
			if spec.Kind == "shell" {
				checks = append(checks, shellCheck(fmt.Sprintf("step %s", item.Key), spec))
			}
			if spec.Kind == "file" {
				checks = append(checks, messageFileCheck(cfg, fmt.Sprintf("step %s", item.Key), spec))
			}
		}
	}
	for _, item := range cfg.Events.Items() {
		for _, spec := range item.Value.([]config.HandlerSpec) {
			if spec.Kind == "shell" {
				checks = append(checks, shellCheck(fmt.Sprintf("event %s", item.Key), spec))
			}
		}
	}
	return checks
}

// recipeChecks checks each recipe in recipes_dir and each default one: it loads (its folder exists,
// recipe.toml parses, its when is well formed, no answer step has a list), and its shell handlers'
// programs exist once BARN_RECIPE is filled in.
func recipeChecks(cfg *config.Config) []*model.Dict {
	var checks []*model.Dict
	for _, found := range foundRecipes(cfg) {
		name := found.Get("name").(string)
		if e, ok := found.Get("error").(string); ok {
			checks = append(checks, check("recipe "+name, false, e))
			continue
		}
		r, _ := cfg.LoadRecipe(name, "recipes")
		checks = append(checks, check("recipe "+name, true, filepath.Join(r.Dir, config.RecipeFile)))
		if len(r.Includes) > 0 {
			if _, err := cfg.Tree(name, "recipes"); err != nil {
				checks = append(checks, check("recipe "+name+" includes", false, errMessage(err)))
			} else {
				checks = append(checks, check("recipe "+name+" includes", true, strings.Join(r.Includes, ", ")))
			}
		}
		for _, item := range r.Steps.Items() {
			for _, spec := range item.Value.(config.RecipeStep).Handlers {
				if spec.Kind == "shell" {
					checks = append(checks, shellCheck(fmt.Sprintf("recipe %s step %s", name, item.Key), spec))
				}
				if spec.Kind == "file" {
					checks = append(checks, messageFileCheck(cfg, fmt.Sprintf("recipe %s step %s", name, item.Key), spec))
				}
			}
		}
		for _, item := range r.Events.Items() {
			for _, spec := range item.Value.([]config.HandlerSpec) {
				if spec.Kind == "shell" {
					checks = append(checks, shellCheck(fmt.Sprintf("recipe %s event %s", name, item.Key), spec))
				}
			}
		}
	}
	return checks
}

// inputChecks checks that every default recipe, and every recipe it includes, has a value for each input,
// whatever their when says.
func inputChecks(cfg *config.Config) []*model.Dict {
	var checks []*model.Dict
	seen := map[string]bool{}
	for _, name := range cfg.Recipes {
		t, err := cfg.Tree(name, "recipes")
		if err != nil {
			continue
		}
		for _, n := range t.Order() {
			if seen[n.Name] || len(n.Recipe.Inputs) == 0 {
				continue
			}
			seen[n.Name] = true
			if err := cfg.Missing(n.Recipe); err != nil {
				checks = append(checks, check("recipe "+n.Name+" inputs", false, errMessage(err)))
			} else {
				checks = append(checks, check("recipe "+n.Name+" inputs", true, fmt.Sprintf("%d set", len(n.Recipe.Inputs))))
			}
		}
	}
	return checks
}

// viewChecks checks each view there is and default_view's: it loads, its shell's program exists, from the view's
// folder once BARN_VIEW and its inputs are filled in, and each input it declares has a value.
func viewChecks(cfg *config.Config) []*model.Dict {
	names := cfg.FoundViews()
	if cfg.DefaultView != "" && !slices.Contains(names, cfg.DefaultView) {
		names = append(names, cfg.DefaultView)
	}
	var checks []*model.Dict
	for _, name := range names {
		v, err := cfg.LoadView(name, "default_view")
		if err != nil {
			checks = append(checks, check("view "+name, false, errMessage(err)))
			continue
		}
		checks = append(checks, check("view "+name, true, filepath.Join(v.Dir, config.ViewFile)))
		env := map[string]string{"BARN_VIEW": v.Dir}
		for _, in := range v.Inputs {
			env["BARN_INPUT_"+strings.ToUpper(in.Name)] = in.Value
		}
		checks = append(checks, commandCheck("view "+name+" shell", v.Shell, env, v.Dir))
		if len(v.Inputs) == 0 {
			continue
		}
		if err := cfg.MissingViewInput(v); err != nil {
			checks = append(checks, check("view "+name+" inputs", false, errMessage(err)))
		} else {
			checks = append(checks, check("view "+name+" inputs", true, fmt.Sprintf("%d set", len(v.Inputs))))
		}
	}
	return checks
}

func errMessage(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Message
	}
	return err.Error()
}

func accountCheck(barn *app.Barn, account model.Account) (*model.Dict, model.Probe, error) {
	view, err := accountView(barn, account, true, false)
	if err != nil {
		return nil, model.Probe{}, err
	}
	probe := view.Probe
	ok := probe.Installed && probe.SignedIn != nil && *probe.SignedIn
	var detail string
	if ok {
		var parts []string
		for _, p := range []string{probe.Version, probe.Detail} {
			if p != "" {
				parts = append(parts, p)
			}
		}
		detail = strings.Join(parts, ", ")
	} else {
		detail = unusable(probe)
	}
	return check("account "+account.On(), ok, detail), probe, nil
}

// unusable is why an account with this probe can't run tasks, with the probe's detail; "" when it can.
func unusable(probe model.Probe) string {
	problem := label(probe)
	if problem != "" && probe.Detail != "" && probe.Detail != problem {
		return problem + ": " + probe.Detail
	}
	return problem
}

// label is why an account with this probe can't run tasks, in a few words: not installed, not signed in, or
// can't tell if signed in; "" when it can.
func label(probe model.Probe) string {
	switch {
	case probe.Installed && probe.SignedIn != nil && *probe.SignedIn:
		return ""
	case !probe.Installed:
		return "not installed"
	case probe.SignedIn != nil:
		return "not signed in"
	}
	return "can't tell if signed in"
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// tasksCheck checks every task's TASK.md: one passing check when none has an error, else a failing check per
// error, and a warning per warning.
func tasksCheck(barn *app.Barn) ([]*model.Dict, []string, error) {
	tasks, err := tasksIn(barn.Store, nil)
	if err != nil {
		return nil, nil, err
	}
	var fails []*model.Dict
	var warnings []string
	for _, task := range tasks {
		found, err := barn.Store.Validate(task)
		if err != nil {
			return nil, nil, err
		}
		f, w := taskProblems(task, found)
		fails, warnings = append(fails, f...), append(warnings, w...)
	}
	if len(fails) > 0 {
		return fails, warnings, nil
	}
	counts := plural(len(tasks), "task") + ", " + plural(len(warnings), "warning")
	return []*model.Dict{check("tasks valid", true, counts)}, warnings, nil
}

// taskProblems is a failing check for each of a task's errors and a warning line for each of its warnings.
func taskProblems(task *model.Task, found []store.Problem) ([]*model.Dict, []string) {
	var fails []*model.Dict
	var warnings []string
	for _, p := range found {
		if p.Level == "error" {
			fails = append(fails, check("task "+task.Name, false, p.Message))
		} else {
			warnings = append(warnings, task.Name+": "+p.Message)
		}
	}
	return fails, warnings
}

// doctorTask checks one task's TASK.md, found by its name or a unique start of it, even in a folder that has none.
func doctorTask(args *Args) (int, error) {
	barn, err := load(args)
	if err != nil {
		return 1, err
	}
	task, err := barn.Store.FindExact(args.Task)
	if err != nil {
		task, err = barn.Store.Find(args.Task)
	}
	if err != nil {
		return 1, err
	}
	found, err := barn.Store.Validate(task)
	if err != nil {
		return 1, err
	}
	checks, warnings := taskProblems(task, found)
	for _, w := range warnings {
		errs.Warn(w)
	}
	if len(checks) == 0 {
		checks = []*model.Dict{check("task "+task.Name, true, "valid")}
	}
	return replyChecks(args, checks)
}

func modeCheck(path string) *model.Dict {
	name := "config not writable by others"
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return check(name, true, path+" (missing)")
	}
	if err != nil {
		return check(name, false, path+": "+strerror(err))
	}
	mode := info.Mode().Perm()
	if info.Mode()&fs.ModeSetuid != 0 {
		mode |= 0o4000
	}
	if info.Mode()&fs.ModeSetgid != 0 {
		mode |= 0o2000
	}
	if info.Mode()&fs.ModeSticky != 0 {
		mode |= 0o1000
	}
	if mode&0o022 != 0 {
		return check(name, false, fmt.Sprintf("%s is mode %04o; its handlers run as you (chmod go-w)", path, mode))
	}
	return check(name, true, fmt.Sprintf("%s is mode %04o", path, mode))
}

func Doctor(args *Args) (int, error) {
	if args.Task != "" {
		return doctorTask(args)
	}
	path := configFile(args)
	var checks []*model.Dict
	barn, err := load(args)
	if err != nil {
		var e *errs.Error
		if !errors.As(err, &e) {
			return 1, err
		}
		checks = append(checks, check("config", false, e.Message), modeCheck(path))
	} else {
		cfg := barn.Config
		detail := path
		if !exists(path) {
			detail += " (missing: defaults)"
		}
		checks = append(checks, check("config", true, detail), modeCheck(path))
		if isDir(cfg.TasksDir) {
			checks = append(checks, check("tasks_dir", true, cfg.TasksDir))
		} else {
			checks = append(checks, check("tasks_dir", false, cfg.TasksDir+" is missing"))
		}
		readsLimits := false
		for _, a := range cfg.AllAccounts() {
			c, probe, err := accountCheck(barn, a)
			if err != nil {
				return 1, err
			}
			if h, err := barn.Harness(a.Harness); err == nil && harness.Can(h, "usage", &probe) {
				readsLimits = true
			}
			checks = append(checks, c)
		}
		checks = append(checks, handlerChecks(cfg)...)
		checks = append(checks, recipeChecks(cfg)...)
		checks = append(checks, inputChecks(cfg)...)
		checks = append(checks, viewChecks(cfg)...)
		accountFailures, accountWarnings := accountProblems(cfg)
		checks = append(checks, accountFailures...)
		warnings := slices.Concat(cfg.Warnings(), cfg.RecipeWarnings(), accountWarnings)
		if !readsLimits {
			warnings = append(warnings, limitWarnings(cfg)...)
		}
		warnings = append(warnings, skillWarnings(barn)...)
		unwatched, err := watchWarnings(barn)
		if err != nil {
			return 1, err
		}
		warnings = append(warnings, unwatched...)
		whens, err := whenWarnings(barn)
		if err != nil {
			return 1, err
		}
		for _, w := range append(warnings, whens...) {
			errs.Warn(w)
		}
		for _, f := range [][2]string{{"state", cfg.StateDir}, {"cache", cfg.CacheDir}} {
			if info, err := os.Stat(f[1]); err == nil && info.IsDir() && info.Mode().Perm()&0o044 != 0 {
				errs.Warn(fmt.Sprintf("%s folder %s is mode %04o, readable by others (chmod 700)", f[0], f[1], info.Mode().Perm()))
			}
		}
		tasks, taskWarnings, err := tasksCheck(barn)
		if err != nil {
			return 1, err
		}
		for _, w := range taskWarnings {
			errs.Warn(w)
		}
		checks = append(checks, tasks...)
	}
	for _, file := range schemaFiles(path) {
		if text, err := os.ReadFile(file[0]); err == nil && string(text) != file[1] {
			errs.Warn(fmt.Sprintf("schema file %s isn't the one this Barn writes, so an editor may check by old rules; run barn init", file[0]))
		}
	}
	return replyChecks(args, checks)
}

// replyChecks prints each check as a line, "ok" or "fail" first, and exits 1 when one fails.
func replyChecks(args *Args, checks []*model.Dict) (int, error) {
	items := []any{}
	var lines []string
	failed := false
	for _, c := range checks {
		items = append(items, c)
		word := "ok"
		if !c.Get("ok").(bool) {
			word, failed = "fail", true
		}
		lines = append(lines, fmt.Sprintf("%-4s %s: %s", word, c.Get("name"), c.Get("detail")))
	}
	Reply(args, model.NewDict("checks", items), strings.Join(lines, "\n"))
	if failed {
		return 1, nil
	}
	return 0, nil
}
