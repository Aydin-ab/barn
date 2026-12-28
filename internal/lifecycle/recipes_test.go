package lifecycle

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// recipe writes <tmp>/recipes/<name>/recipe.toml, next to the fixture's config.
func (f *fixture) recipe(name, text string) {
	f.t.Helper()
	folder := filepath.Join(f.tmp, "recipes", name)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, config.RecipeFile), []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// withDefaults is f.barn with recipes = defaults at the top of the config, plus fix-auth in todo when task is true.
func (f *fixture) withDefaults(defaults, toml string, script map[string][]run.Completed, task bool) *app.Barn {
	f.t.Helper()
	b := f.barn("", script)
	data := must[[]byte](f.t)(os.ReadFile(b.Config.Path))
	text := "recipes = " + defaults + "\n" + string(data) + toml + "\n"
	if err := os.WriteFile(b.Config.Path, []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
	cfg := must[*config.Config](f.t)(config.LoadConfig(b.Config.Path, nil))
	b = app.FromConfig(cfg, b.Runner)
	if task {
		meta := model.NewDict("type", "coding", "created", model.Date{Year: 2026, Month: 12, Day: 18})
		must[*model.Task](f.t)(b.Store.Create("fix-auth", meta, "# fix-auth\n"))
	}
	return b
}

// ranShell is the shell commands run, in order.
func ranShell(b *app.Barn) string {
	var out []string
	for _, c := range calls(b) {
		if !c.Exec && len(c.Argv) == 3 && c.Argv[0] == "/bin/sh" {
			out = append(out, c.Argv[2])
		}
	}
	return strings.Join(out, " ")
}

func prompts(f *fixture, id string) string {
	return strings.Join(strs(f.session(id).Get("prompts")), "|")
}

func TestPicksOnStartAreRememberedUntilFinish(t *testing.T) {
	f := newFixture(t)
	f.recipe("guard", "[steps]\nstart_message = { shell = \"guard-prompt\" }\ncheck_finish = { shell = \"guard-finish\" }\n")
	b := f.make("", map[string][]run.Completed{sh("guard-prompt"): ok("Guarded.\n"), sh("guard-finish"): ok("")})
	b.RecipePicks = []string{"guard"}
	task := must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false))
	eq(t, prompts(f, "f0001"), "Guarded.")
	eqList(t, find(t, b, "fix-auth").State.Recipes, []string{"guard"})
	eq(t, strings.Contains(string(must[[]byte](t)(os.ReadFile(filepath.Join(task.Path, "TASK.md")))), "guard"), false)

	b.RecipePicks = nil
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	eq(t, ranShell(b), "guard-prompt guard-finish")
	done := find(t, b, "fix-auth")
	eq(t, len(done.State.Recipes), 0)
	sidecar := string(must[[]byte](t)(os.ReadFile(filepath.Join(done.Path, ".barn.json"))))
	eq(t, strings.Contains(sidecar, "recipes"), false)
}

func TestNoRecipeOnStartIsRemembered(t *testing.T) {
	f := newFixture(t)
	f.recipe("base", "[steps]\nstart_message = { shell = \"base-prompt\" }\ncheck_finish = { shell = \"base-finish\" }\n")
	b := f.withDefaults(`["base"]`, "", map[string][]run.Completed{sh("base-prompt"): ok("Base.\n"), sh("base-finish"): ok("")}, true)
	b.RecipeDrops = []string{"base"}
	must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false))
	eq(t, strings.HasPrefix(prompts(f, "f0001"), "Do the task in TASK.md"), true)
	eqList(t, find(t, b, "fix-auth").State.NoRecipes, []string{"base"})
	b.RecipeDrops = nil
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	eq(t, ranShell(b), "")
}

