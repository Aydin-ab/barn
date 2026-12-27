package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/harness/registry"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// RecipeFile is the file in a recipe's folder.
const RecipeFile = "recipe.toml"

// AnswerSteps take one handler per layer, the latest layer's answer winning; the other steps act, every
// layer's handlers running in layer order.
var AnswerSteps = []string{"intake", "choose", "setup", "prompt", "handoff", "on_limit"}

// stdoutSteps answer with their handler's stdout and exitSteps with its exit status, which a prompt handler
// can't give, so they refuse one.
var (
	stdoutSteps = []string{"choose", "setup", "prompt", "handoff"}
	exitSteps   = []string{"launch", "finish"}
)

var (
	recipeName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	inputName  = regexp.MustCompile(`^[a-z0-9_]+$`)
)

// validName reports whether name is a recipe's: an own recipe's, or <cookbook>/<recipe>.
func validName(name string) bool {
	if book, r, ok := strings.Cut(name, "/"); ok {
		return recipeName.MatchString(book) && recipeName.MatchString(r)
	}
	return recipeName.MatchString(name)
}

// resolve is the full name of name as the recipe from includes it: a bare name in a cookbook recipe is in
// the same cookbook.
func resolve(from, name string) string {
	if strings.Contains(name, "/") {
		return name
	}
	if book, _, ok := strings.Cut(from, "/"); ok {
		return book + "/" + name
	}
	return name
}

func cookbooksDir(raw *model.Dict, path string, env map[string]string) (string, error) {
	v, ok := raw.Lookup("cookbooks_dir")
	if !ok {
		return filepath.Join(filepath.Dir(path), "cookbooks"), nil
	}
	s, isStr := v.(string)
	if !isStr || s == "" {
		return "", problem("cookbooks_dir must be a folder path")
	}
	if s = expandPath(s, env); !filepath.IsAbs(s) {
		s = filepath.Join(filepath.Dir(path), s)
	}
	return s, nil
}

// inputTables is the config's [<key>."<name>"] tables, key being recipe or view, each mapping an input to its
// string value.
func inputTables(raw *model.Dict, key string) (*model.Dict, error) {
	if v, ok := raw.Lookup(key); ok && key == "view" {
		if _, isDict := v.(*model.Dict); !isDict {
			return nil, problem(`view must be a table of view inputs, such as [view."focus"]; default_view picks the view barn shows`)
		}
	}
	tables, err := table(raw, key)
	if err != nil {
		return nil, err
	}
	for _, it := range tables.Items() {
		name := fmt.Sprint(it.Key)
		values, ok := it.Value.(*model.Dict)
		if !ok {
			return nil, problem(fmt.Sprintf("%s.%s must be a table of input = \"value\"", key, tomlKey(name)))
		}
		for _, v := range values.Items() {
			if _, isStr := v.Value.(string); !isStr {
				return nil, problem(fmt.Sprintf("%s.%s.%s must be a string", key, tomlKey(name), tomlKey(fmt.Sprint(v.Key))))
			}
		}
	}
	return tables, nil
}

// IsAnswerStep reports whether step answers (one handler per layer) rather than acts.
func IsAnswerStep(step string) bool {
	for _, s := range AnswerSteps {
		if s == step {
			return true
		}
	}
	return false
}

// RecipeStep is one step in a recipe or the config's [steps]: Off for false (Barn's built-in behavior), else
// its handlers.
type RecipeStep struct {
	Off      bool
	Handlers []HandlerSpec
}

// Recipe is a recipe as loaded, its own values, BARN_RECIPE and BARN_INPUT_<NAME>, filled in its account and
// switch_to, and in Env for its other handler fields. Match maps a TASK.md key
// to "*", a string or []string, in the file's order; Includes are the full names of the recipes it includes,
// in order; Steps maps a step to its RecipeStep; Events maps a kind to []HandlerSpec; Args maps a harness
// to the []string args its [harness.<h>] gives the task's own sessions on it, in the file's order.
type Recipe struct {
	Name        string
	Dir         string
	Description string
	Match       *model.Dict
	Includes    []string
	Inputs      []RecipeInput
	Vars        []Var
	Steps       *model.Dict
	Events      *model.Dict
	Args        *model.Dict
	raw         *model.Dict
}

// RecipeInput is one of a recipe's [inputs] with its value: the user's, from [recipe."<name>"] in the
// config, else the default. Source is "yours", "default" or "missing".
type RecipeInput struct {
	Name        string
	Description string
	Value       string
	Source      string
}

// Var is one of a file's [vars]: a --var key its handlers take, with what it's for.
type Var struct {
	Name        string
	Description string
}

// Included is a recipe with the recipes it includes, in order: a tree of includes.
type Included struct {
	Name     string
	Recipe   *Recipe
	Includes []*Included
}

// AppliedRecipe is a recipe a task gets, or a default it dropped, with why: default, "match: <keys>",
// picked or dropped.
type AppliedRecipe struct {
	Recipe *Recipe
	Name   string
	Reason string
}

