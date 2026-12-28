package hooks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/run"
)

// layered is Hooks over toml with recipes, each name to its recipe.toml, in effect in the order named.
func (f *fixture) layered(toml string, runner run.Runner, recipes ...string) *Hooks {
	f.t.Helper()
	for i := 0; i+1 < len(recipes); i += 2 {
		folder := filepath.Join(f.dir, "recipes", recipes[i])
		if err := os.MkdirAll(folder, 0o755); err != nil {
			f.t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, config.RecipeFile), []byte(recipes[i+1]), 0o644); err != nil {
			f.t.Fatal(err)
		}
	}
	h := f.make(toml, runner)
	h.Recipes = []*config.Recipe{}
	for i := 0; i+1 < len(recipes); i += 2 {
		r, err := h.Config.LoadRecipe(recipes[i], "--recipe")
		if err != nil {
			f.t.Fatal(err)
		}
		h.Recipes = append(h.Recipes, r)
	}
	return h
}

func script(pairs ...string) *run.ScriptedRunner {
	s := map[string][]run.Completed{}
	for i := 0; i+1 < len(pairs); i += 2 {
		s["/bin/sh -c "+pairs[i]] = []run.Completed{{Stdout: pairs[i+1]}}
	}
	return &run.ScriptedRunner{Script: s}
}

func ran(r *run.ScriptedRunner) string {
	var out []string
	for _, c := range r.Calls {
		out = append(out, c.Argv[len(c.Argv)-1])
	}
	return strings.Join(out, " ")
}

func TestAnswerStepLatestLayerWins(t *testing.T) {
	f := setup(t)
	r := script("cfg", "from-config\n", "one", "from-one\n", "two", "from-two\n")
	h := f.layered("[steps]\nstart_message = { shell = \"cfg\" }\n", r, "one", "[steps]\nstart_message = { shell = \"one\" }\n", "two", "[steps]\nstart_message = { shell = \"two\" }\n")
	got, err := h.RunStep("start_message", f.taskEvent("step.start_message"), answer("built-in"))
	if err != nil || got != "from-two" || ran(r) != "two" {
		t.Fatalf("%q %v %q", got, err, ran(r))
	}
}

func TestAnswerStepFallsBackOnEmptyAnswer(t *testing.T) {
	f := setup(t)
	r := script("cfg", "from-config\n", "one", "  \n", "two", "")
	h := f.layered("[steps]\nstart_message = { shell = \"cfg\" }\n", r, "one", "[steps]\nstart_message = { shell = \"one\" }\n", "two", "[steps]\nstart_message = { shell = \"two\" }\n")
	got, err := h.RunStep("start_message", f.taskEvent("step.start_message"), answer("built-in"))
	if err != nil || got != "from-config" || ran(r) != "two one cfg" {
		t.Fatalf("%q %v %q", got, err, ran(r))
	}
	r = script("one", "", "two", "")
	h = f.layered("", r, "one", "[steps]\nstart_message = { shell = \"one\" }\n", "two", "[steps]\nstart_message = { shell = \"two\" }\n")
	got, err = h.RunStep("start_message", f.taskEvent("step.start_message"), answer("built-in"))
	if err != nil || got != "" || ran(r) != "two one" {
		t.Fatalf("%q %v %q", got, err, ran(r))
	}
}

func TestAnswerStepFalseIsTheBuiltIn(t *testing.T) {
	f := setup(t)
	r := script("cfg", "from-config\n", "one", "from-one\n")
	h := f.layered("[steps]\nstart_message = { shell = \"cfg\" }\n", r, "one", "[steps]\nstart_message = { shell = \"one\" }\n", "quick", "[steps]\nstart_message = false\n")
	got, err := h.RunStep("start_message", f.taskEvent("step.start_message"), answer("built-in"))
	if err != nil || got != "built-in" || ran(r) != "" {
		t.Fatalf("%q %v %q", got, err, ran(r))
	}
	if h.HasHandler("start_message") {
		t.Fatal("false left a handler")
	}
	r = script("cfg", "", "two", "")
	h = f.layered("[steps]\nstart_message = { shell = \"cfg\" }\n", r, "quick", "[steps]\nstart_message = false\n", "two", "[steps]\nstart_message = { shell = \"two\" }\n")
	got, err = h.RunStep("start_message", f.taskEvent("step.start_message"), answer("built-in"))
	if err != nil || got != "" || ran(r) != "two" {
		t.Fatalf("a layer after false: %q %v %q", got, err, ran(r))
	}
}

