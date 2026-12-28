package commands_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/commands"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// recipesSetup writes a config listing base, worktree and extra as defaults, the recipes base (no match),
// worktree (match repo), extra and pick, and gives the config's folder.
func recipesSetup(t *testing.T) string {
	t.Helper()
	path, home := configFile(t)
	dir := filepath.Dir(path)
	write(t, path, fmt.Sprintf("tasks_dir = %q\nstate_dir = %q\nrecipes = [\"base\", \"worktree\", \"extra\"]\n",
		filepath.Join(home, "T"), filepath.Join(home, "S")))
	write(t, filepath.Join(dir, "recipes", "base", "recipe.toml"), "description = \"the basics\"\n")
	write(t, filepath.Join(dir, "recipes", "worktree", "recipe.toml"), "match = { repo = \"*\" }\n")
	write(t, filepath.Join(dir, "recipes", "extra", "recipe.toml"), "")
	write(t, filepath.Join(dir, "recipes", "pick", "recipe.toml"), "match = { type = [\"research\", \"writing\"] }\n")
	return dir
}

func TestShowListsTheRecipesWithReasons(t *testing.T) {
	recipesSetup(t)
	if code, out, errOut := barn(t, "new", "fix-auth", "--recipe", "pick", "--no-recipe", "extra"); code != 0 {
		t.Fatal(out, errOut)
	}
	code, data := runJSON(t, "show", "fix-auth")
	want := `[{"name": "base", "reason": "default"}, {"name": "pick", "reason": "picked"}, {"name": "extra", "reason": "dropped"}]`
	if got := model.Dumps(data.Get("recipes")); code != 0 || got != want {
		t.Fatalf("%d %s", code, got)
	}
	_, out, _ := barn(t, "show", "fix-auth")
	if !strings.Contains(out, "\nRecipes   base (default), pick (picked), extra (dropped)\n") {
		t.Fatalf("%q", out)
	}
}

func TestShowReasonForAMatch(t *testing.T) {
	dir := recipesSetup(t)
	barn(t, "new", "fix-auth")
	_, data := runJSON(t, "show", "fix-auth")
	path := dig(data, "task", "path").(string)
	write(t, filepath.Join(path, "TASK.md"), "---\ntype: coding\ncreated: 2026-12-18\nrepo: barn\n---\n# fix-auth\n")
	_, data = runJSON(t, "show", "fix-auth")
	want := `[{"name": "base", "reason": "default"}, {"name": "worktree", "reason": "match: repo"}, {"name": "extra", "reason": "default"}]`
	if got := model.Dumps(data.Get("recipes")); got != want {
		t.Fatal(got, dir)
	}
}

func TestUnknownRecipeOnTheCommandLineIsE005(t *testing.T) {
	recipesSetup(t)
	code, _, errOut := barn(t, "new", "fix-auth", "--recipe", "nope")
	if code != 1 || !strings.HasPrefix(errOut, "barn: E005 config: unknown recipe \"nope\" in --recipe: no folder ") {
		t.Fatalf("%d %q", code, errOut)
	}
}

func TestConfigListsEveryRecipe(t *testing.T) {
	dir := recipesSetup(t)
	code, out, _ := barn(t, "config")
	for _, line := range []string{
		"recipes_dir = " + fmt.Sprintf("%q", filepath.Join(dir, "recipes")),
		`recipes = ["base", "worktree", "extra"]`,
		"# recipe base: the basics",
		"# recipe extra",
		`# recipe pick (match { type = ["research", "writing"] })`,
		`# recipe worktree (match { repo = "*" })`,
	} {
		if code != 0 || !strings.Contains(out, line+"\n") && !strings.HasSuffix(out, line+"\n") {
			t.Errorf("no %q in %q", line, out)
		}
	}
	_, data := runJSON(t, "config")
	if got := model.Dumps(dig(data, "config", "recipes")); got != `["base", "worktree", "extra"]` {
		t.Error(got)
	}
	var names []string
	for _, r := range data.Get("recipes").([]any) {
		names = append(names, r.(*model.Dict).Get("name").(string))
	}
	if strings.Join(names, " ") != "base extra pick worktree" {
		t.Error(names)
	}
	if got := model.Dumps(dig(data, "recipes", 0)); got != `{"name": "base", "description": "the basics", "match": {}, "error": null}` {
		t.Error(got)
	}
}

