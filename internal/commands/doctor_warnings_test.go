package commands_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/commands"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

const warnPrefix = "barn: warning: "

// doctorWarnings are doctor's warnings, without their prefix. No harness runs: the runner answers nothing.
func doctorWarnings(t *testing.T) []string {
	t.Helper()
	_, _, errOut := barn(t, "doctor")
	var out []string
	for _, line := range strings.Split(errOut, "\n") {
		if text, ok := strings.CutPrefix(line, warnPrefix); ok {
			out = append(out, text)
		}
	}
	return out
}

func same(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func recipeFile(b *app.Barn, name string) string {
	return filepath.Join(b.Config.RecipesDir, name, "recipe.toml")
}

func TestDoctorWarnsAboutALimitHandlerNoHarnessCanTrigger(t *testing.T) {
	const tail = " never runs: no account's harness reads usage, so nothing raises harness.limit"
	const handlers = "[steps]\non_limit = { shell = \"true\" }\n[events]\n\"harness.limit\" = { shell = \"true\" }\n"
	for accounts, silent := range map[string]bool{
		"":                               false,
		"[accounts.grok]\na = \"~/a\"\n": false,
		"[accounts.claude-code]\na = \"~/a\"\n[harness.claude-code]\nusage = \"off\"\n": false,
		"[accounts.claude-code]\na = \"~/a\"\n":                                         true,
		"[accounts.grok]\na = \"~/a\"\n[accounts.codex]\na = \"~/a\"\n":                 true,
		"[accounts.fake]\na = \"~/a\"\n":                                                true,
	} {
		b := tasksBarn(t, &run.ScriptedRunner{Lenient: true}, "recipes = [\"top\"]\n"+accounts+handlers)
		write(t, recipeFile(b, "top"), "includes = [\"auto\"]\n")
		write(t, recipeFile(b, "auto"), handlers)
		write(t, recipeFile(b, "unlisted"), handlers)
		if silent {
			same(t, doctorWarnings(t))
			continue
		}
		same(t, doctorWarnings(t), "steps.on_limit"+tail, `events."harness.limit"`+tail,
			"recipe auto steps.on_limit"+tail, `recipe auto events."harness.limit"`+tail)
	}
	tasksBarn(t, &run.ScriptedRunner{Lenient: true}, "[steps]\non_limit = false\n")
	same(t, doctorWarnings(t))
}

func TestDoctorWarnsAboutASkillOnlySomeAccountsHave(t *testing.T) {
	b := tasksBarn(t, &run.ScriptedRunner{Lenient: true}, "[accounts.claude-code]\nhas = \"~/has\"\nlacks = \"~/lacks\"\n"+
		"[accounts.codex]\na = \"~/lacks\"\n[steps]\nstart_message = { skill = \"/work-on-task fast\", text = \"x\" }\n")
	home := os.Getenv("HOME")
	write(t, recipeFile(b, "r"), "[inputs]\nskill = { description = \"d\", default = \"up\" }\nother = { description = \"d\" }\n"+
		"[steps]\ncontinue_message = { skill = \"/pick-$BARN_INPUT_SKILL\" }\nstart_message = { skill = \"/$BARN_INPUT_OTHER\" }\n")
	same(t, doctorWarnings(t)) // none has them: they may be bundled, from a plugin or in the project
	write(t, filepath.Join(home, "has", "skills", "tasks", "SKILL.md"), "---\nname: work-on-task\n---\nx\n")
	write(t, filepath.Join(home, "has", "commands", "pick-up.md"), "")
	same(t, doctorWarnings(t),
		"steps.start_message starts with /work-on-task, which claude-code:lacks doesn't have but claude-code:has does",
		"recipe r steps.continue_message starts with /pick-up, which claude-code:lacks doesn't have but claude-code:has does")
	write(t, filepath.Join(home, "lacks", "skills", "work-on-task", "SKILL.md"), "")
	write(t, filepath.Join(home, "lacks", "commands", "pick-up.md"), "")
	same(t, doctorWarnings(t))
}

// An account a recipe names must exist only when the recipe is in effect: one that matches no task blocks no
// task, and doctor fails it when it's listed and warns when it isn't.
func TestAnUndefinedAccountBlocksOnlyTheTasksItsRecipeAppliesTo(t *testing.T) {
	const accounts = "default_account = \"fake:work\"\n[accounts.fake]\nwork = \"~/work\"\n"
	const text = "[inputs]\nto = { description = \"d\", default = \"claude-code:personal\" }\n[steps]\non_limit = { switch_to = \"$BARN_INPUT_TO\" }\n"
	const problem = `recipe r: steps.on_limit.switch_to (input "to"): no account "claude-code:personal" under [accounts]; the accounts are fake:work`
	b := tasksBarn(t, &run.ScriptedRunner{Lenient: true}, "recipes = [\"top\"]\n"+accounts)
	write(t, recipeFile(b, "top"), "includes = [\"r\"]\nmatch = { repo = \"work-app\" }\n")
	write(t, recipeFile(b, "r"), "match = { repo = \"work-app\" }\n"+text)
	for _, argv := range [][]string{{"new", "a", "x"}, {"start", "a", "--no-open"}, {"finish", "a"}, {"reopen", "a", "--no-open"}, {"reset", "a"}, {"show", "a"}, {"recipe", "show", "r"}} {
		if code, _, errOut := barn(t, argv...); code != 0 {
			t.Errorf("%v: %d %s", argv, code, errOut)
		}
	}
	where := " (in " + recipeFile(b, "r") + ")"
	if code, _, errOut := barn(t, "start", "a", "--no-open", "--recipe", "r"); code != 1 || !strings.Contains(errOut, "E005 config: "+problem+where) {
		t.Errorf("%d %s", code, errOut)
	}
	_, checks, _ := checksOf(t, "doctor")
	if c := checks["recipe r accounts"]; c == nil || ok(c) || !strings.Contains(c.Get("detail").(string), problem) {
		t.Errorf("%v", checks)
	}
	same(t, doctorWarnings(t))

	b = tasksBarn(t, &run.ScriptedRunner{Lenient: true}, accounts)
	write(t, recipeFile(b, "r"), text)
	_, checks, _ = checksOf(t, "doctor")
	if c, has := checks["recipe r accounts"]; has || !ok(checks["recipe r"]) {
		t.Error(c, checks["recipe r"])
	}
	same(t, doctorWarnings(t), problem+" (in "+recipeFile(b, "r")+")")
}

func TestDoctorWarnsAboutAMatchKeyATypoAwayFromAKnownOne(t *testing.T) {
	b := tasksBarn(t, &run.ScriptedRunner{Lenient: true}, "")
	write(t, recipeFile(b, "r"), "match = { craeted = \"*\", team = \"*\", repo = \"*\", workdir = \"x\" }\n")
	same(t, doctorWarnings(t), `recipe r match.workdir: no TASK.md has "workdir" (did you mean "work_dir"?)`)
	write(t, filepath.Join(b.Config.TasksDir, "old", "TASK.md"), "---\nworkdir: x\n---\n# old\n")
	same(t, doctorWarnings(t), "old: unknown key workdir (did you mean work_dir?)")
}

func TestDoctorPrintsTheConfigsWarnings(t *testing.T) {
	tasksBarn(t, &run.ScriptedRunner{Lenient: true}, "[harness.fake]\nargs = [\"--api-key\", \"hunter2\"]\n")
	same(t, doctorWarnings(t), "harness.fake.args gives --api-key a value: args show in the process list, so keep secrets out of them")
	if code, _, _ := barn(t, "doctor"); code != 1 { // the tasks folder is missing
		t.Error(code)
	}
}

func TestDoctorFailsAScriptThatIsntExecutable(t *testing.T) {
	testutil.Isolated(t)
	path := filepath.Join(t.TempDir(), "hook.sh")
	write(t, path, "#!/bin/sh\n")
	if c := commands.ShellCheck("x", path+" a"); ok(c) || c.Get("detail") != path+" isn't executable (chmod +x)" {
		t.Error(c.Get("detail"))
	}
	if c := commands.ShellCheck("x", "sh "+path); !ok(c) {
		t.Error(c.Get("detail"))
	}
	script(t, path)
	if c := commands.ShellCheck("x", path+" a"); !ok(c) || c.Get("detail") != path {
		t.Error(c.Get("detail"))
	}
}

// loadsQuietly checks that text loads as a config, with recipe (when it isn't "") as one of its recipes, and that
// doctor warns about nothing but a recipe that isn't installed.
func loadsQuietly(t *testing.T, where, text, recipe string) {
	t.Helper()
	testutil.Isolated(t)
	path := filepath.Join(t.TempDir(), "config.toml")
	write(t, path, text)
	cfg, err := config.LoadConfig(path, nil)
	if err != nil {
		t.Errorf("%s: %v\n%s", where, err, text)
		return
	}
	if recipe != "" {
		write(t, filepath.Join(cfg.RecipesDir, "example", "recipe.toml"), recipe)
		if _, err := cfg.LoadRecipe("example", "docs"); err != nil {
			t.Errorf("%s: %v\n%s", where, err, recipe)
			return
		}
	}
	commands.SetLoad(t, app.FromConfig(cfg, &run.ScriptedRunner{Lenient: true}))
	for _, w := range doctorWarnings(t) {
		if !strings.HasSuffix(w, "which isn't a recipe") {
			t.Errorf("%s: %s", where, w)
		}
	}
}

// viewLoadsQuietly checks that view loads as a view.toml next to a config with accounts, and that doctor warns
// about nothing.
func viewLoadsQuietly(t *testing.T, where, accounts, view string) {
	t.Helper()
	testutil.Isolated(t)
	path := filepath.Join(t.TempDir(), "config.toml")
	write(t, path, accounts)
	cfg, err := config.LoadConfig(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(cfg.ViewsDir, "example", "view.toml"), view)
	if _, err := cfg.LoadView("example", "docs"); err != nil {
		t.Errorf("%s: %v\n%s", where, err, view)
		return
	}
	commands.SetLoad(t, app.FromConfig(cfg, &run.ScriptedRunner{Lenient: true}))
	for _, w := range doctorWarnings(t) {
		t.Errorf("%s: %s", where, w)
	}
}

// Every TOML example in the docs still loads, and doctor has nothing to say about it. A fragment without
// [accounts] gets the accounts that the docs' first config defines.
func TestTheDocsExamplesLoadWithNoWarning(t *testing.T) {
	const accounts = "\n[accounts.claude-code]\nwork = \"~/.claude\"\npersonal = \"~/.claude-personal\"\n"
	block := regexp.MustCompile("(?s)```toml\n(.*?)```")
	inRecipe := regexp.MustCompile(`(?m)^(description|match|includes) = |^\[(inputs|match)\]|\$BARN_RECIPE`)
	inView := regexp.MustCompile(`(?m)^shell = `)
	configs, recipes, views := 0, 0, 0
	pages := []string{"../../README.md"}
	err := filepath.WalkDir("../../docs/pages", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && filepath.Ext(path) == ".md" {
			pages = append(pages, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, page := range pages {
		data, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range block.FindAllStringSubmatch(string(data), -1) {
			text := dedent(m[1])
			switch {
			case inView.MatchString(text):
				views++
				viewLoadsQuietly(t, page, accounts, text)
			case inRecipe.MatchString(text):
				recipes++
				loadsQuietly(t, page, accounts, text)
			case strings.Contains(text, "[accounts."):
				configs++
				if !strings.Contains(text, "[accounts.claude-code]") {
					text += accounts
				}
				loadsQuietly(t, page, text, "")
			default:
				configs++
				loadsQuietly(t, page, text+accounts, "")
			}
		}
	}
	if configs < 10 || recipes < 5 || views < 2 {
		t.Errorf("found only %d configs, %d recipes and %d views", configs, recipes, views)
	}
}

// dedent removes the indentation a code block gets inside a list item.
func dedent(text string) string {
	lines := strings.Split(text, "\n")
	indent := -1
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			if n := len(line) - len(strings.TrimLeft(line, " ")); indent < 0 || n < indent {
				indent = n
			}
		}
	}
	for i, line := range lines {
		lines[i] = line[min(indent, len(line)-len(strings.TrimLeft(line, " "))):]
	}
	return strings.Join(lines, "\n")
}

// The config scripts/try.sh writes, as it is and with its on_limit uncommented, and barn init's starter config,
// with no harness and with every harness on PATH, load with no warning.
func TestTheStarterConfigsLoadWithNoWarning(t *testing.T) {
	data, err := os.ReadFile("../../scripts/try.sh")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)cat >"\$BARN_CONFIG" <<EOF\n(.*?)\nEOF\n`).FindSubmatch(data)
	if m == nil {
		t.Fatal("no config in try.sh")
	}
	text := strings.ReplaceAll(string(m[1]), "$dir", t.TempDir())
	loadsQuietly(t, "try.sh", text, "")
	loadsQuietly(t, "try.sh with on_limit", strings.NewReplacer("# [steps]", "[steps]", "# on_limit", "on_limit").Replace(text), "")

	for _, found := range []string{"", "/usr/local/bin/found"} {
		path, _ := configFile(t)
		commands.SetWhich(t, func(string) string { return found })
		if code, _, errOut := barn(t, "init"); code != 0 || errOut != "" {
			t.Fatal(code, errOut)
		}
		starter, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		loadsQuietly(t, "barn init", string(starter), "")
	}
}

// Every Go version the README and the install page name is the one on go.mod's go line, and each names one.
func TestTheDocsNameGoModsGoVersion(t *testing.T) {
	mod, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	want := regexp.MustCompile(`(?m)^go (\S+)`).FindSubmatch(mod)
	if want == nil {
		t.Fatal("no go line in go.mod")
	}
	version := regexp.MustCompile(`\bGo (?:(?:>=|≥) ?)?v?(\d+(?:\.\d+)*)`)
	for _, path := range []string{"../../README.md", "../../docs/pages/install.md"} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		named := version.FindAllSubmatch(data, -1)
		if len(named) == 0 {
			t.Errorf("%s names no Go version; go.mod has %s", path, want[1])
		}
		for _, m := range named {
			if string(m[1]) != string(want[1]) {
				t.Errorf("%s says Go %s; go.mod has %s", path, m[1], want[1])
			}
		}
	}
}