func TestActStepRunsEveryLayerInOrder(t *testing.T) {
	f := setup(t)
	r := script("cfg", "", "a1", "", "a2", "", "b", "")
	h := f.layered("[steps]\ncheck_finish = { shell = \"cfg\" }\n", r, "one", "[steps]\ncheck_finish = [{ shell = \"a1\" }, { shell = \"a2\" }]\n", "two", "[steps]\ncheck_finish = { shell = \"b\" }\n")
	if failures := h.RunActs("check_finish", f.taskEvent("step.check_finish"), "", false); len(failures) != 0 {
		t.Fatal(failures)
	}
	if ran(r) != "cfg a1 a2 b" {
		t.Fatal(ran(r))
	}
	handlers, _ := h.Handlers("check_finish", "fix-auth")
	var where []string
	for _, x := range handlers {
		where = append(where, x.Where)
	}
	if got := strings.Join(where, "; "); got != "steps.check_finish (shell); recipe one steps.check_finish[0] (shell); recipe one steps.check_finish[1] (shell); recipe two steps.check_finish (shell)" {
		t.Fatal(got)
	}
}

func TestActStepFirstFailureStopsUnlessKeepGoing(t *testing.T) {
	f := setup(t)
	newRunner := func() *run.ScriptedRunner {
		return &run.ScriptedRunner{Script: map[string][]run.Completed{
			"/bin/sh -c cfg": {{}}, "/bin/sh -c bad": {{Returncode: 1, Stderr: "no\n"}}, "/bin/sh -c last": {{}},
		}}
	}
	r := newRunner()
	h := f.layered("[steps]\ncheck_finish = { shell = \"cfg\" }\n", r, "one", "[steps]\ncheck_finish = [{ shell = \"bad\" }, { shell = \"last\" }]\n")
	failures := h.RunActs("check_finish", f.taskEvent("step.check_finish"), "", false)
	if len(failures) != 1 || ran(r) != "cfg bad" {
		t.Fatal(failures, ran(r))
	}
	barnErr(t, failures[0], "E009")
	r = newRunner()
	h.Runner = r
	failures = h.RunActs("check_finish", f.taskEvent("step.check_finish"), "", true)
	if len(failures) != 1 || ran(r) != "cfg bad last" {
		t.Fatal(failures, ran(r))
	}
}

func TestLaunchAnyRefusalRefuses(t *testing.T) {
	f := setup(t)
	r := &run.ScriptedRunner{Script: map[string][]run.Completed{
		"/bin/sh -c cfg": {{}}, "/bin/sh -c busy": {{Returncode: 1, Stderr: "too busy\n"}},
	}}
	h := f.layered("[steps]\ncheck_launch = { shell = \"cfg\" }\n", r, "one", "[steps]\ncheck_launch = { shell = \"busy\" }\n")
	failures := h.RunActs("check_launch", f.taskEvent("step.check_launch"), "", false)
	if len(failures) != 1 || barnErr(t, failures[0], "E009").Message != "step check_launch failed: too busy" {
		t.Fatal(failures)
	}
}

func TestActStepFalseDropsEarlierLayers(t *testing.T) {
	f := setup(t)
	r := script("cfg", "", "a", "", "b", "")
	h := f.layered("[steps]\ncheck_finish = { shell = \"cfg\" }\n", r, "one", "[steps]\ncheck_finish = { shell = \"a\" }\n", "off", "[steps]\ncheck_finish = false\n")
	if failures := h.RunActs("check_finish", f.taskEvent("step.check_finish"), "", false); len(failures) != 0 || ran(r) != "" {
		t.Fatal(failures, ran(r))
	}
	h = f.layered("[steps]\ncheck_finish = { shell = \"cfg\" }\n", r, "off", "[steps]\ncheck_finish = false\n", "two", "[steps]\ncheck_finish = { shell = \"b\" }\n")
	if failures := h.RunActs("check_finish", f.taskEvent("step.check_finish"), "", false); len(failures) != 0 || ran(r) != "b" {
		t.Fatal(failures, ran(r))
	}
}

