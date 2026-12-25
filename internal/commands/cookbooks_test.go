package commands_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// cookbookBarn is a Barn whose cookbook alice has daily (a description, a match and two includes), git-check
// (a match), notify (inputs, one set in the config, and handlers using them) and fmt, which notify includes.
// inputs are more lines for the config's [recipe."alice/notify"] table.
func cookbookBarn(t *testing.T, runner *run.ScriptedRunner, inputs string) *app.Barn {
	t.Helper()
	b := tasksBarn(t, runner, "[accounts.fake]\nwork = \"~/fake-work\"\n[recipe.\"alice/notify\"]\nto = \"fake:work\"\n"+inputs)
	books := b.Config.CookbooksDir
	write(t, filepath.Join(books, "alice", "README.md"), "# alice's recipes\n")
	write(t, filepath.Join(books, "alice", "recipes", "daily", "recipe.toml"), `description = "my day"
match = { type = ["coding", "research"] }
includes = ["git-check", "notify"]
[steps]
setup = { shell = '"$BARN_RECIPE/setup.sh" "$BARN_TASK"' }
`)
	write(t, filepath.Join(books, "alice", "recipes", "git-check", "recipe.toml"), "match = { repo = \"*\" }\n")
	write(t, filepath.Join(books, "alice", "recipes", "fmt", "recipe.toml"), "")
	write(t, filepath.Join(books, "alice", "recipes", "notify", "recipe.toml"), `includes = ["fmt"]
[inputs]
to = { description = "the account to switch to" }
msg = { description = "what to say", default = "all done; bye" }
key = { description = "a key" }
[steps]
on_limit = { switch_to = "$BARN_INPUT_TO" }
[events]
"task.created" = [{ shell = 'notify "$BARN_INPUT_MSG" "$BARN_TASK"' }, { prompt = "Say $BARN_INPUT_MSG to $BARN_TASK.", account = "$BARN_INPUT_TO" }]
`)
	return b
}

func TestRecipeShowPrintsTheRecipeAsItWouldRun(t *testing.T) {
	runner := &run.ScriptedRunner{}
	b := cookbookBarn(t, runner, "")
	code, out, errOut := barn(t, "recipe", "show", "alice/notify")
	folder := filepath.Join(b.Config.CookbooksDir, "alice", "recipes", "notify")
	want := `Recipe    alice/notify
Folder    ` + folder + `
Match     every task
Includes  alice/fmt
Inputs    to = "fake:work" (yours): the account to switch to
          msg = "all done; bye" (default): what to say
          key (missing): a key
Steps     on_limit = { switch_to = "fake:work" }
Events    "task.created" = [{ shell = "notify \"$BARN_INPUT_MSG\" \"$BARN_TASK\"" }, { prompt = "Say all done; bye to $BARN_TASK.", account = "fake:work" }]
`
	if code != 0 || out != want {
		t.Fatalf("%d %s\n%s", code, errOut, out)
	}
	code, data := runJSON(t, "recipe", "show", "alice/notify")
	wantJSON := `{"api_version": 1, "name": "alice/notify", "description": null, "folder": "` + folder + `", "match": {}, ` +
		`"includes": [{"name": "alice/fmt", "includes": []}], "inputs": [` +
		`{"name": "to", "description": "the account to switch to", "value": "fake:work", "source": "yours"}, ` +
		`{"name": "msg", "description": "what to say", "value": "all done; bye", "source": "default"}, ` +
		`{"name": "key", "description": "a key", "value": null, "source": "missing"}], "vars": [], "args": {}, ` +
		`"steps": {"on_limit": {"switch_to": "fake:work"}}, ` +
		`"events": {"task.created": [{"shell": "notify \"$BARN_INPUT_MSG\" \"$BARN_TASK\""}, {"prompt": "Say all done; bye to $BARN_TASK.", "account": "fake:work"}]}}`
	if got := model.Dumps(data); code != 0 || got != wantJSON {
		t.Fatalf("%d\n%s\n%s", code, got, wantJSON)
	}
	if len(runner.Calls) != 0 {
		t.Fatalf("ran %v", runner.Calls)
	}
}