// A --no-recipe on start drops an included recipe, and the task remembers it until finish.
func TestNoRecipeDropsAnIncludeUntilFinish(t *testing.T) {
	f := newFixture(t)
	f.recipe("base", "includes = [\"guard\"]\n[steps]\ncheck_finish = { shell = \"base-finish\" }\n")
	f.recipe("guard", "[steps]\nstart_message = { shell = \"guard-prompt\" }\ncheck_finish = { shell = \"guard-finish\" }\n")
	script := map[string][]run.Completed{sh("guard-prompt"): ok("Guarded.\n"), sh("guard-finish"): ok(""), sh("base-finish"): ok("")}
	b := f.withDefaults(`["base"]`, "", script, true)
	b.RecipeDrops = []string{"guard"}
	must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false))
	eq(t, strings.HasPrefix(prompts(f, "f0001"), "Do the task in TASK.md"), true)
	eqList(t, find(t, b, "fix-auth").State.NoRecipes, []string{"guard"})
	b.RecipeDrops = nil
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	eq(t, ranShell(b), "base-finish")
}

// A later --no-recipe drops an earlier pick: picked on new, dropped on start, the pick is gone for good.
func TestNoRecipeOnStartDropsAPickFromNew(t *testing.T) {
	f := newFixture(t)
	f.recipe("quick", "[steps]\nstart_message = { shell = \"quick-prompt\" }\ncheck_finish = { shell = \"quick-finish\" }\n")
	b := f.barn("", map[string][]run.Completed{sh("quick-prompt"): ok("Quick.\n"), sh("quick-finish"): ok("")})
	b.RecipePicks = []string{"quick"}
	must[*model.Task](t)(New(b, "fix-auth", ""))
	eqList(t, find(t, b, "fix-auth").State.Recipes, []string{"quick"})
	b.RecipePicks, b.RecipeDrops = nil, []string{"quick"}
	must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false))
	eq(t, strings.HasPrefix(prompts(f, "f0001"), "Do the task in TASK.md"), true)
	state := find(t, b, "fix-auth").State
	eq(t, len(state.Recipes), 0)
	eqList(t, state.NoRecipes, []string{"quick"})
	b.RecipeDrops = nil
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	eq(t, ranShell(b), "")
}

// A later --recipe picks again what an earlier --no-recipe dropped.
func TestRecipeOnStartUndoesADropFromNew(t *testing.T) {
	f := newFixture(t)
	f.recipe("base", "[steps]\nstart_message = { shell = \"base-prompt\" }\n")
	b := f.withDefaults(`["base"]`, "", map[string][]run.Completed{sh("base-prompt"): ok("Base.\n")}, false)
	b.RecipeDrops = []string{"base"}
	must[*model.Task](t)(New(b, "fix-auth", ""))
	b.RecipePicks, b.RecipeDrops = []string{"base"}, nil
	must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false))
	eq(t, prompts(f, "f0001"), "Base.")
	state := find(t, b, "fix-auth").State
	eqList(t, state.Recipes, []string{"base"})
	eq(t, len(state.NoRecipes), 0)
}

// On switch a drop of a remembered pick is for that command only.
func TestNoRecipeOnSwitchIsForThatCommandOnly(t *testing.T) {
	f := newFixture(t)
	f.recipe("relay", "[steps]\ncontinue_message = { shell = \"relay-handoff\" }\ncheck_finish = { shell = \"relay-finish\" }\n")
	b := f.make("", map[string][]run.Completed{sh("relay-handoff"): ok("Relayed.\n"), sh("relay-finish"): ok("")})
	b.RecipePicks = []string{"relay"}
	must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false))
	b.RecipePicks, b.RecipeDrops = nil, []string{"relay"}
	must[*model.Task](t)(Switch(b, "fix-auth", "fake:other", false, nil))
	eq(t, ranShell(b), "")
	state := find(t, b, "fix-auth").State
	eqList(t, state.Recipes, []string{"relay"})
	eq(t, len(state.NoRecipes), 0)
	b.RecipeDrops = nil
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	eq(t, ranShell(b), "relay-finish")
}

// --recipe x --no-recipe x in one command keeps the pick.
func TestPickAndDropInOneCommandKeepsThePick(t *testing.T) {
	f := newFixture(t)
	f.recipe("guard", "[steps]\nstart_message = { shell = \"guard-prompt\" }\n")
	b := f.make("", map[string][]run.Completed{sh("guard-prompt"): ok("Guarded.\n")})
	b.RecipePicks, b.RecipeDrops = []string{"guard"}, []string{"guard"}
	must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false))
	eq(t, prompts(f, "f0001"), "Guarded.")
	state := find(t, b, "fix-auth").State
	eqList(t, state.Recipes, []string{"guard"})
	eq(t, len(state.NoRecipes), 0)
}

