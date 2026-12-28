package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/testutil"
)

// recipe writes <dir>/recipes/<name>/recipe.toml, and checks that its schema and the loader agree on it.
func recipe(t *testing.T, dir, name, text string) string {
	t.Helper()
	folder := filepath.Join(dir, "recipes", name)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, RecipeFile), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	recipeInStep(t, folder, text)
	return folder
}

func reasons(applied []AppliedRecipe) string {
	var out []string
	for _, a := range applied {
		out = append(out, a.Name+"="+a.Reason)
	}
	return strings.Join(out, " ")
}

func TestRecipesDirDefaultsNextToTheConfig(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	cfg := mustLoad(t, write(t, dir, ""))
	if cfg.RecipesDir != filepath.Join(dir, "recipes") || cfg.Recipes != nil {
		t.Fatalf("%q %q", cfg.RecipesDir, cfg.Recipes)
	}
	cfg = mustLoad(t, write(t, dir, "recipes_dir = \"mine\"\nrecipes = [\"a\", \"b\"]\n"))
	if cfg.RecipesDir != filepath.Join(dir, "mine") || strings.Join(cfg.Recipes, " ") != "a b" {
		t.Fatalf("%q %q", cfg.RecipesDir, cfg.Recipes)
	}
}

func TestRecipesKeyErrors(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	for text, want := range map[string]string{
		"recipes = \"a\"\n":       "recipes must be a list of recipe names",
		"recipes = [1]\n":         "recipes must be a list of recipe names",
		"recipes = [\"Bad\"]\n":   "\"Bad\" isn't a recipe name",
		"recipes_dir = \"\"\n":    "recipes_dir must be a folder path",
		"recipes_dir = false\n":   "recipes_dir must be a folder path",
		"recipes = [\"-dash\"]\n": "isn't a recipe name",
	} {
		_, err := LoadConfig(write(t, dir, text), nil)
		if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, want) {
			t.Errorf("%s: %s %s", text, e.Code, e.Message)
		}
	}
}

// A recipe's shell commands are kept as written and get its folder as BARN_RECIPE; a prompt
// handler holds it for when it runs.
func TestRecipeLoadsAndGivesItsFolder(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	folder := recipe(t, dir, "worktree", `description = "a worktree per task"
match = { repo = "*" }
[steps]
setup_folder = { shell = '"$BARN_RECIPE/setup.sh"' }
open_session = [{ shell = '"$BARN_RECIPE/a.sh"' }, { shell = '"$BARN_RECIPE/b.sh"' }]
check_finish = false
[events]
"task.started" = { shell = '"$BARN_RECIPE/started.sh" "$BARN_RECIPE"' }
"task.finished" = { text = "read $BARN_RECIPE/notes.md", session = "new" }
`)
	cfg := mustLoad(t, write(t, dir, ""))
	r, err := cfg.LoadRecipe("worktree", "--recipe")
	if err != nil {
		t.Fatal(err)
	}
	if r.Description != "a worktree per task" || r.Dir != folder || r.Match.Get("repo") != "*" {
		t.Fatalf("%+v", r)
	}
	env := map[string]string{"BARN_RECIPE": folder}
	setup := r.Steps.Get("setup_folder").(RecipeStep)
	if setup.Off || len(setup.Handlers) != 1 || !reflect.DeepEqual(setup.Handlers[0], HandlerSpec{Kind: "shell", Value: `"$BARN_RECIPE/setup.sh"`, Env: env}) {
		t.Fatalf("%+v", setup)
	}
	open := r.Steps.Get("open_session").(RecipeStep).Handlers
	if len(open) != 2 || open[0].Value != `"$BARN_RECIPE/a.sh"` || open[1].Value != `"$BARN_RECIPE/b.sh"` {
		t.Fatalf("%+v", open)
	}
	finished := r.Events.Get("task.finished").([]HandlerSpec)
	if !reflect.DeepEqual(finished[0], HandlerSpec{Kind: "text", Value: "read $BARN_RECIPE/notes.md", Env: env, Session: "new"}) {
		t.Fatalf("%+v", finished)
	}
	if !r.Steps.Get("check_finish").(RecipeStep).Off {
		t.Fatal("check_finish = false isn't off")
	}
	started := r.Events.Get("task.started").([]HandlerSpec)
	if started[0].Value != `"$BARN_RECIPE/started.sh" "$BARN_RECIPE"` || !reflect.DeepEqual(started[0].Env, env) {
		t.Fatalf("%+v", started)
	}
}