// recipe show lists a recipe's [harness.<h>] args as written, one line per harness in the file's order,
// and --json gives them under args.
func TestRecipeShowListsHarnessArgs(t *testing.T) {
	runner := &run.ScriptedRunner{}
	b := cookbookBarn(t, runner, "")
	write(t, filepath.Join(b.Config.RecipesDir, "models", "recipe.toml"),
		"[harness.codex]\nargs = []\n[harness.claude-code]\nargs = [\"--model\", \"opus\", \"$HOME/x\", \"a \\\"b\\\"\"]\n"+
			"[steps]\nprompt = { shell = \"p\" }\n")
	code, out, errOut := barn(t, "recipe", "show", "models")
	want := "Recipe    models\nFolder    " + filepath.Join(b.Config.RecipesDir, "models") + "\nMatch     every task\n" +
		"Args      codex = []\n" +
		"          claude-code = [\"--model\", \"opus\", \"$HOME/x\", \"a \\\"b\\\"\"]\n" +
		"Steps     prompt = { shell = \"p\" }\n"
	if code != 0 || out != want {
		t.Fatalf("%d %s\n%q\n%q", code, errOut, out, want)
	}
	code, data := runJSON(t, "recipe", "show", "models")
	if got := model.Dumps(data.Get("args")); code != 0 || got != `{"codex": [], "claude-code": ["--model", "opus", "$HOME/x", "a \"b\""]}` {
		t.Fatal(code, got)
	}
	keys := []string{}
	for _, k := range data.Keys() {
		keys = append(keys, k.(string))
	}
	if got := strings.Join(keys, " "); got != "api_version name description folder match includes inputs vars args steps events" {
		t.Fatal(got)
	}
	if len(runner.Calls) != 0 {
		t.Fatalf("ran %v", runner.Calls)
	}
}

func TestRecipeShowTreeOfIncludes(t *testing.T) {
	runner := &run.ScriptedRunner{}
	b := cookbookBarn(t, runner, "")
	write(t, filepath.Join(b.Config.RecipesDir, "mine", "recipe.toml"), "includes = [\"alice/daily\", \"alice/fmt\"]\n")
	code, out, errOut := barn(t, "recipe", "show", "mine")
	want := "Recipe    mine\nFolder    " + filepath.Join(b.Config.RecipesDir, "mine") + "\nMatch     every task\n" +
		"Includes  alice/daily\n            alice/git-check\n            alice/notify\n              alice/fmt\n"
	if code != 0 || out != want {
		t.Fatalf("%d %s\n%q\n%q", code, errOut, out, want)
	}
	_, data := runJSON(t, "recipe", "show", "alice/daily")
	if got := model.Dumps(data.Get("match")); got != `{"type": ["coding", "research"]}` {
		t.Fatal(got)
	}
	if got := model.Dumps(data.Get("includes")); got != `[{"name": "alice/git-check", "includes": []}, {"name": "alice/notify", "includes": [{"name": "alice/fmt", "includes": []}]}]` {
		t.Fatal(got)
	}
	if got := dig(data, "steps", "setup", "shell"); got != `"$BARN_RECIPE/setup.sh" "$BARN_TASK"` {
		t.Fatal(got)
	}
	if len(runner.Calls) != 0 {
		t.Fatalf("ran %v", runner.Calls)
	}
}

func TestRecipeShowErrors(t *testing.T) {
	b := cookbookBarn(t, &run.ScriptedRunner{}, "")
	code, _, errOut := barn(t, "recipe", "show", "alice/nope")
	if code != 1 || !strings.HasPrefix(errOut, "barn: E005 config: unknown recipe \"alice/nope\" in recipe show: no folder ") {
		t.Fatalf("%d %q", code, errOut)
	}
	write(t, filepath.Join(b.Config.RecipesDir, "loop", "recipe.toml"), "includes = [\"loop\"]\n")
	if code, _, errOut := barn(t, "recipe", "show", "loop"); code != 1 || !strings.Contains(errOut, "a cycle: loop includes loop") {
		t.Fatalf("%d %q", code, errOut)
	}
	if code, _, errOut := barn(t, "recipe", "list", "x"); code != 2 || !strings.Contains(errOut, "invalid choice: 'list' (choose from show, schema)") {
		t.Fatalf("%d %q", code, errOut)
	}
}

