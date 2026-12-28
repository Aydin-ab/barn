package config

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/testutil"
)

const twoAccounts = "[accounts.claude-code]\nwork = \"~/.claude\"\n[accounts.codex]\nmain = \"~/.codex\"\n"

// loadProblem is why text doesn't load as a config, "" when it does.
func loadProblem(t *testing.T, text string) string {
	t.Helper()
	path := write(t, t.TempDir(), text)
	_, err := LoadConfig(path, nil)
	return problemIn(t, err, path)
}

// recipeProblem is why the recipe r with text can't take effect under config, "" when it does; inConfig is whether
// the config is the file to fix.
func recipeProblem(t *testing.T, config, text string, inConfig bool) string {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(recipe(t, dir, "r", text), RecipeFile)
	cfg := mustLoad(t, write(t, dir, config))
	if inConfig {
		file = cfg.Path
	}
	r, err := cfg.LoadRecipe("r", "--recipe")
	if err == nil {
		err = cfg.UndefinedAccount(r)
	}
	return problemIn(t, err, file)
}

func problemIn(t *testing.T, err error, path string) string {
	t.Helper()
	if err == nil {
		return ""
	}
	e := code(t, err)
	got, found := strings.CutSuffix(e.Message, " (in "+path+")")
	if e.Code != "E005" || !found {
		t.Errorf("%s %s\nwant E005 in %s", e.Code, e.Message, path)
	}
	return strings.TrimPrefix(got, "config: ")
}

func TestAnUndefinedAccountIsE005(t *testing.T) {
	testutil.Isolated(t)
	const list = " under [accounts]; the accounts are claude-code:work, codex:main"
	for text, want := range map[string]string{
		"default_account = \"claude-code:wrok\"\n" + twoAccounts:                                                            `default_account: no account "claude-code:wrok" (did you mean "claude-code:work"?)` + list,
		"default_account = \"claude-cod:work\"\n" + twoAccounts:                                                             `default_account: no account "claude-cod:work" (did you mean "claude-code:work"?)` + list,
		"default_account = \"codex:work\"\n" + twoAccounts:                                                                  `default_account: no account "codex:work"` + list,
		twoAccounts + "[steps]\nwrite_task = { text = \"p\", account = \"codex:x\", session = \"new\" }\n":                  `steps.write_task.account: no account "codex:x"` + list,
		twoAccounts + "[steps]\non_limit = { switch_to = \"codex:mian\" }\n":                                                `steps.on_limit.switch_to: no account "codex:mian" (did you mean "codex:main"?)` + list,
		twoAccounts + "[events]\n\"*\" = [{ shell = \"a\" }, { text = \"p\", account = \"codex:x\", session = \"new\" }]\n": `events."*"[1].account: no account "codex:x"` + list,
		"default_account = \"codex:main\"\n":                                                                                `default_account: no account "codex:main" under [accounts]; none is defined`,
		"default_account = \"codex:main\"\n" + twoAccounts:                                                                  "",
	} {
		if got := loadProblem(t, text); got != want {
			t.Errorf("%s\ngot  %s\nwant %s", text, got, want)
		}
	}
}

// A recipe's account is checked once its inputs are filled. The user's own value is fixed in the config, a
// default or a written account in the recipe, and an input with no value isn't checked yet.
func TestARecipesUndefinedAccountIsE005(t *testing.T) {
	testutil.Isolated(t)
	const text = "[inputs]\nto = { description = \"d\" }\n[steps]\non_limit = { switch_to = \"$BARN_INPUT_TO\" }\n"
	const tail = " under [accounts]; the accounts are claude-code:work, codex:main"
	if got := recipeProblem(t, twoAccounts+"[recipe.r]\nto = \"codex:man\"\n", text, true); got !=
		`recipe r: steps.on_limit.switch_to (input "to"): no account "codex:man" (did you mean "codex:main"?)`+tail {
		t.Error(got)
	}
	if got := recipeProblem(t, twoAccounts, strings.Replace(text, "\"d\"", "\"d\", default = \"grok:a\"", 1), false); got !=
		`recipe r: steps.on_limit.switch_to (input "to"): no account "grok:a"`+tail {
		t.Error(got)
	}
	if got := recipeProblem(t, twoAccounts, "[events]\n\"task.started\" = { text = \"p\", account = \"grok:a\", session = \"new\" }\n", false); got !=
		`recipe r: events."task.started".account: no account "grok:a"`+tail {
		t.Error(got)
	}
	for _, config := range []string{twoAccounts, twoAccounts + "[recipe.r]\nto = \"codex:main\"\n"} {
		if got := recipeProblem(t, config, text, false); got != "" {
			t.Error(got)
		}
	}
}