// An input's value is fixed text: one holding a name loads, a prompt and a shell command get the
// value unchanged, and doctor warns about it, from the user's config or a default.
func TestAnInputIsFixedText(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	recipe(t, dir, "win", "[inputs]\nwindow = { description = \"the window\" }\n[steps]\nopen_session = { shell = 'tmux new-window -n \"$BARN_INPUT_WINDOW\"' }\n[events]\n\"task.started\" = [{ text = \"open $BARN_INPUT_WINDOW\", account = \"fake:work\", session = \"new\" }]\n")
	recipe(t, dir, "dflt", "[inputs]\nmsg = { description = \"m\", default = \"done $BARN_RECIPE\" }\n")
	cfg := mustLoad(t, write(t, dir, "[accounts.fake]\nwork = \"~/fake\"\n[recipe.win]\nwindow = \"w-$BARN_TASK\"\n"))
	r, err := cfg.LoadRecipe("win", "--recipe")
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Events.Get("task.started").([]HandlerSpec)[0].Env["BARN_INPUT_WINDOW"]; got != "w-$BARN_TASK" {
		t.Errorf("the prompt: %q", got)
	}
	if got := r.Steps.Get("open_session").(RecipeStep).Handlers[0].Env["BARN_INPUT_WINDOW"]; got != "w-$BARN_TASK" {
		t.Errorf("%q", got)
	}
	if _, err := cfg.LoadRecipe("dflt", "--recipe"); err != nil {
		t.Error(err)
	}
	want := []string{
		`[recipe."win"] in your config sets window = "w-$BARN_TASK": $BARN_TASK isn't filled in, since an input is fixed text`,
		`dflt's default for msg holds $BARN_RECIPE, which isn't filled in, since an input is fixed text`,
	}
	if got := cfg.RecipeWarnings(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%q", got)
	}
}