func TestRecipeEventsRunInLayerOrder(t *testing.T) {
	f := setup(t)
	r := script("cfg", "", "cfg-any", "", "one", "", "one-any", "", "two", "")
	h := f.layered("[events]\n\"task.started\" = { shell = \"cfg\" }\n\"*\" = { shell = \"cfg-any\" }\n", r,
		"one", "[events]\n\"task.started\" = [{ shell = \"one\" }]\n\"*\" = { shell = \"one-any\" }\n",
		"two", "[events]\n\"task.started\" = { shell = \"two\" }\n")
	h.Emit(f.taskEvent("task.started"))
	if ran(r) != "cfg cfg-any one one-any two" {
		t.Fatal(ran(r))
	}
}

func TestRecipeEventFailureNamesTheRecipe(t *testing.T) {
	f := setup(t)
	r := &run.ScriptedRunner{Script: map[string][]run.Completed{"/bin/sh -c bad": {{Returncode: 3, Stderr: "oops\n"}}}}
	h := f.layered("", r, "one", "[events]\n\"task.started\" = { shell = \"bad\" }\n")
	h.Emit(f.taskEvent("task.started"))
	if got := f.stderr.String(); got != "barn: warning: recipe one events.\"task.started\"[0] (shell) failed: oops\n" {
		t.Fatal(got)
	}
}

func TestResolveGivesEachEventItsTasksRecipes(t *testing.T) {
	f := setup(t)
	r := script("one", "")
	h := f.layered("", r, "one", "[events]\n\"task.started\" = { shell = \"one\" }\n")
	recipes := h.Recipes
	h.Recipes = nil
	var asked []string
	h.Resolve = func(task string) ([]*config.Recipe, error) {
		asked = append(asked, task)
		return recipes, nil
	}
	h.Emit(f.taskEvent("task.started"))
	if strings.Join(asked, " ") != "fix-auth" || ran(r) != "one" {
		t.Fatal(asked, ran(r))
	}
}

// The config's own [steps] take a recipe's forms: a list on an act step runs every handler in order, and
// false is Barn's built-in.
func TestConfigStepListAndFalse(t *testing.T) {
	f := setup(t)
	r := script("a", "", "b", "", "c", "")
	h := f.layered("[steps]\ncheck_finish = [{ shell = \"a\" }, { shell = \"b\" }]\n", r, "one", "[steps]\ncheck_finish = { shell = \"c\" }\n")
	if failures := h.RunActs("check_finish", f.taskEvent("step.check_finish"), "", false); len(failures) != 0 || ran(r) != "a b c" {
		t.Fatal(failures, ran(r))
	}
	handlers, _ := h.Handlers("check_finish", "fix-auth")
	var where []string
	for _, x := range handlers {
		where = append(where, x.Where)
	}
	if got := strings.Join(where, "; "); got != "steps.check_finish[0] (shell); steps.check_finish[1] (shell); recipe one steps.check_finish (shell)" {
		t.Fatal(got)
	}

	r = script("a", "")
	h = f.layered("[steps]\ncheck_finish = false\nstart_message = false\n", r)
	if failures := h.RunActs("check_finish", f.taskEvent("step.check_finish"), "", false); len(failures) != 0 || ran(r) != "" {
		t.Fatal(failures, ran(r))
	}
	got, err := h.RunStep("start_message", f.taskEvent("step.start_message"), answer("built-in"))
	if err != nil || got != "built-in" || h.HasHandler("start_message") {
		t.Fatalf("%q %v", got, err)
	}

	r = script("one", "from-one\n")
	h = f.layered("[steps]\nstart_message = false\n", r, "one", "[steps]\nstart_message = { shell = \"one\" }\n")
	if got, err := h.RunStep("start_message", f.taskEvent("step.start_message"), answer("built-in")); err != nil || got != "from-one" {
		t.Fatalf("a recipe after the config's false: %q %v", got, err)
	}
}