func TestDefaultRecipeAppliesWithoutAFlag(t *testing.T) {
	f := newFixture(t)
	f.recipe("base", "[steps]\nstart_message = { shell = \"base-prompt\" }\n")
	b := f.withDefaults(`["base"]`, "", map[string][]run.Completed{sh("base-prompt"): ok("Base.\n")}, true)
	must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false))
	eq(t, prompts(f, "f0001"), "Base.")
	eq(t, len(find(t, b, "fix-auth").State.Recipes), 0)
}

func TestPicksOnOtherCommandsAreForThatCommandOnly(t *testing.T) {
	f := newFixture(t)
	f.recipe("relay", "[steps]\ncontinue_message = { shell = \"relay-handoff\" }\ncheck_finish = { shell = \"relay-finish\" }\n")
	b := f.make("", map[string][]run.Completed{sh("relay-handoff"): ok("Relayed.\n"), sh("relay-finish"): ok("")})
	must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false))
	b.RecipePicks = []string{"relay"}
	must[*model.Task](t)(Switch(b, "fix-auth", "fake:other", false, nil))
	eq(t, prompts(f, "f0002"), "Relayed.")
	eq(t, len(find(t, b, "fix-auth").State.Recipes), 0)
	b.RecipePicks = nil
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	eq(t, ranShell(b), "relay-handoff")
}

func TestMatchPicksDefaultsAndAPickIgnoresIt(t *testing.T) {
	f := newFixture(t)
	f.recipe("worktree", "match = { repo = \"*\" }\n[steps]\nstart_message = { shell = \"wt-prompt\" }\n")
	b := f.withDefaults(`["worktree"]`, "", map[string][]run.Completed{sh("wt-prompt"): {{Stdout: "Worktree.\n"}, {Stdout: "Worktree.\n"}}}, true)
	must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false))
	eq(t, strings.HasPrefix(prompts(f, "f0001"), "Do the task"), true)

	meta := model.NewDict("type", "coding", "created", model.Date{Year: 2026, Month: 12, Day: 18}, "repo", "barn")
	must[*model.Task](t)(b.Store.Create("in-repo", meta, "# in-repo\n"))
	must[*model.Task](t)(Start(b, "in-repo", "", "", nil, false))
	eq(t, prompts(f, "f0002"), "Worktree.")

	must[*model.Task](t)(b.Store.Create("picked", model.NewDict("type", "coding"), "# picked\n"))
	b.RecipePicks = []string{"worktree"}
	must[*model.Task](t)(Start(b, "picked", "", "", nil, false))
	eq(t, prompts(f, "f0003"), "Worktree.")
}

func TestUnknownPickChangesNothing(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	b.RecipePicks = []string{"typo"}
	_, err := Start(b, "fix-auth", "", "", nil, false)
	e := code(t, err, "E005")
	eq(t, strings.Contains(e.Message, "unknown recipe \"typo\" in --recipe"), true)
	eq(t, find(t, b, "fix-auth").Status, model.Todo)
	eqList(t, kinds(t, b), []string{})
	b.RecipePicks, b.RecipeDrops = nil, []string{"typo"}
	_, err = Start(b, "fix-auth", "", "", nil, false)
	code(t, err, "E005")
}

func TestOpenFalseAttachesInThisTerminal(t *testing.T) {
	f := newFixture(t)
	f.recipe("quick", "[steps]\nopen_session = false\n")
	b := f.make("[steps]\nopen_session = { shell = 'tmux-open \"$BARN_ATTACH\"' }\n", nil)
	b.RecipePicks = []string{"quick"}
	must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, true))
	sameExecs(t, b, attachArgv("f0001"))
	eq(t, ranShell(b), "")
}