// An input that is only part of the account is named too, with the config as the file to fix when any is the user's.
func TestAnUndefinedAccountNamesEveryInputItIsMadeOf(t *testing.T) {
	testutil.Isolated(t)
	const inputs = "[inputs]\nharness = { description = \"d\", default = \"codex\" }\nwho = { description = \"d\", default = \"mian\" }\n"
	const tail = `: no account "codex:mian" (did you mean "codex:main"?) under [accounts]; the accounts are claude-code:work, codex:main`
	const list = "[events]\n\"task.started\" = [{ shell = \"true\" }, { text = \"p\", account = \"codex:${BARN_INPUT_WHO}\", session = \"new\" }]\n"
	const whole = "[steps]\non_limit = { switch_to = \"$BARN_INPUT_HARNESS:$BARN_INPUT_WHO\" }\n"
	const yours = "[recipe.r]\nwho = \"mian\"\n"
	for _, c := range []struct {
		config, text, where string
		inConfig            bool
	}{
		{"", list, `events."task.started"[1].account (input "who")`, false},
		{yours, list, `events."task.started"[1].account (input "who")`, true},
		{yours, whole, `steps.on_limit.switch_to (input "harness", "who")`, true},
		{yours, "[steps]\non_limit = { switch_to = \"codex:mian\" }\n", "steps.on_limit.switch_to", false},
	} {
		if got := recipeProblem(t, twoAccounts+c.config, inputs+c.text, c.inConfig); got != "recipe r: "+c.where+tail {
			t.Errorf("%s%s: %s", c.config, c.text, got)
		}
	}
}

func TestArgsThatSetABarnFlagAreE005(t *testing.T) {
	testutil.Isolated(t)
	both := func(text, want string) {
		t.Helper()
		if got := loadProblem(t, twoAccounts+text); got != want {
			t.Errorf("%s\ngot  %s\nwant %s", text, got, want)
		}
		if want != "" {
			want = "recipe r: " + want
		}
		if got := recipeProblem(t, twoAccounts, text, false); got != want {
			t.Errorf("recipe %s\ngot  %s\nwant %s", text, got, want)
		}
	}
	for harness, flags := range map[string][]string{
		"claude-code": {"-p", "--print", "--output-format", "--input-format", "--resume", "-r", "--continue", "-c", "--session-id", "--fork-session", "--bg", "-n", "--name"},
		"codex":       {"--json", "--skip-git-repo-check"},
		"grok":        {"--prompt-file", "--output-format", "-s", "--session-id", "--cwd", "-r", "--resume"},
	} {
		for _, flag := range flags {
			want := "harness." + harness + ".args: " + flag + " is set by Barn; remove it"
			both("[harness."+harness+"]\nargs = [\"--model\", \"x\", \""+flag+"\"]\n", want)
			both("[harness."+harness+"]\nargs = [\""+flag+"=x\"]\n", want)
		}
	}
	both("[steps]\nwrite_task = { text = \"p\", account = \"codex:main\", args = [\"--json\"], session = \"new\" }\n",
		"steps.write_task.args: --json is set by Barn; remove it")
	for _, fine := range []string{
		"[harness.claude-code]\nargs = [\"--model\", \"opus\", \"--verbose\", \"--json\", \"--resumes\", \"--\", \"-p\"]\n",
		"[harness.codex]\nargs = [\"-c\", \"model=x\", \"-p\", \"work\"]\n",
		"[harness.fake]\nargs = [\"--resume\", \"-p\"]\n",
		"[harness.grok]\nargs = [\"-p\", \"--single\", \"--prompt-json\", \"-c\", \"--continue\", \"--fork-session\", \"-m\", \"--model\", \"--add-dir\"]\n",
		"[steps]\nwrite_task = { text = \"p\", account = \"claude-code:work\", args = [\"--json\"], session = \"new\" }\n",
		"[steps]\nwrite_task = { text = \"p\", args = [\"--json\"], session = \"new\" }\n",
	} {
		both(fine, "")
	}
	// With no account of its own, an agent launches on default_account.
	const onDefault = "[steps]\nwrite_task = { text = \"p\", args = [\"--json\"], session = \"new\" }\n"
	if got := loadProblem(t, "default_account = \"codex:main\"\n"+twoAccounts+onDefault); got != "steps.write_task.args: --json is set by Barn; remove it" {
		t.Error(got)
	}
	const input = "[inputs]\nflag = { description = \"d\", default = \"--json\" }\n[harness.codex]\nargs = [\"$BARN_INPUT_FLAG\"]\n"
	if got := recipeProblem(t, twoAccounts, input, false); got != "recipe r: harness.codex.args: --json is set by Barn; remove it" {
		t.Error(got)
	}
}