// BARN_RECIPE holds the folder as is, so a quoted reference runs a script from a folder with a space in it.
func TestARecipeScriptRunsFromAFolderWithASpace(t *testing.T) {
	testutil.Isolated(t)
	dir := filepath.Join(t.TempDir(), "My Config")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	folder := recipe(t, dir, "hello", `[events]
"task.created" = { shell = '"$BARN_RECIPE/hook.sh" "$BARN_TASK"' }
`)
	if err := os.WriteFile(filepath.Join(folder, "hook.sh"), []byte("#!/bin/sh\necho \"ran for $1\" > \"$(dirname \"$0\")/out\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := mustLoad(t, write(t, dir, "")).LoadRecipe("hello", "--recipe")
	if err != nil {
		t.Fatal(err)
	}
	created := r.Events.Get("task.created").([]HandlerSpec)[0]
	hook := exec.Command("sh", "-c", created.Value)
	hook.Env = append(os.Environ(), "BARN_TASK=t1", "BARN_RECIPE="+created.Env["BARN_RECIPE"])
	if out, err := hook.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if b, err := os.ReadFile(filepath.Join(folder, "out")); err != nil || string(b) != "ran for t1\n" {
		t.Fatalf("%q %v", b, err)
	}
}

func TestRecipeErrors(t *testing.T) {
	testutil.Isolated(t)
	cases := map[string]string{
		"steps.start_message = [\"a\", \"b\"]\n":          "steps.start_message takes one handler, not a list",
		"[steps]\nchoose_account = [{ shell = \"a\" }]\n": "steps.choose_account takes one handler, not a list",
		"[steps]\nsetup_folder = true\n":                  "steps.setup_folder = true",
		"[steps]\nnope = \"x\"\n":                         "unknown step \"nope\"",
		"match = { repo = 3 }\n":                          "match.repo = 3",
		"match = { repo = [\"a\", 1] }\n":                 "match.repo = [\"a\", 1]",
		"match = \"repo\"\n":                              "match must be a table",
		"colour = \"red\"\n":                              "unknown key \"colour\"",
		"description = 1\n":                               "description must be a string",
		"steps = [\n":                                     "bad TOML",
		"[steps]\nopen_session = { python = \"m\" }\n":    "python handlers were removed",
	}
	for text, want := range cases {
		dir := t.TempDir()
		recipe(t, dir, "r", text)
		cfg := mustLoad(t, write(t, dir, ""))
		_, err := cfg.LoadRecipe("r", "--recipe")
		e := code(t, err)
		if e.Code != "E005" || !strings.Contains(e.Message, want) || !strings.Contains(e.Message, filepath.Join(dir, "recipes", "r", RecipeFile)) {
			t.Errorf("%q: %s %s", text, e.Code, e.Message)
		}
	}
}

func TestUnknownRecipeIsE005(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	path := write(t, dir, "recipes = [\"gone\"]\n")
	cfg := mustLoad(t, path)
	_, err := cfg.Apply(nil, nil, nil)
	if e := code(t, err); e.Code != "E005" || e.Message != "config: unknown recipe \"gone\" in recipes: no folder "+
		filepath.Join(dir, "recipes", "gone")+" (in "+path+")" {
		t.Fatal(e.Message)
	}
	cfg = mustLoad(t, write(t, dir, ""))
	_, err = cfg.Apply(nil, []string{"typo"}, nil)
	if e := code(t, err); !strings.Contains(e.Message, "unknown recipe \"typo\" in --recipe") {
		t.Fatal(e.Message)
	}
	if err := cfg.CheckRecipeNames([]string{"typo"}, "--no-recipe"); !strings.Contains(code(t, err).Message, "in --no-recipe") {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(dir, "recipes", "empty"), 0o755)
	_, err = cfg.Apply(nil, []string{"empty"}, nil)
	if e := code(t, err); !strings.Contains(e.Message, "recipe empty has no recipe.toml") {
		t.Fatal(e.Message)
	}
}

func TestMatchRules(t *testing.T) {
	meta := model.NewDict("repo", "barn", "type", "coding", "tags", []any{}, "due", model.Date{Year: 2027, Month: 1, Day: 2}, "blank", "")
	cases := []struct {
		match *model.Dict
		want  bool
	}{
		{model.NewDict(), true},
		{model.NewDict("repo", "*"), true},
		{model.NewDict("blank", "*"), false},
		{model.NewDict("tags", "*"), false},
		{model.NewDict("missing", "*"), false},
		{model.NewDict("repo", "barn"), true},
		{model.NewDict("repo", "other"), false},
		{model.NewDict("missing", "barn"), false},
		{model.NewDict("type", []string{"research", "coding"}), true},
		{model.NewDict("type", []string{"research", "writing"}), false},
		{model.NewDict("missing", []string{"coding"}), false},
		{model.NewDict("due", "2027-01-02"), true},
		{model.NewDict("repo", "*", "type", "coding"), true},
		{model.NewDict("repo", "*", "type", "research"), false},
	}
	for _, c := range cases {
		r := &Recipe{Match: c.match}
		if got := r.Matches(meta); got != c.want {
			t.Errorf("%s: got %v", Repr(c.match), got)
		}
	}
	if (&Recipe{Match: model.NewDict("repo", "*")}).Matches(nil) {
		t.Error("a recipe with a match rule matched a task with no TASK.md")
	}
	if !(&Recipe{Match: model.NewDict()}).Matches(nil) {
		t.Error("a recipe with no match rule didn't match a task with no TASK.md")
	}
}

func TestApplyOrderReasonsPicksAndDrops(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	recipe(t, dir, "base", "")
	recipe(t, dir, "worktree", "match = { repo = \"*\" }\n")
	recipe(t, dir, "research", "match = { type = [\"research\"], repo = \"*\" }\n")
	recipe(t, dir, "quick", "match = { type = \"never\" }\n")
	recipe(t, dir, "guard", "")
	cfg := mustLoad(t, write(t, dir, "recipes = [\"worktree\", \"base\", \"research\"]\n"))
	meta := model.NewDict("repo", "barn", "type", "coding")
	cases := []struct {
		meta         *model.Dict
		picks, drops []string
		want         string
	}{
		{meta, nil, nil, "worktree=match: repo base=default"},
		{model.NewDict("repo", "x", "type", "research"), nil, nil, "worktree=match: repo base=default research=match: type, repo"},
		{nil, nil, nil, "base=default"},
		{meta, []string{"quick", "guard"}, nil, "worktree=match: repo base=default quick=picked guard=picked"},
		{meta, []string{"guard", "quick"}, nil, "worktree=match: repo base=default guard=picked quick=picked"},
		{meta, []string{"research"}, nil, "worktree=match: repo base=default research=picked"},
		{meta, []string{"base"}, nil, "worktree=match: repo base=default"},
		{meta, nil, []string{"worktree"}, "base=default worktree=dropped"},
		{meta, []string{"worktree"}, []string{"worktree"}, "base=default worktree=picked"},
	}
	for _, c := range cases {
		applied, err := cfg.Apply(c.meta, c.picks, c.drops)
		if err != nil {
			t.Fatal(err)
		}
		if got := reasons(applied); got != c.want {
			t.Errorf("%v %v: got %q, want %q", c.picks, c.drops, got, c.want)
		}
	}
}

func TestFoundRecipes(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	recipe(t, dir, "b", "")
	recipe(t, dir, "a", "")
	os.MkdirAll(filepath.Join(dir, "recipes", "Not-A-Name"), 0o755)
	os.WriteFile(filepath.Join(dir, "recipes", "file"), nil, 0o644)
	cfg := mustLoad(t, write(t, dir, ""))
	if got := strings.Join(cfg.FoundRecipes(), " "); got != "a b" {
		t.Fatal(got)
	}
}

// The config's own [steps] take a recipe's forms: a list on an act step, false on any step.
func TestConfigStepsTakeRecipeForms(t *testing.T) {
	testutil.Isolated(t)
	cfg := mustLoad(t, write(t, t.TempDir(), "[steps]\ncheck_finish = [{ shell = \"a\" }, { shell = \"b\" }]\nopen_session = false\nstart_message = false\nsetup_folder = { shell = \"s\" }\n"))
	if got := cfg.Steps.Get("check_finish").(RecipeStep); got.Off || len(got.Handlers) != 2 || !reflect.DeepEqual(got.Handlers[1], HandlerSpec{Kind: "shell", Value: "b"}) {
		t.Error(got)
	}
	for _, step := range []string{"open_session", "start_message"} {
		if !cfg.Steps.Get(step).(RecipeStep).Off {
			t.Error(step, cfg.Steps.Get(step))
		}
	}
	if got := cfg.Steps.Get("setup_folder").(RecipeStep); got.Off || len(got.Handlers) != 1 || !reflect.DeepEqual(got.Handlers[0], HandlerSpec{Kind: "shell", Value: "s"}) {
		t.Error(got)
	}
	for text, want := range map[string]string{
		"[steps]\nchoose_account = [{ shell = \"a\" }]\n": "steps.choose_account takes one handler, not a list: it answers",
		"[steps]\ncheck_launch = true\n":                  "steps.check_launch = true: write false for Barn's built-in, or a handler",
		"[steps]\nopen_session = [1]\n":                   "bad handler 1",
	} {
		_, err := LoadConfig(write(t, t.TempDir(), text), nil)
		if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, want) {
			t.Errorf("%q: %s %s", text, e.Code, e.Message)
		}
	}
}