func TestOpenListsRunInLayerOrder(t *testing.T) {
	f := newFixture(t)
	f.recipe("panes", "[steps]\nopen_session = [{ shell = 'pane-a \"$BARN_ATTACH\"' }, { shell = \"pane-b\" }]\n")
	b := f.make("[steps]\nopen_session = { shell = \"cfg-open\" }\n", map[string][]run.Completed{"/bin/sh": ok("")})
	b.RecipePicks = []string{"panes"}
	must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, true))
	sameExecs(t, b)
	eq(t, ranShell(b), `cfg-open pane-a "$BARN_ATTACH" pane-b`)
	for _, c := range calls(b) {
		eq(t, *c.Env["BARN_ATTACH"], shlexJoin(attachArgv("f0001")))
	}
}

func TestNewPicksApplyToIntakeAndAreRemembered(t *testing.T) {
	f := newFixture(t)
	f.recipe("quick", "[steps]\nwrite_task = false\n")
	f.recipe("noisy", "[events]\n\"task.created\" = { shell = \"noisy\" }\n")
	b := f.withDefaults(`["noisy"]`, "[steps]\nwrite_task = { shell = \"slow-intake\" }\n", map[string][]run.Completed{sh("noisy"): ok("")}, false)
	b.RecipePicks = []string{"quick"}
	task := must[*model.Task](t)(New(b, "fast", "fix the typo"))
	eqList(t, b.Store.Load(task.Path).State.Recipes, []string{"quick"})
	eq(t, ranShell(b), "noisy")
}

// A pick for an intake that's still running is saved alongside when Barn made the task, not over it.
func TestNewPicksForARunningIntakeKeepWhenTheTaskWasMade(t *testing.T) {
	f := newFixture(t)
	f.recipe("r", "[steps]\nopen_session = { shell = \"x\" }\n")
	b := f.barn("[steps]\nwrite_task = { shell = \"make-task\" }\n", map[string][]run.Completed{sh("make-task"): ok("")})
	b.RecipePicks = []string{"r"}
	if task, err := New(b, "later", "Some idea"); err != nil || task != nil {
		t.Fatal(task, err)
	}
	path := filepath.Join(b.Store.Root, "later")
	if entries, err := os.ReadDir(path); err != nil || len(entries) != 0 {
		t.Fatal("a running intake's folder stays empty:", entries, err)
	}
	state := b.Store.Load(path).State
	eqList(t, state.Recipes, []string{"r"})
	if !state.CreatedAt.Equal(clock.Now()) {
		t.Fatal(state.CreatedAt)
	}
}

func TestIntakeFallsBackPastAnEmptyAnswerUnlessItWroteTheTask(t *testing.T) {
	f := newFixture(t)
	f.recipe("mine", "[steps]\nwrite_task = { shell = \"my-intake\" }\n")
	b := f.withDefaults(`["mine"]`, "[steps]\nwrite_task = { shell = \"cfg-intake\" }\n", map[string][]run.Completed{
		sh("my-intake"): ok(""), sh("cfg-intake"): ok(""),
	}, false)
	task, err := New(b, "later", "")
	if err != nil || task != nil {
		t.Fatal(task, err)
	}
	eq(t, ranShell(b), "my-intake cfg-intake")
}

func TestFinishFirstFailureAbortsUnlessForce(t *testing.T) {
	f := newFixture(t)
	f.recipe("checks", "[steps]\ncheck_finish = [{ shell = \"check-a\" }, { shell = \"check-b\" }]\n")
	b := f.make("[steps]\ncheck_finish = { shell = \"cfg-finish\" }\n", map[string][]run.Completed{
		sh("cfg-finish"): {{}, {}}, sh("check-a"): {{Returncode: 1, Stderr: "dirty\n"}, {Returncode: 1, Stderr: "dirty\n"}},
		sh("check-b"): ok(""),
	})
	b.RecipePicks = []string{"checks"}
	must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false))
	b.RecipePicks = nil
	_, err := Finish(b, "fix-auth", false, false)
	code(t, err, "E009")
	eq(t, find(t, b, "fix-auth").Status, model.InProgress)
	eq(t, ranShell(b), "cfg-finish check-a")
	must[*model.Task](t)(Finish(b, "fix-auth", true, false))
	eq(t, ranShell(b), "cfg-finish check-a cfg-finish check-a check-b")
	eq(t, strings.Contains(f.stderr.String(), "dirty; finishing anyway (--force)"), true)
}