func TestShowSaysIncludedBy(t *testing.T) {
	cookbookBarn(t, &run.ScriptedRunner{Script: map[string][]run.Completed{"sh": {{}}}}, "key = \"k\"\n")
	if code, _, errOut := barn(t, "new", "fix-auth", "--type", "coding", "--recipe", "alice/daily"); code != 0 {
		t.Fatal(errOut)
	}
	_, out, _ := barn(t, "show", "fix-auth")
	if !strings.Contains(out, "\nRecipes   alice/fmt (included by alice/notify), alice/notify (included by alice/daily), alice/daily (picked)\n") {
		t.Fatalf("%q", out)
	}
	_, data := runJSON(t, "show", "fix-auth")
	if got := model.Dumps(data.Get("recipes")); got != `[{"name": "alice/fmt", "reason": "included by alice/notify"}, `+
		`{"name": "alice/notify", "reason": "included by alice/daily"}, {"name": "alice/daily", "reason": "picked"}]` {
		t.Fatal(got)
	}
}

// --no-recipe drops an included recipe, and what it includes, while the recipe that includes it is picked.
func TestShowSaysDroppedForAnInclude(t *testing.T) {
	cookbookBarn(t, &run.ScriptedRunner{Script: map[string][]run.Completed{"sh": {{}}}}, "")
	if code, _, errOut := barn(t, "new", "fix-auth", "--type", "coding", "--recipe", "alice/daily", "--no-recipe", "alice/notify"); code != 0 {
		t.Fatal(errOut)
	}
	_, out, _ := barn(t, "show", "fix-auth")
	if !strings.Contains(out, "\nRecipes   alice/daily (picked), alice/notify (dropped)\n") {
		t.Fatalf("%q", out)
	}
	_, data := runJSON(t, "show", "fix-auth")
	if got := model.Dumps(data.Get("recipes")); got != `[{"name": "alice/daily", "reason": "picked"}, {"name": "alice/notify", "reason": "dropped"}]` {
		t.Fatal(got)
	}
}

// A shell handler gets an input as BARN_INPUT_<NAME>, whatever it holds, beside BARN_RECIPE and BARN_TASK; a
// missing input refuses the command and runs nothing.
func TestInputsAtRunTime(t *testing.T) {
	runner := &run.ScriptedRunner{Script: map[string][]run.Completed{"sh": {{}}}}
	cookbookBarn(t, runner, "msg = \"it's done; rm -rf ~/x\"\n")
	code, _, errOut := barn(t, "new", "fix-auth", "--recipe", "alice/notify")
	want := `barn: E005 config: alice/notify needs input "key" (a key): add  key = "…"  under [recipe."alice/notify"] in your config (in `
	if code != 1 || !strings.HasPrefix(errOut, want) || len(runner.Calls) != 0 {
		t.Fatalf("%d %q %v", code, errOut, runner.Calls)
	}
	b := cookbookBarn(t, runner, "msg = \"it's done; rm -rf ~/x\"\nkey = \"k\"\n")
	if code, _, errOut := barn(t, "new", "fix-auth", "--recipe", "alice/notify"); code != 0 {
		t.Fatal(errOut)
	}
	env := runner.Calls[0].Env
	if got := ranLines(runner); got != `notify "$BARN_INPUT_MSG" "$BARN_TASK"` || *env["BARN_TASK"] != "fix-auth" || *env["BARN_INPUT_MSG"] != "it's done; rm -rf ~/x" ||
		*env["BARN_INPUT_KEY"] != "k" || *env["BARN_RECIPE"] != filepath.Join(b.Config.CookbooksDir, "alice", "recipes", "notify") {
		t.Fatalf("%q", got)
	}
}