func TestDoctorChecksEachRecipe(t *testing.T) {
	path, _ := configFile(t)
	dir := filepath.Dir(path)
	write(t, path, "recipes = [\"good\", \"gone\"]\n")
	write(t, filepath.Join(dir, "recipes", "good", "recipe.toml"), "[steps]\nsetup_folder = { shell = '\"$BARN_RECIPE/setup.sh\"' }\nopen_session = [{ shell = '${BARN_RECIPE}/missing.sh' }]\n")
	script(t, filepath.Join(dir, "recipes", "good", "setup.sh"))
	write(t, filepath.Join(dir, "recipes", "lists", "recipe.toml"), "[steps]\nstart_message = [{ shell = \"a\" }, { shell = \"b\" }]\n")
	write(t, filepath.Join(dir, "recipes", "badwhen", "recipe.toml"), "match = { repo = 1 }\n")
	code, checks, _ := checksOf(t, "doctor")
	if code != 1 || !ok(checks["recipe good"]) || !ok(checks["recipe good step setup_folder"]) {
		t.Fatalf("%d %v", code, checks)
	}
	if c := checks["recipe good step open_session"]; ok(c) || !strings.Contains(c.Get("detail").(string), filepath.Join(dir, "recipes", "good", "missing.sh")+" doesn't exist") {
		t.Error(model.Dumps(c))
	}
	for name, want := range map[string]string{
		"recipe gone":    "unknown recipe \"gone\" in recipes: no folder",
		"recipe lists":   "steps.start_message takes one handler, not a list",
		"recipe badwhen": "match.repo = 1",
	} {
		if c := checks[name]; ok(c) || !strings.Contains(c.Get("detail").(string), want) {
			t.Errorf("%s: %s", name, model.Dumps(c))
		}
	}
}

// Doctor fails a recipe command whose first word uses BARN_RECIPE outside double quotes when the folder
// has a space, since the shell would split it; a quoted reference passes.
func TestDoctorChecksQuotingOfBarnRecipe(t *testing.T) {
	path, _ := configFile(t)
	dir := filepath.Join(filepath.Dir(path), "my recipes")
	write(t, path, "recipes_dir = \""+dir+"\"\n")
	for name, command := range map[string]string{"bare": "$BARN_RECIPE/check.sh", "quoted": `"$BARN_RECIPE/check.sh"`, "prefix": `"$BARN_RECIPE"/check.sh --x`} {
		write(t, filepath.Join(dir, name, "recipe.toml"), "[steps]\ncheck_launch = { shell = '"+command+"' }\n")
		script(t, filepath.Join(dir, name, "check.sh"))
	}
	_, checks, _ := checksOf(t, "doctor")
	if c := checks["recipe bare step check_launch"]; ok(c) || c.Get("detail") != "$BARN_RECIPE/check.sh needs double quotes: $BARN_RECIPE holds a space" {
		t.Error(model.Dumps(c))
	}
	for _, name := range []string{"quoted", "prefix"} {
		if c := checks["recipe "+name+" step check_launch"]; !ok(c) || c.Get("detail") != filepath.Join(dir, name, "check.sh") {
			t.Errorf("%s: %s", name, model.Dumps(c))
		}
	}
	for value, want := range map[string]string{"/a*b": "a * character", "/a?b": "a ? character", "/a[b": "a [ character", "/plain": ""} {
		spec := config.HandlerSpec{Kind: "shell", Value: "${BARN_INPUT_BIN} run", Env: map[string]string{"BARN_INPUT_BIN": value}}
		c := commands.ShellCheckSpec("x", spec)
		if detail := c.Get("detail").(string); want != "" && (ok(c) || detail != "${BARN_INPUT_BIN} needs double quotes: $BARN_INPUT_BIN holds "+want) {
			t.Errorf("%s: %s", value, model.Dumps(c))
		} else if want == "" && strings.Contains(detail, "needs double quotes") {
			t.Errorf("%s: %s", value, model.Dumps(c))
		}
	}
	if c := commands.ShellCheckSpec("x", config.HandlerSpec{Kind: "shell", Value: "'$BARN_RECIPE/x' y", Env: map[string]string{"BARN_RECIPE": "/a b"}}); strings.Contains(c.Get("detail").(string), "needs double quotes") {
		t.Errorf("single quotes keep the reference as text: %s", model.Dumps(c))
	}
}

// Doctor warns, and exits 0, about an input holding a name, from the user's config or a default;
// the recipe still loads.
func TestDoctorWarnsAboutNamesInInputs(t *testing.T) {
	path, _ := configFile(t)
	dir := filepath.Dir(path)
	write(t, path, "recipes = [\"win\", \"dflt\"]\n[recipe.win]\nwindow = \"w-$BARN_TASK\"\n")
	write(t, filepath.Join(dir, "recipes", "win", "recipe.toml"), "[inputs]\nwindow = { description = \"w\" }\n[events]\n\"task.created\" = { text = \"open $BARN_INPUT_WINDOW\", session = \"new\" }\n")
	write(t, filepath.Join(dir, "recipes", "dflt", "recipe.toml"), "[inputs]\nmsg = { description = \"m\", default = \"done $BARN_RECIPE\" }\n")
	_, checks, _ := checksOf(t, "doctor")
	for _, name := range []string{"recipe win", "recipe dflt", "recipe win inputs", "recipe dflt inputs"} {
		if !ok(checks[name]) {
			t.Errorf("%s: %s", name, model.Dumps(checks[name]))
		}
	}
	_, _, errOut := barn(t, "doctor")
	for _, line := range []string{
		`barn: warning: [recipe."win"] in your config sets window = "w-$BARN_TASK": $BARN_TASK isn't filled in, since an input is fixed text`,
		`barn: warning: dflt's default for msg holds $BARN_RECIPE, which isn't filled in, since an input is fixed text`,
	} {
		if !strings.Contains(errOut, line+"\n") {
			t.Errorf("no %q in %q", line, errOut)
		}
	}
}