func recipesDir(raw *model.Dict, path string, env map[string]string) (string, error) {
	v, ok := raw.Lookup("recipes_dir")
	if !ok {
		return filepath.Join(filepath.Dir(path), "recipes"), nil
	}
	s, isStr := v.(string)
	if !isStr || s == "" {
		return "", problem("recipes_dir must be a folder path")
	}
	if s = expandPath(s, env); !filepath.IsAbs(s) {
		s = filepath.Join(filepath.Dir(path), s)
	}
	return s, nil
}

func recipeList(raw *model.Dict) ([]string, error) {
	v, ok := raw.Lookup("recipes")
	if !ok {
		return nil, nil
	}
	list, isList := v.([]any)
	bad := problem("recipes must be a list of recipe names, such as [\"worktree\"]")
	if !isList {
		return nil, bad
	}
	var out []string
	for _, x := range list {
		name, isStr := x.(string)
		if !isStr {
			return nil, bad
		}
		if !validName(name) {
			return nil, problem(fmt.Sprintf("recipes: %s isn't a recipe name (lowercase letters, digits and -)", Repr(name)))
		}
		if !containsString(out, name) {
			out = append(out, name)
		}
	}
	return out, nil
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// RecipesFolder is the folder in a cookbook that holds its recipes, as recipes_dir does in the config's folder.
const RecipesFolder = "recipes"

// recipeDir is the folder of the recipe name: <recipes_dir>/<name>, or <cookbooks_dir>/<cookbook>/recipes/<recipe>.
func (c *Config) recipeDir(name string) string {
	if book, r, ok := strings.Cut(name, "/"); ok {
		return filepath.Join(c.CookbooksDir, book, RecipesFolder, r)
	}
	return filepath.Join(c.RecipesDir, name)
}

// unknownRecipe is E005 for a recipe name with no folder; from says where the name came from.
func (c *Config) unknownRecipe(name, from string) error {
	return errs.New("E005", fmt.Sprintf("unknown recipe %s%s in %s: no folder %s", Repr(name),
		errs.DidYouMean(name, c.FoundRecipes()), from, c.recipeDir(name)), c.Path)
}

// LoadRecipe reads the recipe.toml of the recipe name, own or <cookbook>/<recipe>, once per Config. A
// missing folder is E005 naming from, where the name came from; a bad recipe.toml is E005 in that file.
func (c *Config) LoadRecipe(name, from string) (*Recipe, error) {
	if r, ok := c.loaded[name]; ok {
		return r, nil
	}
	if !validName(name) {
		return nil, errs.New("E005", fmt.Sprintf("%s isn't a recipe name (lowercase letters, digits and -), in %s",
			Repr(name), from), c.Path)
	}
	dir := c.recipeDir(name)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return nil, c.unknownRecipe(name, from)
	}
	values, _ := c.inputs.Get(name).(*model.Dict)
	r, err := readRecipe(name, dir, values, c.env)
	if err != nil {
		return nil, err
	}
	if err := c.undeclaredValue(r, values); err != nil {
		return nil, errs.New("E005", message(err), c.Path)
	}
	if err := c.handlerArgsProblem(r.Steps, r.Events); err != nil {
		return nil, errs.New("E005", "recipe "+name+": "+message(err), filepath.Join(dir, RecipeFile))
	}
	if c.loaded == nil {
		c.loaded = map[string]*Recipe{}
	}
	c.loaded[name] = r
	return r, nil
}

func readRecipe(name, dir string, values *model.Dict, env map[string]string) (*Recipe, error) {
	path := filepath.Join(dir, RecipeFile)
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, errs.New("E005", "recipe "+name+" has no "+RecipeFile, path)
	case err != nil:
		return nil, errs.New("E005", "can't read it: "+osMessage(err, path), path)
	case !utf8.Valid(data):
		return nil, errs.New("E005", "can't read it: "+decodeMessage(data), path)
	}
	raw, err := decodeTOML(string(data))
	if err != nil {
		return nil, errs.New("E005", "bad TOML: "+err.Error(), path)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	r, err := buildRecipe(name, abs, raw, values, env)
	if err != nil {
		return nil, errs.New("E005", "recipe "+name+": "+message(err), path)
	}
	r.raw = raw
	for _, key := range []string{"harness", "steps", "events"} {
		if ref := undeclaredInput(raw.Get(key), r); ref != "" {
			return nil, errs.New("E005", fmt.Sprintf("recipe %s uses $%s, which it doesn't declare under [inputs]%s", name, ref,
				errs.DidYouMean("$"+ref, r.inputRefs())), path)
		}
	}
	if ref := undeclaredVars(raw, r.Vars); ref != "" {
		return nil, errs.New("E005", fmt.Sprintf("recipe %s uses $%s, which it doesn't declare under [vars]%s", name, ref,
			errs.DidYouMean("$"+ref, varRefs(r.Vars))), path)
	}
	return r, nil
}