func TestASentMessagesSession(t *testing.T) {
	testutil.Isolated(t)
	both := func(text, want string) {
		t.Helper()
		if got := loadProblem(t, twoAccounts+text); got != want {
			t.Errorf("%s\ngot  %s\nwant %s", text, got, want)
		}
		if want != "" {
			want = "recipe r: " + want
		}
		if got := recipeProblem(t, twoAccounts, text, false); strings.TrimPrefix(got, "recipe r: ") != strings.TrimPrefix(want, "recipe r: ") {
			t.Errorf("recipe %s\ngot  %s\nwant %s", text, got, want)
		}
	}
	for _, session := range []string{"task"} {
		handler := "{ text = \"p\", session = \"" + session + "\" }"
		const why = ": there's no task session there; write session = \"new\""
		both("[steps]\nwrite_task = "+handler+"\n", `steps.write_task can't take session = "`+session+`"`+why)
		for _, kind := range []string{"harness.limit", "task.created", "task.removed"} {
			both("[events]\n\""+kind+"\" = [{ shell = \"true\" }, "+handler+"]\n", `events."`+kind+`" can't take session = "`+session+`"`+why)
		}
		both("[events]\n\"task.finished\" = "+handler+"\n\"*\" = "+handler+"\n", "")
		both("[events]\n\"task.finished\" = { text = \"p\", account = \"codex:main\", session = \""+session+"\" }\n",
			`a message with session = "`+session+`" takes no account: it goes to the task's session, on its account`)
	}
	both("[steps]\nwrite_task = { text = \"p\", account = \"codex:main\", session = \"new\" }\n[events]\n\"harness.limit\" = { text = \"p\", session = \"new\" }\n", "")
	both("[events]\n\"task.finished\" = { text = \"p\", session = \"other\" }\n", `a message's session is "other": write "new" or "task"`)
	both("[events]\n\"task.finished\" = { text = \"p\", session = \"fork\" }\n", `a message's session is "fork": write "new" or "task"`)
	// The task's session can be on any harness, so default_account's flags don't matter.
	if got := loadProblem(t, "default_account = \"codex:main\"\n"+twoAccounts+"[events]\n\"task.finished\" = { text = \"p\", session = \"task\", args = [\"--json\"] }\n"); got != "" {
		t.Error(got)
	}
}

func TestAValueForAnUndeclaredInputIsE005(t *testing.T) {
	testutil.Isolated(t)
	const text = "[inputs]\nwindow = { description = \"w\" }\nmsg = { description = \"m\" }\n"
	if got := recipeProblem(t, "[recipe.r]\nwindow = \"a\"\nwidnow = \"b\"\n", text, true); got !=
		`[recipe."r"] sets "widnow" (did you mean "window"?), which r doesn't declare in [inputs]; its inputs are window, msg` {
		t.Error(got)
	}
	if got := recipeProblem(t, "[recipe.r]\nx = \"b\"\n", "", true); got !=
		`[recipe."r"] sets "x", which r doesn't declare in [inputs]; it has no inputs` {
		t.Error(got)
	}
}

func TestAnUnknownBarnEventKindIsE005(t *testing.T) {
	testutil.Isolated(t)
	const kinds = " in [events]; Barn's kinds are task.created, task.started, task.switched, task.finished, task.reopened, task.restored, task.restarted, task.reset, task.removed, task.stopped, barn.handler_failed"
	for kind, want := range map[string]string{
		"task.finsihed":       `unknown event kind "task.finsihed" (did you mean "task.finished"?)` + kinds,
		"task.paused":         `unknown event kind "task.paused"` + kinds,
		"barn.handler_faield": `unknown event kind "barn.handler_faield" (did you mean "barn.handler_failed"?)` + kinds,
	} {
		text := "[events]\n\"" + kind + "\" = { shell = \"a\" }\n"
		if got := loadProblem(t, text); got != want {
			t.Error(got)
		}
		if got := recipeProblem(t, "", text, false); got != "recipe r: "+want {
			t.Error(got)
		}
	}
	for _, kind := range append([]string{"*", "harness.limit", "harness.reset", "harness.other", "mine", "tasks"}, ownKinds...) {
		if got := loadProblem(t, "[events]\n\""+kind+"\" = { shell = \"a\" }\n"); got != "" {
			t.Error(got)
		}
	}
}