func TestDoctorChecksCookbooksIncludesAndInputs(t *testing.T) {
	path, _ := configFile(t)
	dir := filepath.Dir(path)
	write(t, path, "recipes = [\"alice/daily\", \"mine\"]\n[recipe.mine]\nroot = \"~/Coding\"\n[recipe.\"alice/gone\"]\nto = \"x\"\n")
	write(t, filepath.Join(dir, "cookbooks", "alice", "recipes", "daily", "recipe.toml"), "match = { repo = \"*\" }\nincludes = [\"notify\"]\n")
	write(t, filepath.Join(dir, "cookbooks", "alice", "recipes", "notify", "recipe.toml"), "match = { type = \"x\" }\n[inputs]\nto = { description = \"who\" }\n")
	write(t, filepath.Join(dir, "cookbooks", "alice", "recipes", "loop", "recipe.toml"), "includes = [\"loop\"]\n")
	write(t, filepath.Join(dir, "cookbooks", "Bad_Book", "recipes", "x", "recipe.toml"), "")
	write(t, filepath.Join(dir, "recipes", "mine", "recipe.toml"), "[inputs]\nroot = { description = \"where\" }\n")
	code, checks, _ := checksOf(t, "doctor")
	if code != 1 || !ok(checks["recipe alice/daily"]) || !ok(checks["recipe alice/notify"]) || !ok(checks["recipe mine inputs"]) {
		t.Fatalf("%d %v", code, checks)
	}
	if c := checks["recipe alice/daily includes"]; !ok(c) || c.Get("detail") != "alice/notify" {
		t.Error(model.Dumps(c))
	}
	if c := checks["recipe alice/loop includes"]; ok(c) || !strings.Contains(c.Get("detail").(string), "a cycle: alice/loop includes alice/loop") {
		t.Error(model.Dumps(c))
	}
	if c := checks["recipe alice/notify inputs"]; ok(c) || !strings.Contains(c.Get("detail").(string), `alice/notify needs input "to" (who)`) {
		t.Error(model.Dumps(c))
	}
	if _, found := checks["recipe Bad_Book/x"]; found {
		t.Error("a badly named cookbook is checked")
	}
	_, _, errOut := barn(t, "doctor")
	for _, line := range []string{
		"barn: warning: cookbook " + filepath.Join(dir, "cookbooks", "Bad_Book") + " isn't a cookbook name (lowercase letters, digits and -), so it's skipped",
		`barn: warning: [recipe."alice/gone"] in your config is for "alice/gone", which isn't a recipe`,
	} {
		if !strings.Contains(errOut, line+"\n") {
			t.Errorf("no %q in %q", line, errOut)
		}
	}
}

func TestConfigListsCookbookRecipesAndInputs(t *testing.T) {
	path, _ := configFile(t)
	dir := filepath.Dir(path)
	write(t, path, "recipes = [\"alice/daily\"]\n[recipe.\"alice/daily\"]\nto = \"fake:work\"\n")
	write(t, filepath.Join(dir, "cookbooks", "alice", "recipes", "daily", "recipe.toml"), "description = \"my day\"\n[inputs]\nto = { description = \"who\" }\n")
	write(t, filepath.Join(dir, "cookbooks", "alice", "recipes", "README.md"), "")
	write(t, filepath.Join(dir, "recipes", "own", "recipe.toml"), "")
	code, out, _ := barn(t, "config")
	for _, line := range []string{
		"cookbooks_dir = \"" + filepath.Join(dir, "cookbooks") + "\"",
		`recipes = ["alice/daily"]`,
		`recipe."alice/daily".to = "fake:work"`,
		"# recipe own\n# recipe alice/daily: my day",
	} {
		if code != 0 || !strings.Contains(out, line+"\n") && !strings.HasSuffix(out, line) {
			t.Errorf("no %q in %q", line, out)
		}
	}
	_, data := runJSON(t, "config")
	if got := model.Dumps(dig(data, "config", "recipe")); got != `{"alice/daily": {"to": "fake:work"}}` {
		t.Error(got)
	}
	if got := dig(data, "recipes", 1, "name"); got != "alice/daily" {
		t.Error(got)
	}
}

// recipe show lists the vars a recipe declares, and --json gives them under vars.
func TestRecipeShowListsItsVars(t *testing.T) {
	b := tasksBarn(t, nil, "")
	write(t, filepath.Join(b.Config.RecipesDir, "guard", "recipe.toml"), "[vars]\nconfirm = { description = \"the profile to allow\" }\nticket = { description = \"the ticket\" }\n")
	code, out, errOut := barn(t, "recipe", "show", "guard")
	if code != 0 || !strings.Contains(out, "\nVars      confirm: the profile to allow\n          ticket: the ticket\n") {
		t.Fatalf("%d %s\n%s", code, errOut, out)
	}
	code, data := runJSON(t, "recipe", "show", "guard")
	want := `[{"name": "confirm", "description": "the profile to allow"}, {"name": "ticket", "description": "the ticket"}]`
	if got := model.Dumps(data.Get("vars")); code != 0 || got != want {
		t.Fatalf("%d %s", code, got)
	}
}