// undeclaredInput is the first BARN_INPUT_<NAME> in the strings of value that names no input r declares, or "".
func undeclaredInput(value any, r *Recipe) string {
	switch v := value.(type) {
	case string:
		for _, name := range run.Names(v) {
			if input, ok := strings.CutPrefix(name, "BARN_INPUT_"); ok && !r.declares(strings.ToLower(input)) {
				return name
			}
		}
	case []any:
		for _, x := range v {
			if name := undeclaredInput(x, r); name != "" {
				return name
			}
		}
	case *model.Dict:
		for _, it := range v.Items() {
			if command, ok := it.Value.(string); ok && it.Key == "shell" {
				for _, m := range inputRef.FindAllStringSubmatch(command, -1) {
					if !r.declares(strings.ToLower(m[1])) {
						return m[0]
					}
				}
				continue
			}
			if name := undeclaredInput(it.Value, r); name != "" {
				return name
			}
		}
	}
	return ""
}

func (r *Recipe) declares(input string) bool {
	return declares(r.Inputs, input)
}

// declares reports whether inputs has the input named input.
func declares(inputs []RecipeInput, input string) bool {
	for _, in := range inputs {
		if in.Name == input {
			return true
		}
	}
	return false
}

var recipeKeys = []string{"description", "match", "includes", "inputs", "vars", "harness", "steps", "events"}

func buildRecipe(name, dir string, raw, values *model.Dict, env map[string]string) (*Recipe, error) {
	r := &Recipe{Name: name, Dir: dir, Match: &model.Dict{}, Steps: &model.Dict{}, Events: &model.Dict{}}
	for _, key := range raw.Keys() {
		if !contains(recipeKeys, fmt.Sprint(key)) {
			return nil, problem(fmt.Sprintf("unknown key %s%s; a recipe has description, match, includes, inputs, vars, harness, steps and events",
				Repr(key), errs.DidYouMean(fmt.Sprint(key), recipeKeys)))
		}
	}
	if v, ok := raw.Lookup("description"); ok {
		s, isStr := v.(string)
		if !isStr {
			return nil, problem("description must be a string")
		}
		r.Description = s
	}
	match, err := table(raw, "match")
	if err != nil {
		return nil, err
	}
	for _, it := range match.Items() {
		key := fmt.Sprint(it.Key)
		switch v := it.Value.(type) {
		case string:
			r.Match.Set(key, v)
		case []any:
			values := make([]string, 0, len(v))
			for _, x := range v {
				s, isStr := x.(string)
				if !isStr {
					return nil, badMatch(key, it.Value)
				}
				values = append(values, s)
			}
			r.Match.Set(key, values)
		default:
			return nil, badMatch(key, it.Value)
		}
	}
	if r.Includes, err = includes(name, raw); err != nil {
		return nil, err
	}
	if r.Inputs, err = inputs(raw, values, env); err != nil {
		return nil, err
	}
	if r.Vars, err = vars(raw); err != nil {
		return nil, err
	}
	if r.Args, err = recipeArgs(raw, r); err != nil {
		return nil, err
	}
	steps, err := table(raw, "steps")
	if err != nil {
		return nil, err
	}
	for _, s := range steps.Items() {
		step := fmt.Sprint(s.Key)
		if !isStep(step) {
			return nil, unknownStep(step)
		}
		parsed, err := recipeStep(step, s.Value, r)
		if err != nil {
			return nil, err
		}
		r.Steps.Set(step, parsed)
	}
	events, err := table(raw, "events")
	if err != nil {
		return nil, err
	}
	for _, e := range events.Items() {
		specs, err := eventHandlers(fmt.Sprint(e.Key), e.Value, func(v any) (HandlerSpec, error) { return readHandler(v, r, handler) })
		if err != nil {
			return nil, err
		}
		r.Events.Set(e.Key, specs)
	}
	withVars(r.Steps, r.Events, r.Vars)
	return r, nil
}

// recipeArgs are a recipe's [harness.<h>] tables, each holding only args, by harness in the file's order.
func recipeArgs(raw *model.Dict, r *Recipe) (*model.Dict, error) {
	tables, err := table(raw, "harness")
	if err != nil {
		return nil, err
	}
	out := &model.Dict{}
	for _, h := range tables.Items() {
		name := fmt.Sprint(h.Key)
		if names := registry.HarnessNames(); !contains(names, name) {
			return nil, problem(fmt.Sprintf("unknown harness %s%s in [harness.%s]; the harnesses are %s",
				Repr(name), errs.DidYouMean(name, names), tomlKey(name), strings.Join(names, ", ")))
		}
		settings, ok := h.Value.(*model.Dict)
		if !ok {
			return nil, problem(fmt.Sprintf("harness.%s must be a table", tomlKey(name)))
		}
		for _, k := range settings.Keys() {
			key := fmt.Sprint(k)
			switch {
			case key == "args":
			default:
				return nil, problem(fmt.Sprintf("harness.%s.%s%s: a recipe's [harness.%s] takes only args",
					tomlKey(name), tomlKey(key), errs.DidYouMean(key, []string{"args"}), tomlKey(name)))
			}
		}
		args, err := argsList(settings, "harness."+tomlKey(name)+".args")
		if err != nil {
			return nil, err
		}
		if err := argsProblem(args, true); err != nil {
			return nil, err
		}
		if err := reservedArg("harness."+tomlKey(name)+".args", name, expandOwn(args, r.Env())); err != nil {
			return nil, err
		}
		if args == nil {
			args = []string{}
		}
		out.Set(name, args)
	}
	return out, nil
}