// ownKinds is every task.* and barn.* kind in the code that raises events.
func TestOwnKindsAreTheOnesBarnRaises(t *testing.T) {
	var raised []string
	for _, path := range []string{"../lifecycle/lifecycle.go", "../hooks/hooks.go", "../watch/watch.go"} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`"((?:task|barn)\.[a-z_]+)"`).FindAllStringSubmatch(string(data), -1) {
			raised = append(raised, m[1])
		}
	}
	slices.Sort(raised)
	want := slices.Sorted(slices.Values(ownKinds))
	if got := slices.Compact(raised); !slices.Equal(got, want) {
		t.Errorf("raised %v, known %v", got, want)
	}
}

func TestUnknownNamesSuggestTheClosest(t *testing.T) {
	testutil.Isolated(t)
	for text, want := range map[string]string{
		"recipse = []\n":                             `unknown key "recipse" (did you mean "recipes"?); the config has`,
		"[harness.claud-code]\n":                     `unknown harness "claud-code" (did you mean "claude-code"?) in [harness.claud-code]`,
		"[accounts.codx]\na = \"~/a\"\n":             `unknown harness "codx" (did you mean "codex"?) in [accounts.codx]`,
		"[steps]\nopen_sesion = { shell = \"a\" }\n": `unknown step "open_sesion" (did you mean "open_session"?); the steps are`,
	} {
		if got := loadProblem(t, text); !strings.HasPrefix(got, want) {
			t.Errorf("%s: %s", text, got)
		}
	}
	for text, want := range map[string]string{
		"step = 1\n": `unknown key "step" (did you mean "steps"?); a recipe has`,
		"[inputs]\nroot = { description = \"d\" }\n[steps]\nsetup_folder = { shell = 'x \"$BARN_INPUT_ROOTS\"' }\n": `uses $BARN_INPUT_ROOTS, which it doesn't declare under [inputs] (did you mean "$BARN_INPUT_ROOT"?)`,
		"[harness.grokk]\nargs = []\n":               `unknown harness "grokk" (did you mean "grok"?)`,
		"[steps]\ncheck_finsh = { shell = \"a\" }\n": `unknown step "check_finsh" (did you mean "check_finish"?)`,
	} {
		if got := recipeProblem(t, "", text, false); !strings.Contains(got, want) {
			t.Errorf("%s: %s", text, got)
		}
	}

	dir := t.TempDir()
	recipe(t, dir, "worktree", "")
	recipe(t, dir, "top", "includes = [\"worktre\"]\n")
	cfg := mustLoad(t, write(t, dir, "recipes = [\"wroktree\"]\n[recipe.worktee]\nx = \"y\"\n"))
	const want = `(did you mean "worktree"?)`
	if _, err := cfg.Apply(nil, nil, nil); err == nil || !strings.Contains(err.Error(), `unknown recipe "wroktree" `+want+` in recipes: no folder`) {
		t.Error(err)
	}
	if _, err := cfg.LoadRecipe("worktrees", "--recipe"); err == nil || !strings.Contains(err.Error(), `unknown recipe "worktrees" `+want+` in --recipe`) {
		t.Error(err)
	}
	if _, err := cfg.Tree("top", "recipes"); err == nil || !strings.Contains(err.Error(), `unknown recipe "worktre" `+want+` in top includes worktre`) {
		t.Error(err)
	}
	if got := cfg.RecipeWarnings(); len(got) != 1 || got[0] != `[recipe."worktee"] in your config is for "worktee", which isn't a recipe `+want {
		t.Errorf("%q", got)
	}
}

func warnings(t *testing.T, config, recipeText string) string {
	t.Helper()
	dir := t.TempDir()
	recipe(t, dir, "r", recipeText)
	return strings.Join(mustLoad(t, write(t, dir, config)).Warnings(), "\n")
}

