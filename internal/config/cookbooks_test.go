package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/testutil"
)

// file writes text to <dir>/<rel>, making its folders.
func file(t *testing.T, dir, rel, text string) {
	t.Helper()
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func applied(t *testing.T, cfg *Config, meta *model.Dict, picks, drops []string) string {
	t.Helper()
	out, err := cfg.Apply(meta, picks, drops)
	if err != nil {
		t.Fatal(err)
	}
	return reasons(out)
}

func TestCookbookRecipesAreFoundPrefixed(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	file(t, dir, "recipes/own/recipe.toml", "")
	file(t, dir, "cookbooks/alice/recipes/daily/recipe.toml", "description = \"my day\"\n")
	file(t, dir, "cookbooks/alice/recipes/auto-switch/recipe.toml", "")
	file(t, dir, "cookbooks/alice/README.md", "# alice's recipes\n")
	file(t, dir, "cookbooks/alice/install.sh", "#!/bin/sh\n")
	file(t, dir, "cookbooks/alice/recipes/docs/notes.md", "not a recipe\n")
	file(t, dir, "cookbooks/alice/scripts/recipe.toml", "")
	file(t, dir, "cookbooks/alice/recipes/Bad_Recipe/recipe.toml", "")
	file(t, dir, "cookbooks/bob/recipes/x/recipe.toml", "")
	file(t, dir, "cookbooks/Bad.Book/recipes/y/recipe.toml", "")
	file(t, dir, "cookbooks/carol/x/recipe.toml", "")
	file(t, dir, "cookbooks/dave/views/board/view.toml", "shell = \"cat\"\n")
	file(t, dir, "cookbooks/notes.txt", "")
	cfg := mustLoad(t, write(t, dir, ""))
	if cfg.CookbooksDir != filepath.Join(dir, "cookbooks") {
		t.Fatal(cfg.CookbooksDir)
	}
	if got := strings.Join(cfg.FoundRecipes(), " "); got != "own alice/auto-switch alice/daily bob/x" {
		t.Fatal(got)
	}
	r, err := cfg.LoadRecipe("alice/daily", "--recipe")
	if err != nil || r.Name != "alice/daily" || r.Dir != filepath.Join(dir, "cookbooks", "alice", "recipes", "daily") || r.Description != "my day" {
		t.Fatalf("%+v %v", r, err)
	}
	want := []string{
		"cookbook " + filepath.Join(dir, "cookbooks", "Bad.Book") + " isn't a cookbook name (lowercase letters, digits and -), so it's skipped",
		"cookbook " + filepath.Join(dir, "cookbooks", "carol") + " has no recipes or views folder, so Barn finds nothing in it",
	}
	if warnings := cfg.RecipeWarnings(); !reflect.DeepEqual(warnings, want) {
		t.Fatalf("%q", warnings)
	}
	_, err = cfg.LoadRecipe("alice/docs", "--recipe")
	if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, "recipe alice/docs has no recipe.toml") {
		t.Fatal(e.Message)
	}
	_, err = cfg.LoadRecipe("carol/x", "--recipe")
	if e := code(t, err); !strings.Contains(e.Message, "unknown recipe \"carol/x\" in --recipe: no folder "+filepath.Join(dir, "cookbooks", "carol", "recipes", "x")) {
		t.Fatal(e.Message)
	}
	for _, bad := range []string{"Bad.Book/y", "alice/", "a/b/c"} {
		if _, err := cfg.LoadRecipe(bad, "--recipe"); err == nil || !strings.Contains(code(t, err).Message, "isn't a recipe name") {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

func TestCookbookNamesWorkInTheRecipesList(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	file(t, dir, "books/alice/recipes/daily/recipe.toml", "")
	cfg := mustLoad(t, write(t, dir, "cookbooks_dir = \"books\"\nrecipes = [\"alice/daily\"]\n"))
	if cfg.CookbooksDir != filepath.Join(dir, "books") || strings.Join(cfg.Recipes, " ") != "alice/daily" {
		t.Fatal(cfg.CookbooksDir, cfg.Recipes)
	}
	if got := applied(t, cfg, nil, nil, nil); got != "alice/daily=default" {
		t.Fatal(got)
	}
	for text, want := range map[string]string{
		"cookbooks_dir = 1\n":           "cookbooks_dir must be a folder path",
		"recipes = [\"Alice/daily\"]\n": "\"Alice/daily\" isn't a recipe name",
	} {
		_, err := LoadConfig(write(t, dir, text), nil)
		if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, want) {
			t.Errorf("%s: %s", text, e.Message)
		}
	}
}

func TestIncludesComeFirstInOrderRecursively(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	file(t, dir, "recipes/top/recipe.toml", "includes = [\"a\", \"b\"]\n")
	file(t, dir, "recipes/a/recipe.toml", "includes = [\"c\"]\n")
	file(t, dir, "recipes/b/recipe.toml", "")
	file(t, dir, "recipes/c/recipe.toml", "")
	file(t, dir, "recipes/first/recipe.toml", "")
	cfg := mustLoad(t, write(t, dir, "recipes = [\"first\", \"top\"]\n"))
	want := "first=default c=included by a a=included by top b=included by top top=default"
	if got := applied(t, cfg, nil, nil, nil); got != want {
		t.Fatal(got)
	}
	r, _ := cfg.LoadRecipe("top", "recipes")
	if strings.Join(r.Includes, " ") != "a b" {
		t.Fatal(r.Includes)
	}
}

func TestEachRecipeAppliesOnceAtItsFirstPosition(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	file(t, dir, "recipes/top/recipe.toml", "includes = [\"a\", \"b\"]\n")
	file(t, dir, "recipes/a/recipe.toml", "includes = [\"b\"]\n")
	file(t, dir, "recipes/b/recipe.toml", "")
	file(t, dir, "recipes/later/recipe.toml", "includes = [\"b\"]\n")
	cfg := mustLoad(t, write(t, dir, "recipes = [\"top\", \"b\"]\n"))
	want := "b=included by a a=included by top top=default later=picked"
	if got := applied(t, cfg, nil, []string{"later", "a"}, nil); got != want {
		t.Fatal(got)
	}
}

// A drop removes a recipe wherever it comes from, a default or an include at any depth, with its own
// includes; a pick of it wins.
func TestADropRemovesAnIncludeAtAnyDepth(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	file(t, dir, "recipes/top/recipe.toml", "includes = [\"a\", \"b\"]\n")
	file(t, dir, "recipes/a/recipe.toml", "includes = [\"c\"]\n")
	file(t, dir, "recipes/b/recipe.toml", "")
	file(t, dir, "recipes/c/recipe.toml", "includes = [\"d\"]\n")
	file(t, dir, "recipes/d/recipe.toml", "")
	cfg := mustLoad(t, write(t, dir, "recipes = [\"b\"]\n"))
	for _, c := range []struct {
		picks, drops []string
		want         string
	}{
		{[]string{"top"}, []string{"b"}, "d=included by c c=included by a a=included by top top=picked b=dropped"},
		{[]string{"top"}, []string{"c"}, "b=default a=included by top top=picked c=dropped"},
		{[]string{"top"}, []string{"d", "a"}, "b=default top=picked a=dropped"},
		{[]string{"top", "c"}, []string{"c"}, "b=default d=included by c c=included by a a=included by top top=picked"},
	} {
		if got := applied(t, cfg, nil, c.picks, c.drops); got != c.want {
			t.Errorf("%v %v: %s", c.picks, c.drops, got)
		}
	}
}

func TestIncludedRecipesKeepTheirMatch(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	file(t, dir, "recipes/top/recipe.toml", "includes = [\"repo-only\", \"always\"]\n")
	file(t, dir, "recipes/repo-only/recipe.toml", "match = { repo = \"*\" }\n")
	file(t, dir, "recipes/always/recipe.toml", "")
	file(t, dir, "recipes/research/recipe.toml", "match = { type = \"research\" }\nincludes = [\"always\", \"repo-only\"]\n")
	cfg := mustLoad(t, write(t, dir, "recipes = [\"top\", \"research\"]\n"))
	coding := model.NewDict("type", "coding")
	if got := applied(t, cfg, coding, nil, nil); got != "always=included by top top=default" {
		t.Fatal(got)
	}
	withRepo := model.NewDict("type", "coding", "repo", "barn")
	if got := applied(t, cfg, withRepo, nil, nil); got != "repo-only=included by top always=included by top top=default" {
		t.Fatal(got)
	}
	cfg = mustLoad(t, write(t, dir, "recipes = [\"research\"]\n"))
	if got := applied(t, cfg, coding, nil, nil); got != "" {
		t.Fatalf("an including recipe that doesn't apply brings its includes: %q", got)
	}
	if got := applied(t, cfg, coding, []string{"research"}, nil); got != "always=included by research research=picked" {
		t.Fatalf("a pick bypasses only its own match: %q", got)
	}
}

func TestBareAndPrefixedIncludes(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	file(t, dir, "cookbooks/alice/recipes/daily/recipe.toml", "includes = [\"notify\", \"bob/lint\", \"own\"]\n")
	file(t, dir, "cookbooks/alice/recipes/notify/recipe.toml", "")
	file(t, dir, "cookbooks/alice/recipes/own/recipe.toml", "")
	file(t, dir, "cookbooks/bob/recipes/lint/recipe.toml", "includes = [\"fmt\"]\n")
	file(t, dir, "cookbooks/bob/recipes/fmt/recipe.toml", "")
	file(t, dir, "recipes/own/recipe.toml", "")
	file(t, dir, "recipes/mine/recipe.toml", "includes = [\"own\", \"alice/notify\"]\n")
	cfg := mustLoad(t, write(t, dir, ""))
	want := "alice/notify=included by alice/daily bob/fmt=included by bob/lint bob/lint=included by alice/daily " +
		"alice/own=included by alice/daily alice/daily=picked"
	if got := applied(t, cfg, nil, []string{"alice/daily"}, nil); got != want {
		t.Fatal(got)
	}
	if got := applied(t, cfg, nil, []string{"mine"}, nil); got != "own=included by mine alice/notify=included by mine mine=picked" {
		t.Fatal(got)
	}
}

func TestIncludeCyclesAndUnknownNamesAreE005(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	file(t, dir, "recipes/a/recipe.toml", "includes = [\"b\"]\n")
	file(t, dir, "recipes/b/recipe.toml", "includes = [\"c\"]\n")
	file(t, dir, "recipes/c/recipe.toml", "includes = [\"a\"]\n")
	file(t, dir, "recipes/self/recipe.toml", "includes = [\"self\"]\n")
	file(t, dir, "cookbooks/alice/recipes/daily/recipe.toml", "includes = [\"nope\"]\n")
	cfg := mustLoad(t, write(t, dir, "recipes = [\"a\"]\n"))
	_, err := cfg.Apply(nil, nil, nil)
	e := code(t, err)
	if e.Code != "E005" || !strings.HasPrefix(e.Message, "config: recipe includes make a cycle: a includes b includes c includes a (in ") ||
		!strings.HasSuffix(e.Message, filepath.Join("recipes", "c", RecipeFile)+")") {
		t.Fatal(e.Message)
	}
	if _, err := cfg.Tree("self", "--recipe"); err == nil || !strings.Contains(code(t, err).Message, "a cycle: self includes self") {
		t.Fatal(err)
	}
	cfg = mustLoad(t, write(t, dir, ""))
	_, err = cfg.Apply(nil, []string{"alice/daily"}, nil)
	if e := code(t, err); e.Message != "config: unknown recipe \"alice/nope\" in alice/daily includes alice/nope: no folder "+
		filepath.Join(dir, "cookbooks", "alice", "recipes", "nope")+" (in "+cfg.Path+")" {
		t.Fatal(e.Message)
	}
	for text, want := range map[string]string{
		"includes = \"a\"\n":        "recipe x: includes must be a list of recipe names",
		"includes = [\"A\"]\n":      "recipe x: includes: \"A\" isn't a recipe name",
		"include = [\"a\"]\n":       "unknown key \"include\" (did you mean \"includes\"?); a recipe has description, match, includes, inputs, harness, steps and events",
		"includes = [\"a/b/c\"]":    "isn't a recipe name",
		"when = { repo = \"*\" }\n": "unknown key \"when\"; a recipe has description, match, includes",
	} {
		file(t, dir, "recipes/x/recipe.toml", text)
		cfg := mustLoad(t, write(t, dir, ""))
		if _, err := cfg.LoadRecipe("x", "--recipe"); err == nil || !strings.Contains(code(t, err).Message, want) {
			t.Errorf("%s: %v", text, err)
		}
	}
}

const notify = `[inputs]
to = { description = "the account to switch to" }
msg = { description = "what to say", default = "done" }
dir = { description = "where notes go", default = "~/notes" }
[steps]
on_limit = { switch_to = "$BARN_INPUT_TO" }
setup_folder = { shell = '"$BARN_RECIPE/notify.sh" "$BARN_INPUT_MSG" "$BARN_INPUT_DIR" "$BARN_TASK"' }
[events]
"task.started" = [{ agent = "Say $BARN_INPUT_MSG about $BARN_TASK.", account = "$BARN_INPUT_TO" }, { shell = 'echo "$BARN_INPUT_MSG"' }]
`

func TestInputsRequiredAndDefaults(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	file(t, dir, "cookbooks/alice/recipes/notify/recipe.toml", notify)
	cfg := mustLoad(t, write(t, dir, "recipes = [\"alice/notify\"]\n"))
	r, err := cfg.LoadRecipe("alice/notify", "recipes")
	if err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	want := []RecipeInput{
		{"to", "the account to switch to", "", "missing"},
		{"msg", "what to say", "done", "default"},
		{"dir", "where notes go", filepath.Join(home, "notes"), "default"},
	}
	if len(r.Inputs) != 3 || r.Inputs[0] != want[0] || r.Inputs[1] != want[1] || r.Inputs[2] != want[2] {
		t.Fatalf("%+v", r.Inputs)
	}
	out, err := cfg.Apply(nil, nil, nil)
	e := code(t, err)
	if e.Code != "E005" || e.Message != `config: alice/notify needs input "to" (the account to switch to): add  to = "…"  under [recipe."alice/notify"] in your config (in `+cfg.Path+")" {
		t.Fatal(e.Message)
	}
	if reasons(out) != "alice/notify=default" {
		t.Fatal(reasons(out))
	}
	cfg = mustLoad(t, write(t, dir, "recipes = [\"alice/notify\"]\n[accounts.fake]\nwork = \"~/fake-work\"\n[recipe.\"alice/notify\"]\nto = \"fake:work\"\nmsg = \"~/x\"\n"))
	r, _ = cfg.LoadRecipe("alice/notify", "recipes")
	if r.Inputs[0].Value != "fake:work" || r.Inputs[0].Source != "yours" || r.Inputs[1].Value != filepath.Join(home, "x") || r.Inputs[1].Source != "yours" {
		t.Fatalf("%+v", r.Inputs)
	}
	if _, err := cfg.Apply(nil, nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestAMissingInputRefusesOnlyARecipeInEffect(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	file(t, dir, "recipes/needs/recipe.toml", "match = { repo = \"*\" }\n[inputs]\nroot = { description = \"where\" }\n")
	file(t, dir, "recipes/top/recipe.toml", "includes = [\"plain\"]\n")
	file(t, dir, "recipes/plain/recipe.toml", "[inputs]\nkey = { description = \"a key\" }\n")
	cfg := mustLoad(t, write(t, dir, "recipes = [\"needs\"]\n"))
	if _, err := cfg.Apply(model.NewDict("type", "coding"), nil, nil); err != nil {
		t.Fatalf("a default that doesn't apply needs no inputs: %v", err)
	}
	for name, picks := range map[string][]string{"a default that applies": nil, "a pick": {"needs"}} {
		meta := model.NewDict("type", "coding")
		if picks == nil {
			meta.Set("repo", "barn")
		}
		if _, err := cfg.Apply(meta, picks, nil); err == nil || !strings.Contains(code(t, err).Message, "needs needs input \"root\" (where)") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := cfg.Apply(nil, []string{"top"}, nil); err == nil || !strings.Contains(code(t, err).Message, `plain needs input "key" (a key): add  key = "…"  under [recipe."plain"]`) {
		t.Errorf("an include: %v", err)
	}
}

// Inputs reach every handler: filled in account and switch_to when the recipe loads, and held for a
// prompt and a shell command, which are kept as written until they run.
func TestInputsReachEveryHandler(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	file(t, dir, "cookbooks/alice/recipes/notify/recipe.toml", notify)
	cfg := mustLoad(t, write(t, dir, "[accounts.fake]\nwork = \"~/fake-work\"\n[recipe.\"alice/notify\"]\nto = \"fake:work\"\nmsg = \"it's done; rm -rf {x}\"\ndir = \"~/my notes\"\n"))
	r, err := cfg.LoadRecipe("alice/notify", "--recipe")
	if err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	env := map[string]string{"BARN_RECIPE": r.Dir, "BARN_INPUT_TO": "fake:work", "BARN_INPUT_MSG": "it's done; rm -rf {x}", "BARN_INPUT_DIR": filepath.Join(home, "my notes")}
	steps := r.Steps.Get("setup_folder").(RecipeStep).Handlers
	if steps[0].Value != `"$BARN_RECIPE/notify.sh" "$BARN_INPUT_MSG" "$BARN_INPUT_DIR" "$BARN_TASK"` || !reflect.DeepEqual(steps[0].Env, env) {
		t.Fatalf("shell: %+v", steps[0])
	}
	if got := r.Steps.Get("on_limit").(RecipeStep).Handlers[0]; !reflect.DeepEqual(got, HandlerSpec{Kind: "switch_to", Value: "fake:work"}) {
		t.Fatalf("switch_to: %+v", got)
	}
	events := r.Events.Get("task.started").([]HandlerSpec)
	if !reflect.DeepEqual(events[0], HandlerSpec{Kind: "agent", Message: &HandlerSpec{Kind: "text", Value: "Say $BARN_INPUT_MSG about $BARN_TASK.", Env: env}, On: "fake:work", Env: env}) {
		t.Fatalf("prompt: %+v", events[0])
	}
	if events[1].Value != `echo "$BARN_INPUT_MSG"` || !reflect.DeepEqual(events[1].Env, env) {
		t.Fatalf("event: %+v", events[1])
	}
}

func TestAMissingInputStillLoads(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	file(t, dir, "recipes/sw/recipe.toml", "[inputs]\nto = { description = \"d\" }\n[steps]\non_limit = { switch_to = \"$BARN_INPUT_TO\" }\nsetup_folder = { shell = 'x \"$BARN_INPUT_TO\"' }\n")
	cfg := mustLoad(t, write(t, dir, ""))
	r, err := cfg.LoadRecipe("sw", "--recipe")
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Steps.Get("on_limit").(RecipeStep).Handlers[0].Value; got != "$BARN_INPUT_TO" {
		t.Fatal(got)
	}
	if got := r.Steps.Get("setup_folder").(RecipeStep).Handlers[0]; got.Value != `x "$BARN_INPUT_TO"` || got.Env["BARN_INPUT_TO"] != "" || len(got.Env) != 1 {
		t.Fatalf("%+v", got)
	}
}

// An input the recipe doesn't declare refuses the recipe when it loads: in a prompt, a message, account,
// switch_to, args or a shell command.
func TestAnUndeclaredInputIsAnError(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	for text, ref := range map[string]string{
		"[steps]\nsetup_folder = { shell = 'x \"$BARN_INPUT_OTHER\"' }\n": "$BARN_INPUT_OTHER",
		"[inputs]\nto = { description = \"d\" }\n[steps]\non_limit = { switch_to = \"$BARN_INPUT_TO\" }\nsetup_folder = { shell = 'x \"$BARN_INPUT_TO\" \"${BARN_INPUT_OTHER}\"' }\n": "$BARN_INPUT_OTHER",
		"[events]\n\"task.started\" = [{ shell = \"true\" }, { agent = \"hi\", account = \"$BARN_INPUT_OTHER\" }]\n":                                                                  "$BARN_INPUT_OTHER",
		"[events]\n\"task.started\" = { agent = \"hi ${BARN_INPUT_OTHER}\" }\n":                                                                                                       "$BARN_INPUT_OTHER",
		"[steps]\nstart_message = { skill = \"/w $BARN_INPUT_OTHER\" }\n":                                                                                                             "$BARN_INPUT_OTHER",
		"[steps]\nstart_message = { file = \"$BARN_INPUT_OTHER/m.md\" }\n":                                                                                                            "$BARN_INPUT_OTHER",
		"[harness.fake]\nargs = [\"$BARN_INPUT_OTHER\"]\n":                                                                                                                            "$BARN_INPUT_OTHER",
	} {
		file(t, dir, "recipes/sw/recipe.toml", text)
		path := filepath.Join(dir, "recipes", "sw", "recipe.toml")
		cfg := mustLoad(t, write(t, dir, ""))
		_, err := cfg.LoadRecipe("sw", "--recipe")
		if e := code(t, err); e.Message != "config: recipe sw uses "+ref+", which it doesn't declare under [inputs] (in "+path+")" {
			t.Errorf("%s: %s", text, e.Message)
		}
	}
}

func TestInputDeclarationErrors(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	for text, want := range map[string]string{
		"inputs = 1\n": "inputs must be a table",
		"[inputs]\nBad = { description = \"d\" }\n":       `inputs: "Bad" isn't an input name (lowercase letters, digits and _)`,
		"[inputs]\nto = \"x\"\n":                          `inputs.to must be { description = "…" }, with an optional default`,
		"[inputs]\nto = { default = \"x\" }\n":            "inputs.to must be { description",
		"[inputs]\nto = { description = 1 }\n":            "inputs.to must be { description",
		"[inputs]\nto = { description = \"d\", x = 1 }\n": "inputs.to must be { description",
	} {
		file(t, dir, "recipes/x/recipe.toml", text)
		cfg := mustLoad(t, write(t, dir, ""))
		if _, err := cfg.LoadRecipe("x", "--recipe"); err == nil || !strings.Contains(code(t, err).Message, "recipe x: "+want) {
			t.Errorf("%s: %v", text, err)
		}
	}
	for text, want := range map[string]string{
		"recipe = 1\n":               "recipe must be a table",
		"[recipe]\nx = 1\n":          "recipe.x must be a table of input = \"value\"",
		"[recipe.\"a/b\"]\nto = 1\n": `recipe."a/b".to must be a string`,
	} {
		_, err := LoadConfig(write(t, dir, text), nil)
		if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, want) {
			t.Errorf("%s: %s", text, e.Message)
		}
	}
}

func TestRecipeWarningsForInputTables(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	file(t, dir, "recipes/worktree/recipe.toml", "[inputs]\nroot = { description = \"where\" }\n")
	cfg := mustLoad(t, write(t, dir, "[recipe.worktree]\nroot = \"~/Coding\"\n[recipe.\"alice/gone\"]\nto = \"x\"\n"))
	want := []string{
		`[recipe."alice/gone"] in your config is for "alice/gone", which isn't a recipe`,
	}
	if got := cfg.RecipeWarnings(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("%q", got)
	}
}