func includes(name string, raw *model.Dict) ([]string, error) {
	v, ok := raw.Lookup("includes")
	if !ok {
		return nil, nil
	}
	list, isList := v.([]any)
	bad := problem("includes must be a list of recipe names, such as [\"worktree\"]")
	if !isList {
		return nil, bad
	}
	var out []string
	for _, x := range list {
		s, isStr := x.(string)
		if !isStr {
			return nil, bad
		}
		if !validName(s) {
			return nil, problem(fmt.Sprintf("includes: %s isn't a recipe name (lowercase letters, digits and -)", Repr(s)))
		}
		if full := resolve(name, s); !containsString(out, full) {
			out = append(out, full)
		}
	}
	return out, nil
}

// inputs are the recipe's [inputs], in the file's order, each with its value from values (the config's
// table for the recipe), else its default. A value starting with ~/ is in the home folder.
func inputs(raw, values *model.Dict, env map[string]string) ([]RecipeInput, error) {
	declared, err := table(raw, "inputs")
	if err != nil {
		return nil, err
	}
	var out []RecipeInput
	for _, it := range declared.Items() {
		key := fmt.Sprint(it.Key)
		if !inputName.MatchString(key) {
			return nil, problem(fmt.Sprintf("inputs: %s isn't an input name (lowercase letters, digits and _)", Repr(key)))
		}
		bad := problem(fmt.Sprintf("inputs.%s must be { description = \"…\" }, with an optional default", tomlKey(key)))
		spec, ok := it.Value.(*model.Dict)
		if !ok {
			return nil, bad
		}
		in := RecipeInput{Name: key, Source: "missing"}
		for _, field := range spec.Items() {
			s, isStr := field.Value.(string)
			switch {
			case !isStr:
				return nil, bad
			case field.Key == "description":
				in.Description = s
			case field.Key == "default":
				in.Value, in.Source = s, "default"
			default:
				return nil, bad
			}
		}
		if !spec.Has("description") {
			return nil, bad
		}
		if v, ok := values.Get(key).(string); ok {
			in.Value, in.Source = v, "yours"
		}
		if strings.HasPrefix(in.Value, "~/") {
			in.Value = expand(in.Value, env)
		}
		out = append(out, in)
	}
	return out, nil
}

// vars are a file's [vars], in the file's order: the --var keys its handlers take.
func vars(raw *model.Dict) ([]Var, error) {
	declared, err := table(raw, "vars")
	if err != nil {
		return nil, err
	}
	var out []Var
	for _, it := range declared.Items() {
		key := fmt.Sprint(it.Key)
		if !inputName.MatchString(key) {
			return nil, problem(fmt.Sprintf("vars: %s isn't a var name (lowercase letters, digits and _)", Repr(key)))
		}
		bad := problem(fmt.Sprintf("vars.%s must be { description = \"…\" }", tomlKey(key)))
		spec, ok := it.Value.(*model.Dict)
		if !ok || spec.Len() != 1 {
			return nil, bad
		}
		description, ok := spec.Get("description").(string)
		if !ok {
			return nil, bad
		}
		out = append(out, Var{Name: key, Description: description})
	}
	return out, nil
}

// withVars gives each handler in steps and events the names of the vars its file declares.
func withVars(steps, events *model.Dict, declared []Var) {
	var names []string
	for _, v := range declared {
		names = append(names, v.Name)
	}
	for _, it := range steps.Items() {
		for i := range it.Value.(RecipeStep).Handlers {
			it.Value.(RecipeStep).Handlers[i].Vars = names
		}
	}
	for _, it := range events.Items() {
		for i := range it.Value.([]HandlerSpec) {
			it.Value.([]HandlerSpec)[i].Vars = names
		}
	}
}

// varShellRef is $BARN_VAR_<KEY> or ${BARN_VAR_<KEY> in a shell command.
var varShellRef = regexp.MustCompile(`\$\{?BARN_VAR_([A-Z0-9_]+)`)

