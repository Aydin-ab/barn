package lifecycle

import (
	"path/filepath"
	"testing"

	"github.com/Aydin-ab/barn/internal/model"
)

// A task session's args come from the config's [harness.<h>], then each recipe in effect (defaults, then
// picks, includes before the recipe that includes them), then the command line's after --. Another
// harness's args never reach it.
func TestTaskSessionArgsOrder(t *testing.T) {
	f := newFixture(t)
	f.recipe("inc", "[harness.fake]\nargs = [\"--inc\"]\n")
	f.recipe("base", "includes = [\"inc\"]\n[harness.fake]\nargs = [\"--base\"]\n[harness.codex]\nargs = [\"--codex\"]\n")
	f.recipe("pick", "[harness.fake]\nargs = [\"--pick\", \"$BARN_ACCOUNT\"]\n")
	f.recipe("empty", "[harness.fake]\n")
	b := f.withDefaults(`["base", "empty"]`, "[harness.fake]\nargs = [\"--config\"]\n", nil, true)
	b.RecipePicks = []string{"pick"}
	must[*model.Task](t)(Start(b, "fix-auth", "fake:other", "", []string{"--cli", "$BARN_TASK"}, false))
	eqList(t, strs(f.session("f0001").Get("args")),
		[]string{"--config", "--inc", "--base", "--pick", "fake:other", "--cli", "$BARN_TASK"})

	must[*model.Task](t)(Switch(b, "fix-auth", "fake:work", false, []string{"--switch"}))
	eqList(t, strs(f.session("f0002").Get("args")),
		[]string{"--config", "--inc", "--base", "--pick", "fake:work", "--switch"})

	b.RecipePicks = nil
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	must[*model.Task](t)(Reopen(b, "fix-auth", true, false, []string{"--reopen"}))
	eqList(t, strs(f.session("f0003").Get("args")), []string{"--config", "--inc", "--base", "--reopen"})
}

// Each item is filled for this launch: BARN_TASK, BARN_TASK_PATH and BARN_ACCOUNT are the session's own, other
// names come from Barn's environment, and the rest stay as written; nothing is split or run.
func TestTaskSessionArgsExpand(t *testing.T) {
	f := newFixture(t)
	t.Setenv("LIFECYCLE_ARGS_TEST", "from env")
	t.Setenv("BARN_VAR_TICKET", "leaked")
	t.Setenv("BARN_SESSION", "outer")
	b := f.make(`[harness.fake]
args = ["--name=$BARN_TASK", "${BARN_TASK_PATH}/out", "$BARN_ACCOUNT", "$LIFECYCLE_ARGS_TEST", "${LIFECYCLE_ARGS_UNSET_X}",
  "$BARN_VAR_TICKET", "$BARN_SESSION", "~/x", "$(touch x)", "a; rm b", "a b", "*", "'q'", "$", "${bad"]
`, nil)
	task := must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false))
	eqList(t, strs(f.session("f0001").Get("args")), []string{
		"--name=fix-auth", filepath.Join(task.Path, "out"), "fake:work", "from env", "${LIFECYCLE_ARGS_UNSET_X}",
		"$BARN_VAR_TICKET", "$BARN_SESSION", "~/x", "$(touch x)", "a; rm b", "a b", "*", "'q'", "$", "${bad"})
}

// Each recipe's args get its own folder and inputs, never another recipe's, on start and on a switch; a run
// value that args don't take stays as written.
func TestRecipeArgsGetTheirRecipesValues(t *testing.T) {
	f := newFixture(t)
	args := "[harness.fake]\nargs = [\"$BARN_RECIPE/cfg\", \"${BARN_INPUT_MODEL}\", \"$BARN_TASK\", \"$BARN_SESSION\", \"$BARN_VAR_K\"]\n"
	f.recipe("one", "[inputs]\nmodel = { description = \"m\", default = \"opus $BARN_TASK\" }\n"+args)
	f.recipe("two", "[inputs]\nmodel = { description = \"m\", default = \"haiku\" }\n"+args)
	b := f.withDefaults(`["one", "two"]`, "", nil, true)
	must[*model.Task](t)(Start(b, "fix-auth", "", "", nil, false))
	must[*model.Task](t)(Switch(b, "fix-auth", "fake:other", false, nil))
	var want []string
	for _, name := range []string{"one", "two"} {
		r, err := b.Config.LoadRecipe(name, "recipes")
		if err != nil {
			t.Fatal(err)
		}
		value := map[string]string{"one": "opus $BARN_TASK", "two": "haiku"}[name]
		want = append(want, r.Dir+"/cfg", value, "fix-auth", "$BARN_SESSION", "$BARN_VAR_K")
	}
	eqList(t, strs(f.session("f0001").Get("args")), want)
	eqList(t, strs(f.session("f0002").Get("args")), want)
}