// barn new --start takes --recipe and --no-recipe once for both: the picks apply to its start too, and the
// task remembers them as picked by new, so a later command still gets them.
func TestNewStartTakesRecipes(t *testing.T) {
	runner := &run.ScriptedRunner{Script: map[string][]run.Completed{"/bin/sh": {{}}}}
	acct := t.TempDir()
	b := tasksBarn(t, runner, "default_account = \"fake:work\"\nrecipes = [\"extra\"]\n[accounts.fake]\nwork = \""+acct+"\"\n")
	t.Setenv("BARN_FAKE_DIR", filepath.Join(acct, "fake"))
	write(t, filepath.Join(b.Config.RecipesDir, "pick", "recipe.toml"),
		"[steps]\ncheck_launch = { shell = \"pick-launch\" }\ncheck_finish = { shell = \"pick-finish\" }\n[events]\n\"task.created\" = { shell = \"pick-created\" }\n")
	write(t, filepath.Join(b.Config.RecipesDir, "extra", "recipe.toml"), "[steps]\ncheck_launch = { shell = \"extra-launch\" }\n")
	code, _, stderr := barn(t, "new", "fix-auth", "--start", "--no-open", "--recipe", "pick", "--no-recipe", "extra")
	if code != 0 {
		t.Fatal(stderr)
	}
	if got := ranLines(runner); got != "pick-created|pick-launch" {
		t.Fatalf("%q", got)
	}
	task, err := b.Store.Find("fix-auth")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(task.State.Recipes, " ") != "pick" || strings.Join(task.State.NoRecipes, " ") != "extra" {
		t.Fatalf("%v %v", task.State.Recipes, task.State.NoRecipes)
	}
	_, data := runJSON(t, "show", "fix-auth")
	if got := model.Dumps(data.Get("recipes")); got != `[{"name": "pick", "reason": "picked"}, {"name": "extra", "reason": "dropped"}]` {
		t.Fatal(got)
	}
	runner.Calls = nil
	if code, _, stderr := barn(t, "finish", "fix-auth"); code != 0 {
		t.Fatal(stderr)
	}
	if got := ranLines(runner); got != "pick-finish" {
		t.Fatalf("%q", got)
	}
}

// barn new "<text>" --recipe … --start is a one-shot: the task is named from its text, then started.
func TestNewStartWithADerivedName(t *testing.T) {
	runner := &run.ScriptedRunner{Script: map[string][]run.Completed{"/bin/sh": {{}}}}
	acct := t.TempDir()
	b := tasksBarn(t, runner, "default_account = \"fake:work\"\n[accounts.fake]\nwork = \""+acct+"\"\n")
	t.Setenv("BARN_FAKE_DIR", filepath.Join(acct, "fake"))
	write(t, filepath.Join(b.Config.RecipesDir, "quick", "recipe.toml"), "[steps]\ncheck_launch = { shell = \"quick-launch\" }\n")
	barn(t, "new", "fix-the-typo-in-readme")
	code, out, stderr := barn(t, "new", "fix the typo in README", "--recipe", "quick", "--start", "--no-open")
	if code != 0 || !strings.HasPrefix(out, "Created fix-the-typo-in-readme-2 (fix-the-typo-in-readme is taken).\n") {
		t.Fatalf("%d %q %q", code, out, stderr)
	}
	if got := ranLines(runner); got != "quick-launch" {
		t.Fatalf("%q", got)
	}
	task, err := b.Store.Find("fix-the-typo-in-readme-2")
	if err != nil || task.Status != model.InProgress || task.Body != "# fix-the-typo-in-readme-2\n\nfix the typo in README\n" {
		t.Fatalf("%v %v", task, err)
	}
}

func ranLines(r *run.ScriptedRunner) string {
	var got []string
	for _, c := range r.Calls {
		if c.Argv[0] == "/bin/sh" {
			got = append(got, c.Argv[len(c.Argv)-1])
		}
	}
	return strings.Join(got, "|")
}

// The config's own [steps] take a recipe's forms: a list on an act step, false on any step.
func TestConfigShowsStepListsAndFalse(t *testing.T) {
	path, _ := configFile(t)
	write(t, path, "[steps]\ncheck_finish = [{ shell = \"a\" }, { shell = \"b\" }]\nopen_session = false\nsetup_folder = { shell = \"s\" }\n")
	code, out, _ := barn(t, "config")
	for _, line := range []string{`steps.check_finish = [{ shell = "a" }, { shell = "b" }]`, "steps.open_session = false", `steps.setup_folder = { shell = "s" }`} {
		if code != 0 || !strings.Contains(out, line+"\n") {
			t.Errorf("no %q in %q", line, out)
		}
	}
	_, data := runJSON(t, "config")
	if got := model.Dumps(dig(data, "config", "steps")); got != `{"check_finish": [{"shell": "a"}, {"shell": "b"}], "open_session": false, "setup_folder": {"shell": "s"}}` {
		t.Error(got)
	}
}