// shellVarRefs are the vars a shell command refers to, as BARN_VAR_<KEY>. $$BARN_VAR_<KEY> is the shell's process
// id and then plain text, so it's left out.
func shellVarRefs(command string) []string {
	var out []string
	for _, m := range varShellRef.FindAllStringSubmatchIndex(command, -1) {
		if m[0] > 0 && command[m[0]-1] == '$' {
			continue
		}
		out = append(out, "BARN_VAR_"+command[m[2]:m[3]])
	}
	return out
}

// undeclaredVars is the first BARN_VAR_<KEY> in the handlers of a file's steps and events that names no var in
// declared, or "".
func undeclaredVars(raw *model.Dict, declared []Var) string {
	for _, key := range []string{"steps", "events"} {
		table, ok := raw.Get(key).(*model.Dict)
		if !ok {
			continue
		}
		for _, it := range table.Items() {
			if name := undeclaredVar(it.Value, declared); name != "" {
				return name
			}
		}
	}
	return ""
}

// undeclaredVar is undeclaredVars for one step's or event's value: a handler, a message or a list of them. args keep
// a var's name as written, so they're left out.
func undeclaredVar(value any, declared []Var) string {
	switch v := value.(type) {
	case string:
		for _, name := range run.Names(v) {
			if key, ok := strings.CutPrefix(name, "BARN_VAR_"); ok && !declaresVar(declared, strings.ToLower(key)) {
				return name
			}
		}
	case []any:
		for _, x := range v {
			if name := undeclaredVar(x, declared); name != "" {
				return name
			}
		}
	case *model.Dict:
		for _, it := range v.Items() {
			if it.Key == "args" {
				continue
			}
			if command, ok := it.Value.(string); ok && it.Key == "shell" {
				for _, name := range shellVarRefs(command) {
					if !declaresVar(declared, strings.ToLower(strings.TrimPrefix(name, "BARN_VAR_"))) {
						return name
					}
				}
				continue
			}
			if name := undeclaredVar(it.Value, declared); name != "" {
				return name
			}
		}
	}
	return ""
}

func declaresVar(declared []Var, key string) bool {
	for _, v := range declared {
		if v.Name == key {
			return true
		}
	}
	return false
}

// DeclaredVars are the vars the config and every installed recipe declare, each once, the config's first.
func (c *Config) DeclaredVars() []Var {
	out := append([]Var{}, c.Vars...)
	for _, name := range c.FoundRecipes() {
		r, err := c.LoadRecipe(name, "--var")
		if err != nil {
			continue
		}
		for _, v := range r.Vars {
			if !declaresVar(out, v.Name) {
				out = append(out, v)
			}
		}
	}
	return out
}

// varRefs are the vars in declared as fields write them: $BARN_VAR_<KEY>.
func varRefs(declared []Var) []string {
	out := make([]string, len(declared))
	for i, v := range declared {
		out[i] = "$BARN_VAR_" + strings.ToUpper(v.Name)
	}
	return out
}

// loadFields are the handler fields filled when the config or recipe loads, with a recipe's own values only,
// each with a stand-in that parses for one whose input has no value yet: the command that uses the recipe
// refuses it for the missing input.
var (
	loadFields = []string{"skill", "account", "switch_to"}
	standIns   = map[string]string{"skill": "/", "account": "input:missing", "switch_to": "input:missing"}
)

// readHandler is a handler of r, or of the config when r is nil, read by parse, which gets skill, account
// and switch_to filled in. account and switch_to stay filled; the others keep their names until the handler
// runs, with r's own values in Env.
func readHandler(value any, r *Recipe, parse func(any) (HandlerSpec, error)) (HandlerSpec, error) {
	d, ok := value.(*model.Dict)
	if !ok {
		return parse(value)
	}
	if err := fieldsProblem(d, r != nil); err != nil {
		return HandlerSpec{}, err
	}
	var env map[string]string
	if r != nil {
		env = r.Env()
	}
	missing := map[string]string{}
	d = d.Copy()
	for _, key := range loadFields {
		s, isStr := d.Get(key).(string)
		if !isStr {
			continue
		}
		filled := run.Expand(s, func(name string) (string, bool) {
			v, ok := env[name]
			if !ok && run.IsRecipeValue(name) {
				missing[key] = s
			}
			return v, ok
		})
		if _, ok := missing[key]; ok {
			filled = standIns[key]
		}
		d.Set(key, filled)
	}
	spec, err := parse(d)
	if err != nil {
		return spec, err
	}
	if spec.Skill != "" {
		spec.Skill = value.(*model.Dict).Get("skill").(string)
	}
	if s, ok := missing["account"]; ok {
		spec.On = s
	}
	if s, ok := missing["switch_to"]; ok {
		spec.Value = s
	}
	if contains([]string{"shell", "prompt", "text", "file", "skill"}, spec.Kind) {
		spec.Env = env
	}
	return spec, nil
}

// inputRef names one of a recipe's inputs in a shell command.
var inputRef = regexp.MustCompile(`BARN_INPUT_([A-Z0-9_]+)`)

