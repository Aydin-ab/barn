package hooks

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/model"
)

// A prompt handler's session gets the config's [harness.<h>] args for the harness it launches on, then the
// handler's own, each filled for this launch. A recipe's [harness.<h>] args are for the task's own
// sessions, so they don't reach it.
func TestPromptHandlerSessionGetsHarnessThenHandlerArgs(t *testing.T) {
	f := setup(t)
	t.Setenv("HOOKS_ARGS_TEST", "env value")
	h := f.make(`[harness.fake]
args = ["--config", "$BARN_TASK", "${BARN_TASK_PATH}", "$BARN_ACCOUNT", "$HOOKS_ARGS_TEST", "$BARN_VAR_TICKET", "$$BARN_TASK", "{\"a\": 1}", "$NOT_SET_ANYWHERE_X"]
[harness.codex]
args = ["--codex"]
[steps]
intake = { prompt = "p", account = "fake:b", args = ["--model", "haiku", "$(touch x)", "a b", "*"] }
`, nil)
	h.Vars = model.NewDict("ticket", "s3cret")
	h.Recipes = []*config.Recipe{{Name: "r", Steps: &model.Dict{}, Events: &model.Dict{},
		Args: model.NewDict("fake", []string{"--recipe"})}}
	event := f.taskEvent("task.created", "text", "t")
	if _, err := h.RunStep("intake", event, answer("")); err != nil {
		t.Fatal(err)
	}
	want := []string{"--config", "fix-auth", event.Data.Get("path").(string), "fake:b", "env value", "$BARN_VAR_TICKET", "$BARN_TASK", `{"a": 1}`,
		"$NOT_SET_ANYWHERE_X", "--model", "haiku", "$(touch x)", "a b", "*"}
	if got := f.stub.launched[0].Args; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

// Before args, a prompt handler's session got no harness arguments at all.
func TestPromptHandlerSessionGetsTheConfigsHarnessArgs(t *testing.T) {
	f := setup(t)
	h := f.make("default_account = 'fake:a'\n[harness.fake]\nargs = [\"--model\", \"opus\"]\n[events]\n'task.finished' = { prompt = 'wrap up' }\n", nil)
	h.Emit(f.taskEvent("task.finished"))
	if len(f.stub.launched) != 1 || !reflect.DeepEqual(f.stub.launched[0].Args, []string{"--model", "opus"}) {
		t.Fatalf("%+v", f.stub.launched)
	}
}

// A recipe's prompt handler fills the recipe's own values in its args, once; the config's harness args don't
// get them, and the run's other values stay as written.
func TestARecipesPromptHandlerArgsGetItsValues(t *testing.T) {
	f := setup(t)
	h := f.layered("[harness.fake]\nargs = [\"$BARN_TASK\"]\n", nil, "r", `[inputs]
model = { description = "m", default = "$BARN_ACCOUNT a" }
[steps]
intake = { prompt = "p", account = "fake:b", args = ["$BARN_RECIPE/x", "--model=${BARN_INPUT_MODEL}", "$BARN_ACCOUNT", "$BARN_VAR_K", "$BARN_SESSION"] }
`)
	h.Vars = model.NewDict("k", "s3cret")
	if _, err := h.RunStep("intake", f.taskEvent("step.intake"), none); err != nil {
		t.Fatal(err)
	}
	want := []string{"fix-auth", filepath.Join(f.dir, "recipes", "r") + "/x", "--model=$BARN_ACCOUNT a", "fake:b", "$BARN_VAR_K", "$BARN_SESSION"}
	if got := f.stub.launched[0].Args; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}
