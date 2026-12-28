package config

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/testutil"
)

const userConfig = `
tasks_dir = "~/Tasks"
default_account = "claude-code:work"
recipes = ["create-task", "worktree", "auto-switch"]

[accounts.claude-code]
work = "~/.claude"
personal = "~/.config/claude-personal"

[recipe.create-task]
account = "claude-code:work"

[recipe.worktree]
root = "~/Coding"

[recipe.auto-switch]
to = "claude-code:personal"
`

// A config shaped like a real user's loads.
func TestUserShapedConfigLoads(t *testing.T) {
	testutil.Isolated(t)
	cfg := mustLoad(t, write(t, t.TempDir(), userConfig))
	if cfg.DefaultOn != "claude-code:work" || len(cfg.Recipes) != 3 || len(cfg.AllAccounts()) != 2 {
		t.Fatal(cfg.DefaultOn, cfg.Recipes, cfg.AllAccounts())
	}
	if cfg.inputs.Len() != 3 {
		t.Fatal(cfg.inputs)
	}
}

// Every documented config key loads.
func TestEveryListedKeyLoads(t *testing.T) {
	testutil.Isolated(t)
	text := "state_dir = \"~/state\"\ncache_dir = \"~/cache\"\nrecipes_dir = \"~/recipes\"\ncookbooks_dir = \"~/cookbooks\"\n" + userConfig + `
[accounts.codex]
main = "~/.codex"

[accounts.grok]
main = "~/.grok"

[harness.claude-code]
usage = "probe"
usage_interval = "15m"
args = ["--verbose"]

[harness.codex]
usage = "off"

[harness.grok]
args = []

[harness.fake]
dir = "~/fake"

[steps]
write_task = { text = "/my-intake $BARN_TEXT", account = "claude-code:work", session = "new" }
on_limit = { switch_to = "claude-code:personal" }
open_session = [{ shell = 'notify "$BARN_TASK"' }, { shell = 'open "$BARN_ATTACH"' }]

[events]
"task.finished" = [{ shell = "log-done" }]
"*" = [{ shell = "all" }]

[watch]
interval = "60s"
`
	mustLoad(t, write(t, t.TempDir(), text))
}

// An unknown top-level key, a [harness.<h>] table for a harness Barn doesn't have, and a
// usage other than probe or off are E005 with the config's path.
func TestUnknownKeysAndBadUsageAreE005(t *testing.T) {
	testutil.Isolated(t)
	for text, want := range map[string]string{
		"taks_dir = \"~/Tasks\"\n":                     `unknown key "taks_dir" (did you mean "tasks_dir"?); the config has tasks_dir, state_dir, cache_dir, default_account`,
		"[harness.nope]\nusage = \"probe\"\n":          `unknown harness "nope" in [harness.nope]; the harnesses are claude-code, codex, fake, grok`,
		"[harness.claude-code]\nusage = \"on\"\n":      `harness.claude-code.usage = "on": write "probe" or "off"`,
		"[harness.codex]\nusage = false\n":             `harness.codex.usage = false: write "probe" or "off"`,
		"[watch]\nintreval = \"30s\"\n":                `unknown key "intreval" (did you mean "interval"?) in [watch]; it has interval, auto`,
		"[harness.codex]\nusage_intreval = \"30m\"\n":  `unknown key "usage_intreval" (did you mean "usage_interval"?) in [harness.codex]; it has usage, usage_interval, args`,
		"[harness.claude-code]\ndir = \"~/x\"\n":       `unknown key "dir" in [harness.claude-code]; it has usage, usage_interval, args`,
		"[harness.grok]\ncolour = 1\n":                 `unknown key "colour" in [harness.grok]; it has usage, usage_interval, args`,
		"[harness.fake]\ndri = \"~/x\"\n":              `unknown key "dri" (did you mean "dir"?) in [harness.fake]; it has usage, usage_interval, args, dir`,
		"[harness.fake]\ndir = 1\n":                    `harness.fake.dir must be a folder path`,
		"[harness.fake]\n\n[colour]\nsky = \"blue\"\n": `unknown key "colour"`,
	} {
		path := write(t, t.TempDir(), text)
		_, err := LoadConfig(path, nil)
		if err == nil {
			t.Errorf("%q loaded", text)
			continue
		}
		e := code(t, err)
		if e.Code != "E005" || !strings.Contains(e.Message, want) || !strings.Contains(e.Message, path) {
			t.Errorf("%q: %s %s", text, e.Code, e.Message)
		}
	}
}