func TestWarnsAboutAccountsSharingASignInFolder(t *testing.T) {
	home := testutil.Isolated(t)
	if err := os.Mkdir(filepath.Join(home, "one"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, "one"), filepath.Join(home, "link")); err != nil {
		t.Fatal(err)
	}
	got := warnings(t, "[accounts.codex]\na = \"~/one\"\nb = \"~/two\"\nc = \"~/one/\"\nd = \"~/link\"\n[accounts.grok]\na = \"~/one\"\n", "")
	if want := "codex:a and codex:c and codex:d share the sign-in folder " + filepath.Join(home, "one") + ", so they're one login; give each its own folder"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestWarnsAboutSecretsInArgsWithoutShowingThem(t *testing.T) {
	testutil.Isolated(t)
	const why = ": args show in the process list, so keep secrets out of them"
	const key = "sk-test-0123456789abcdef"
	for args, want := range map[string]string{
		`"--api-key", "hunter2"`:                     " gives --api-key a value" + why,
		`"--token=hunter2"`:                          " gives --token a value" + why,
		`"--github-token", "$GH"`:                    " gives --github-token a value" + why,
		`"--password", "` + key + `"`:                " gives --password a value" + why,
		`"--model", "x", "KEY=` + key + `"`:          "[2] looks like a secret" + why,
		`"--token"`:                                  "",
		`"--token", "--model"`:                       "",
		`"--max-tokens", "100"`:                      "",
		`"--api-key-file", "~/key"`:                  "",
		`"task-management-of-2026-tasks"`:            "",
		`"sk-learn-classifier-model"`:                "",
		`"--add-dir", "/src/sk-learn-2024-projects"`: "",
		`"--add-dir=/src/sk-learn-2024-projects"`:    "",
		`"--add-dir", "sk-learn-2024-projects/a"`:    "",
		`"--add-dir", "~sk-learn-2024-projects"`:     "",
		`"--add-dir", ".sk-learn-2024-projects"`:     "",
		`"--header=` + key + `"`:                     "[0] looks like a secret" + why,
		`"--password", "a/b"`:                        " gives --password a value" + why,
	} {
		full := func(where string) string {
			if want == "" {
				return ""
			}
			return where + want
		}
		text := "[harness.codex]\nargs = [" + args + "]\n"
		if got := warnings(t, text, ""); got != full("harness.codex.args") {
			t.Errorf("config %s: %q", args, got)
		}
		if got := warnings(t, "", text); got != full("recipe r harness.codex.args") {
			t.Errorf("recipe %s: %q", args, got)
		}
		handler := "[events]\n\"task.started\" = { text = \"p\", args = [" + args + "], session = \"new\" }\n"
		if got := warnings(t, handler, ""); got != full(`events."task.started".args`) {
			t.Errorf("handler %s: %q", args, got)
		}
		if got := warnings(t, "", handler); got != full(`recipe r events."task.started".args`) {
			t.Errorf("recipe handler %s: %q", args, got)
		}
	}
}

func TestWarnsAboutAnEventKindNothingRaises(t *testing.T) {
	testutil.Isolated(t)
	for kind, want := range map[string]string{
		"harness.limits": `events."harness.limits" never runs: no harness raises "harness.limits" (did you mean "harness.limit"?)`,
		"Task.started":   `events."Task.started" never runs: no harness raises "Task.started" (did you mean "task.started"?)`,
		"deploy.done":    `events."deploy.done" never runs: no harness raises "deploy.done"`,
		"harness.limit":  "",
		"*":              "",
		"task.created":   "",
	} {
		text := "[events]\n\"" + kind + "\" = { shell = \"a\" }\n"
		if got := warnings(t, text, ""); got != want {
			t.Errorf("%s: %q", kind, got)
		}
		if want != "" {
			want = "recipe r " + want
		}
		if got := warnings(t, "", text); got != want {
			t.Errorf("recipe %s: %q", kind, got)
		}
	}
}

// A #:schema line that names a local copy goes stale as Barn changes, so doctor points it at the release.
func TestWarnsAboutALocalSchemaCopy(t *testing.T) {
	testutil.Isolated(t)
	for config, want := range map[string]string{
		"#:schema ./config.schema.json\n": "#:schema ./config.schema.json is a local copy, which goes stale as Barn changes: write #:schema " + SchemaURL,
		"#:schema " + SchemaURL + "\n":    "",
		"tasks_dir = \"~/T\"\n":           "",
	} {
		if got := warnings(t, config, ""); got != want {
			t.Errorf("%q: %q", config, got)
		}
	}
}