// Env are r's own values: BARN_RECIPE, its folder, and BARN_INPUT_<NAME> for each input.
func (r *Recipe) Env() map[string]string {
	env := map[string]string{"BARN_RECIPE": r.Dir}
	for _, in := range r.Inputs {
		if in.Source != "missing" {
			env["BARN_INPUT_"+strings.ToUpper(in.Name)] = in.Value
		}
	}
	return env
}

func badMatch(key string, value any) error {
	return problem(fmt.Sprintf("match.%s = %s: write \"*\", a string or a list of strings", tomlKey(key), Repr(value)))
}

func recipeStep(step string, value any, r *Recipe) (RecipeStep, error) {
	return stepHandlers(step, value, "it answers, and the latest recipe's answer wins",
		func(v any) (HandlerSpec, error) { return readHandler(v, r, stepParser(step)) })
}

// stepHandlers is a step's value in [steps], in a recipe or the config: false, one handler, or a list of
// them on an act step, each read by parse. why says why an answer step takes one.
func stepHandlers(step string, value any, why string, parse func(any) (HandlerSpec, error)) (RecipeStep, error) {
	if b, ok := value.(bool); ok {
		if b {
			return RecipeStep{}, problem(fmt.Sprintf("steps.%s = true: write false for Barn's built-in, or a handler", step))
		}
		return RecipeStep{Off: true}, nil
	}
	values, isList := value.([]any)
	if isList && IsAnswerStep(step) {
		return RecipeStep{}, problem(fmt.Sprintf("steps.%s takes one handler, not a list: %s", step, why))
	}
	if !isList {
		values = []any{value}
	}
	out := RecipeStep{Handlers: []HandlerSpec{}}
	for _, v := range values {
		spec, err := parse(v)
		if err != nil {
			return RecipeStep{}, err
		}
		if spec.Kind == "switch_to" && step != "on_limit" {
			return RecipeStep{}, problem(fmt.Sprintf("steps.%s can't take switch_to: it works only on on_limit", step))
		}
		if spec.Kind == "prompt" && contains(stdoutSteps, step) {
			return RecipeStep{}, problem(fmt.Sprintf(
				"steps.%s can't take a prompt handler: it answers with a handler's output, and a prompt handler gives none; write a shell handler", step))
		}
		if spec.Kind == "prompt" && contains(exitSteps, step) {
			return RecipeStep{}, problem(fmt.Sprintf(
				"steps.%s can't take a prompt handler: it answers with a handler's exit status, and a prompt handler gives none; write a shell handler", step))
		}
		// A prompt handler on open or on_limit would only start an agent beside the task.
		if spec.Kind == "prompt" && step == "open" {
			return RecipeStep{}, problem("steps.open can't take a prompt handler: a prompt runs in a session of its own and doesn't open the task's; write a shell handler")
		}
		if spec.Kind == "prompt" && step == "on_limit" {
			return RecipeStep{}, problem("steps.on_limit can't take a prompt handler: a prompt runs in a session of its own and doesn't move the task; write switch_to or a shell handler")
		}
		if step == "intake" {
			if err := sessionProblem("steps.intake", spec); err != nil {
				return RecipeStep{}, err
			}
		}
		out.Handlers = append(out.Handlers, spec)
	}
	return out, nil
}

// eventHandlers is an event's value in [events], in a recipe or the config: one handler or a list of them,
// each read by parse.
func eventHandlers(kind string, value any, parse func(any) (HandlerSpec, error)) ([]HandlerSpec, error) {
	if err := unknownKind(kind); err != nil {
		return nil, err
	}
	values, ok := value.([]any)
	if !ok {
		values = []any{value}
	}
	specs := make([]HandlerSpec, 0, len(values))
	for _, v := range values {
		spec, err := parse(v)
		if err != nil {
			return nil, err
		}
		if spec.Kind == "switch_to" {
			return nil, problem(fmt.Sprintf("events.%q can't take switch_to: it works only on on_limit", kind))
		}
		if contains(sessionless, kind) {
			if err := sessionProblem(fmt.Sprintf("events.%q", kind), spec); err != nil {
				return nil, err
			}
		}
		specs = append(specs, spec)
	}
	return specs, nil
}

// FoundRecipes are the recipes there are: the folders in recipes_dir that can be recipes, sorted, then each
// cookbook's, as <cookbook>/<recipe>, sorted. A cookbook's recipe is a folder in its recipes/ holding a
// recipe.toml; anything else in a cookbook is ignored, and so is a cookbook with a bad name.
func (c *Config) FoundRecipes() []string {
	out := folders(c.RecipesDir)
	for _, book := range c.Cookbooks() {
		for _, r := range c.CookbookRecipes(book) {
			out = append(out, book+"/"+r)
		}
	}
	return out
}

// Cookbooks are the folders in cookbooks_dir with cookbook names, linked or not, sorted.
func (c *Config) Cookbooks() []string {
	return folders(c.CookbooksDir)
}