// Every step but write_task refuses a message sent to a session, in [steps] and in a recipe, saying why: a step that
// answers with output or an exit status gets none from it, start_message and continue_message send theirs to the
// session Barn starts, and on open_session and on_limit it would run beside the task.
func TestStepsRefuseASentMessage(t *testing.T) {
	testutil.Isolated(t)
	for _, step := range []string{"choose_account", "setup_folder", "start_message", "continue_message", "check_launch", "check_finish", "open_session", "on_limit"} {
		value := `{ text = "/pick", account = "claude-code:work", session = "new" }`
		if step == "check_launch" || step == "check_finish" || step == "open_session" {
			value = "[" + value + "]"
		}
		want := "steps." + step + " can't take a message: it answers with a handler's output; write a shell handler"
		switch step {
		case "start_message", "continue_message":
			want = "steps." + step + "'s message goes to the session Barn starts, so it takes no session"
		case "check_launch", "check_finish":
			want = "steps." + step + " can't take a message: it answers with a handler's exit status; write a shell handler"
		case "open_session":
			want = "steps.open_session can't take a message: it would start a session of its own, not open the task's; write a shell handler"
		case "on_limit":
			want = "steps.on_limit can't take a message: it would start a session of its own, not move the task; write switch_to or a shell handler"
		}
		_, err := LoadConfig(write(t, t.TempDir(), "[steps]\n"+step+" = "+value+"\n"), nil)
		if err == nil {
			t.Errorf("config %s took a sent message", step)
		} else if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, want) {
			t.Errorf("config %s: %s %s", step, e.Code, e.Message)
		}

		dir := t.TempDir()
		recipe(t, dir, "r", "[steps]\n"+step+" = "+value+"\n")
		cfg := mustLoad(t, write(t, dir, ""))
		_, err = cfg.LoadRecipe("r", "--recipe")
		if err == nil {
			t.Errorf("recipe %s took a sent message", step)
		} else if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, "recipe r: "+want) ||
			!strings.Contains(e.Message, filepath.Join(dir, "recipes", "r", RecipeFile)) {
			t.Errorf("recipe %s: %s %s", step, e.Code, e.Message)
		}
	}

	const account = "[accounts.claude-code]\nwork = \"~/.claude\"\n"
	steps := "[steps]\n" +
		"write_task = { text = \"/create-task $BARN_TEXT\", account = \"claude-code:work\", session = \"new\" }\n"
	cfg := mustLoad(t, write(t, t.TempDir(), account+steps))
	if got := cfg.Steps.Get("write_task").(RecipeStep).Handlers[0]; !reflect.DeepEqual(got, HandlerSpec{Kind: "text", Value: "/create-task $BARN_TEXT", On: "claude-code:work", Session: "new"}) {
		t.Error(got)
	}
	dir := t.TempDir()
	recipe(t, dir, "create-task", steps)
	cfg = mustLoad(t, write(t, dir, account))
	r, err := cfg.LoadRecipe("create-task", "--recipe")
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Steps.Get("write_task").(RecipeStep).Handlers[0]; got.Session != "new" || got.On != "claude-code:work" {
		t.Error(got)
	}
}

// An [accounts.<h>] table for a harness Barn doesn't have is E005 when the config loads.
func TestUnknownAccountsHarnessIsE005(t *testing.T) {
	testutil.Isolated(t)
	path := write(t, t.TempDir(), "[accounts.nope]\nwork = \"~/nope\"\n")
	_, err := LoadConfig(path, nil)
	if err == nil {
		t.Fatal("[accounts.nope] loaded")
	}
	want := `unknown harness "nope" in [accounts.nope]; the harnesses are claude-code, codex, fake, grok`
	if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, want) || !strings.Contains(e.Message, path) {
		t.Errorf("%s %s", e.Code, e.Message)
	}
}

// switch_to works only on on_limit: on any other step, alone or in a list, and on any event, alone or in a
// list, the config and a recipe refuse it when they load; on_limit still takes it.
func TestSwitchToOutsideOnLimitIsRefusedWhenLoading(t *testing.T) {
	testutil.Isolated(t)
	const switchTo = `{ switch_to = "claude-code:x" }`
	cases := map[string]string{
		"[steps]\nchoose_account = " + switchTo + "\n":                                            "steps.choose_account can't take switch_to: it works only on on_limit",
		"[steps]\nwrite_task = " + switchTo + "\n":                                                "steps.write_task can't take switch_to: it works only on on_limit",
		"[steps]\ncheck_launch = [{ shell = 'exit 0' }, " + switchTo + "]\n":                      "steps.check_launch can't take switch_to: it works only on on_limit",
		"[steps]\nopen_session = [" + switchTo + "]\n":                                            "steps.open_session can't take switch_to: it works only on on_limit",
		"[steps]\ncheck_finish = [" + switchTo + "]\n":                                            "steps.check_finish can't take switch_to: it works only on on_limit",
		"[events]\n\"task.created\" = " + switchTo + "\n":                                         `events."task.created" can't take switch_to: it works only on on_limit`,
		"[events]\n\"*\" = [{ shell = 'echo hi' }, " + switchTo + "]\n":                           `events."*" can't take switch_to: it works only on on_limit`,
		"[events]\n\"harness.limit\" = [" + switchTo + ", { text = \"p\", session = \"new\" }]\n": `events."harness.limit" can't take switch_to: it works only on on_limit`,
	}
	for text, want := range cases {
		path := write(t, t.TempDir(), text)
		_, err := LoadConfig(path, nil)
		if err == nil {
			t.Errorf("config %q loaded", text)
		} else if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, want) || !strings.Contains(e.Message, path) {
			t.Errorf("config %q: %s %s", text, e.Code, e.Message)
		}

		dir := t.TempDir()
		recipe(t, dir, "r", text)
		cfg := mustLoad(t, write(t, dir, ""))
		_, err = cfg.LoadRecipe("r", "--recipe")
		if err == nil {
			t.Errorf("recipe %q loaded", text)
		} else if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, "recipe r: "+want) ||
			!strings.Contains(e.Message, filepath.Join(dir, "recipes", "r", RecipeFile)) {
			t.Errorf("recipe %q: %s %s", text, e.Code, e.Message)
		}
	}

	const account = "[accounts.claude-code]\nx = \"~/.claude\"\n"
	onLimit := "[steps]\non_limit = " + switchTo + "\n"
	cfg := mustLoad(t, write(t, t.TempDir(), account+onLimit))
	if got := cfg.Steps.Get("on_limit").(RecipeStep).Handlers[0]; got.Kind != "switch_to" || got.Value != "claude-code:x" {
		t.Error(got)
	}
	dir := t.TempDir()
	recipe(t, dir, "r", onLimit)
	cfg = mustLoad(t, write(t, dir, account))
	r, err := cfg.LoadRecipe("r", "--recipe")
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Steps.Get("on_limit").(RecipeStep).Handlers[0]; got.Kind != "switch_to" || got.Value != "claude-code:x" {
		t.Error(got)
	}
}