// CookbookRecipes are the recipes of the cookbook book, without its name: the folders in its recipes/ that hold a
// recipe.toml, sorted.
func (c *Config) CookbookRecipes(book string) []string {
	recipes := filepath.Join(c.CookbooksDir, book, RecipesFolder)
	var out []string
	for _, r := range folders(recipes) {
		if isFile(filepath.Join(recipes, r, RecipeFile)) {
			out = append(out, r)
		}
	}
	return out
}

// IsCookbookName reports whether name can name a cookbook: lowercase letters, digits and -, as a recipe's can.
func IsCookbookName(name string) bool {
	return recipeName.MatchString(name)
}

// CookbookWarning is what barn doctor warns about the folder name in cookbooks_dir, or "": a bad name, which Barn
// skips, or no recipes folder.
func (c *Config) CookbookWarning(name string) string {
	book := filepath.Join(c.CookbooksDir, name)
	switch {
	case !isDir(book):
	case !IsCookbookName(name):
		return fmt.Sprintf("cookbook %s isn't a cookbook name (lowercase letters, digits and -), so it's skipped", book)
	case !isDir(filepath.Join(book, RecipesFolder)) && !isDir(filepath.Join(book, ViewsFolder)):
		return fmt.Sprintf("cookbook %s has no recipes or views folder, so Barn finds nothing in it", book)
	}
	return ""
}

// folders are the folders in dir with recipe names, sorted.
func folders(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if recipeName.MatchString(e.Name()) && isDir(filepath.Join(dir, e.Name())) {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// RecipeWarnings are what barn doctor warns about the cookbooks and the [recipe."<name>"] tables: a
// cookbook folder with a bad name (skipped) or no recipes folder, a table for a recipe that doesn't exist, and a value or a default
// holding a $BARN_ name, which isn't filled in.
func (c *Config) RecipeWarnings() []string {
	var out []string
	entries, _ := os.ReadDir(c.CookbooksDir)
	for _, e := range entries {
		if warning := c.CookbookWarning(e.Name()); warning != "" {
			out = append(out, warning)
		}
	}
	for _, it := range c.inputs.Items() {
		name := fmt.Sprint(it.Key)
		header := "[recipe." + Repr(name) + "]"
		if !validName(name) || !isDir(c.recipeDir(name)) {
			out = append(out, fmt.Sprintf("%s in your config is for %s, which isn't a recipe%s", header, Repr(name),
				errs.DidYouMean(name, c.FoundRecipes())))
			continue
		}
		if _, err := c.LoadRecipe(name, "your config"); err != nil {
			continue
		}
		for _, key := range it.Value.(*model.Dict).Keys() {
			value, _ := it.Value.(*model.Dict).Get(key).(string)
			if ref := barnName(value); ref != "" {
				out = append(out, fmt.Sprintf("%s in your config sets %s = %s: $%s isn't filled in, since an input is fixed text",
					header, tomlKey(fmt.Sprint(key)), Repr(value), ref))
			}
		}
	}
	for _, name := range c.FoundRecipes() {
		r, err := c.LoadRecipe(name, "recipes")
		if err != nil {
			continue
		}
		for _, in := range r.Inputs {
			if ref := barnName(in.Value); ref != "" && in.Source == "default" {
				out = append(out, fmt.Sprintf("%s's default for %s holds $%s, which isn't filled in, since an input is fixed text",
					name, in.Name, ref))
			}
		}
	}
	return out
}

// barnName is the first $BARN_ name in s, or "".
func barnName(s string) string {
	for _, name := range run.Names(s) {
		if strings.HasPrefix(name, "BARN_") {
			return name
		}
	}
	return ""
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// Matches reports whether meta, a task's TASK.md frontmatter, matches every rule in the recipe's match. A nil
// meta (no TASK.md yet) matches only a recipe with no rules.
func (r *Recipe) Matches(meta *model.Dict) bool {
	for _, it := range r.Match.Items() {
		if meta == nil {
			return false
		}
		value, ok := meta.Lookup(it.Key)
		if !ok {
			return false
		}
		switch rule := it.Value.(type) {
		case string:
			if rule == "*" {
				if !present(value) {
					return false
				}
			} else if !equal(value, rule) {
				return false
			}
		case []string:
			hit := false
			for _, s := range rule {
				hit = hit || equal(value, s)
			}
			if !hit {
				return false
			}
		}
	}
	return true
}

func present(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case string:
		return v != ""
	case []any:
		return len(v) > 0
	case *model.Dict:
		return v.Len() > 0
	}
	return true
}

func equal(v any, s string) bool {
	switch v := v.(type) {
	case nil, []any, *model.Dict:
		return false
	case string:
		return v == s
	case model.Date:
		return v.IsoFormat() == s
	case time.Time:
		return model.IsoFormat(v) == s
	case bool:
		return Repr(v) == s
	}
	return model.PyStr(v) == s
}

// matchReason is "match: <keys>", the reason a default recipe with match rules applies.
func (r *Recipe) matchReason() string {
	keys := make([]string, 0, r.Match.Len())
	for _, k := range r.Match.Keys() {
		keys = append(keys, fmt.Sprint(k))
	}
	return "match: " + strings.Join(keys, ", ")
}

// Tree is the recipe name with its includes, expanded in full whatever their when says. An include that
// doesn't resolve, or a cycle, is E005 naming the chain of includes.
func (c *Config) Tree(name, from string) (*Included, error) {
	return c.tree(name, from, nil)
}

func (c *Config) tree(name, from string, chain []string) (*Included, error) {
	r, err := c.LoadRecipe(name, from)
	if err != nil {
		return nil, err
	}
	chain = append(append([]string(nil), chain...), name)
	node := &Included{Name: name, Recipe: r}
	for _, inc := range r.Includes {
		path := strings.Join(append(append([]string(nil), chain...), inc), " includes ")
		if containsString(chain, inc) {
			return nil, errs.New("E005", "recipe includes make a cycle: "+path,
				filepath.Join(r.Dir, RecipeFile))
		}
		child, err := c.tree(inc, path, chain)
		if err != nil {
			return nil, err
		}
		node.Includes = append(node.Includes, child)
	}
	return node, nil
}

// Order is the recipes of the tree in the order they apply, each once at its first position: each one's
// includes, then itself.
func (t *Included) Order() []*Included {
	var out []*Included
	seen := map[string]bool{}
	var walk func(n *Included)
	walk = func(n *Included) {
		if seen[n.Name] {
			return
		}
		for _, child := range n.Includes {
			walk(child)
		}
		seen[n.Name] = true
		out = append(out, n)
	}
	walk(t)
	return out
}

// Missing is E005 for the first input of r that has no value.
func (c *Config) Missing(r *Recipe) error {
	for _, in := range r.Inputs {
		if in.Source == "missing" {
			return errs.New("E005", fmt.Sprintf("%s needs input %s (%s): add  %s = \"…\"  under [recipe.%s] in your config",
				r.Name, Repr(in.Name), in.Description, in.Name, Repr(r.Name)), c.Path)
		}
	}
	return nil
}

// Apply is the recipes a task gets, in layer order: each default in recipes that applies (no when, or its
// when matches meta), unless dropped; then each pick, whatever its when says. A recipe's includes come
// before it, each with its own when, and only when the recipe including them applies; a recipe reached twice
// applies at its first position. A drop removes its recipe as a default or an include at any depth, with
// the recipe's own includes, but not as a pick; each recipe it removes lists as dropped, after them. A nil meta is a task
// with no TASK.md yet. Picks and drops are names given or remembered; an unknown pick is E005, and an
// unknown name in drops is ignored. A recipe that applies with an input missing or an account that isn't defined
// is E005, with the recipes all the same.
func (c *Config) Apply(meta *model.Dict, picks, drops []string) ([]AppliedRecipe, error) {
	var out, dropped []AppliedRecipe
	in := map[string]bool{}
	drop := func(node *Included) {
		if !in[node.Name] {
			dropped = append(dropped, AppliedRecipe{node.Recipe, node.Name, "dropped"})
			in[node.Name] = true
		}
	}
	var add func(node *Included, reason string, picked bool)
	add = func(node *Included, reason string, picked bool) {
		if !picked && containsString(drops, node.Name) && !containsString(picks, node.Name) {
			drop(node)
			return
		}
		if in[node.Name] || !picked && !node.Recipe.Matches(meta) {
			return
		}
		for _, child := range node.Includes {
			add(child, "included by "+node.Name, false)
		}
		out = append(out, AppliedRecipe{node.Recipe, node.Name, reason})
		in[node.Name] = true
	}
	for _, name := range c.Recipes {
		t, err := c.Tree(name, "recipes")
		if err != nil {
			return nil, err
		}
		if containsString(drops, name) {
			if !containsString(picks, name) {
				drop(t)
			}
			continue
		}
		reason := "default"
		if t.Recipe.Match.Len() > 0 {
			reason = t.Recipe.matchReason()
		}
		add(t, reason, false)
	}
	for _, name := range picks {
		t, err := c.Tree(name, "--recipe")
		if err != nil {
			return nil, err
		}
		add(t, "picked", true)
	}
	out = append(out, dropped...)
	for _, a := range out {
		if a.Reason == "dropped" {
			continue
		}
		if err := c.Missing(a.Recipe); err != nil {
			return out, err
		}
		if err := c.UndefinedAccount(a.Recipe); err != nil {
			return out, err
		}
	}
	return out, nil
}

// CheckRecipeNames is E005 for a name in names that isn't a recipe; flag is the option the names came from,
// such as --no-recipe.
func (c *Config) CheckRecipeNames(names []string, flag string) error {
	for _, name := range names {
		if _, err := c.LoadRecipe(name, flag); err != nil {
			return err
		}
	}
	return nil
}
