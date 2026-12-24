package watch

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/harness/fake"
	"github.com/Aydin-ab/barn/internal/run"
)

func writeRecipe(t *testing.T, b *app.Barn, name, text string) {
	t.Helper()
	dir := filepath.Join(b.Config.RecipesDir, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "recipe.toml"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// remembers gives a task the recipes a --recipe on its start leaves in its sidecar.
func remembers(t *testing.T, b *app.Barn, name string, recipes ...string) {
	t.Helper()
	task, err := b.Store.FindExact(name)
	if err != nil {
		t.Fatal(err)
	}
	task.State.Recipes = recipes
	if err := b.Store.SaveState(task); err != nil {
		t.Fatal(err)
	}
}

func TestAShellOnLimitRunsOncePerTaskWithItsValues(t *testing.T) {
	b := makeBarn(t, "[steps]\non_limit = { shell = \"notify\" }\n")
	runnerOf(b).Script["sh -c notify"] = []run.Completed{{}, {}}
	inProgress(t, b, "a", "fake:work")
	inProgress(t, b, "b", "fake:work")
	inProgress(t, b, "c", "fake:second")
	writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
	poll(t, b)
	calls := handlerCalls(b, "notify")
	if len(calls) != 2 {
		t.Fatalf("calls %v", calls)
	}
	for i, name := range []string{"a", "b"} {
		path := filepath.Join(b.Config.TasksDir, name)
		for key, want := range map[string]string{"BARN_TASK": name, "BARN_TASK_PATH": path, "BARN_ACCOUNT": "fake:work", "BARN_STEP": "on_limit", "BARN_EVENT": "step.on_limit"} {
			if got := calls[i].Env[key]; got == nil || *got != want {
				t.Errorf("%s: %s isn't %q", name, key, want)
			}
		}
		if calls[i].Cwd != path {
			t.Errorf("%s ran in %s", name, calls[i].Cwd)
		}
	}
	if e := logged(t, b, Limit); len(e) != 1 || e[0].Task != "" || e[0].Data.Has("path") {
		t.Errorf("logged %v", e)
	}
}

func TestWithNoTaskOnTheAccountOnlyTheEventHandlersRun(t *testing.T) {
	b := makeBarn(t, "[steps]\non_limit = { shell = \"notify\" }\n[events]\n\"harness.limit\" = { shell = \"on-event\" }\n")
	runnerOf(b).Script["sh -c on-event"] = []run.Completed{{}}
	inProgress(t, b, "c", "fake:second")
	writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
	poll(t, b)
	if n, m := len(handlerCalls(b, "notify")), len(handlerCalls(b, "on-event")); n != 0 || m != 1 {
		t.Fatalf("on_limit ran %d times, the event handler %d", n, m)
	}
	if got := kinds(t, b); !slices.Equal(got, []string{Limit}) {
		t.Fatalf("kinds %v", got)
	}
}

// The limit is raised again for b, whose recipe's handler failed, and a's doesn't run a second time.
func TestAFailedOnLimitRunsAgainForItsTaskAlone(t *testing.T) {
	b := makeBarn(t, "[steps]\non_limit = { shell = \"good\" }\n")
	errOut := captureStderr(t)
	writeRecipe(t, b, "flaky", "[steps]\non_limit = { shell = \"flaky\" }\n")
	runnerOf(b).Script["sh -c good"] = []run.Completed{{Stdout: "ok\n"}}
	runnerOf(b).Script["sh -c flaky"] = []run.Completed{{Returncode: 1, Stderr: "no\n"}, {Stdout: "ok\n"}}
	inProgress(t, b, "a", "fake:work")
	inProgress(t, b, "b", "fake:work")
	remembers(t, b, "b", "flaky")
	for i, want := range []int{1, 1, 0} {
		writeEvents(t, b, "work", limit5h("work", clock.Now().Add(-time.Minute)))
		if n := len(poll(t, b)); n != want {
			t.Fatalf("pass %d raised %d", i, n)
		}
		moveClock(16)
	}
	if n, m := len(handlerCalls(b, "good")), len(handlerCalls(b, "flaky")); n != 1 || m != 2 {
		t.Fatalf("a's ran %d times, b's %d", n, m)
	}
	if want := "barn: warning: recipe flaky steps.on_limit (shell) failed: no\n"; errOut.String() != want {
		t.Fatalf("stderr %q", errOut.String())
	}
	failed := logged(t, b, failedKind)
	if len(failed) != 1 || failed[0].Task != "b" || failed[0].Data.Get("handler") != "recipe flaky steps.on_limit (shell)" {
		t.Fatalf("failed %v", failed)
	}
	if raised := readWatchState(t, b).Get("raised").([]any); len(raised) != 1 {
		t.Fatalf("raised %v", raised)
	}
}

func TestATaskWhoseRecipeIsGoneDoesntHoldTheOthers(t *testing.T) {
	b := makeBarn(t, "[steps]\non_limit = { switch_to = \"fake:second\" }\n")
	switches := fakeSwitches(t)
	errOut := captureStderr(t)
	inProgress(t, b, "a", "fake:work")
	remembers(t, b, "a", "gone")
	if _, err := Needs(b); err == nil || !strings.Contains(err.Error(), "unknown recipe \"gone\"") {
		t.Fatalf("got %v", err)
	}
	inProgress(t, b, "b", "fake:work")
	if need, err := Needs(b); need != "on_limit" || err != nil {
		t.Fatalf("got %q %v", need, err)
	}
	writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
	poll(t, b)
	if !slices.Equal(*switches, []switchCall{{"b", "fake:second", false}}) {
		t.Fatalf("switches %v", *switches)
	}
	if !strings.HasPrefix(errOut.String(), "barn: warning: on_limit: can't tell what a runs: E005 ") {
		t.Fatalf("stderr %q", errOut.String())
	}
}

// The command's own picks and drops, and the recipes it has in effect, don't say what a limit runs.
func TestNeedsLeavesOutTheCommandsOwnRecipes(t *testing.T) {
	b := makeBarn(t, "")
	writeRecipe(t, b, "auto", "[steps]\non_limit = { switch_to = \"fake:second\" }\n")
	auto, err := b.Config.LoadRecipe("auto", "recipes")
	if err != nil {
		t.Fatal(err)
	}
	check := func(want bool) {
		t.Helper()
		if need, err := Needs(b); err != nil || (need == "on_limit") != want {
			t.Fatalf("got %q %v, want %v", need, err, want)
		}
	}
	inProgress(t, b, "a", "fake:work")
	b.RecipePicks, b.Hooks.Recipes = []string{"auto"}, append(b.Hooks.Recipes, auto)
	check(false)
	if len(b.RecipePicks) != 1 || len(b.Hooks.Recipes) != 1 {
		t.Fatal("the command lost its recipes")
	}
	b.RecipePicks, b.RecipeDrops, b.Hooks.Recipes = nil, []string{"auto"}, nil
	remembers(t, b, "a", "auto")
	check(true)
}

// The config's on_limit is a switch and the task's recipe sets a later one: the switch runs only past an empty answer.
func TestAnEmptyOnLimitAnswerFallsBack(t *testing.T) {
	const shell = "[steps]\non_limit = { shell = \"handle\" }\n"
	for name, c := range map[string]struct {
		recipe string
		result run.Completed
		runs   int
		moves  bool
	}{
		"empty":  {shell, run.Completed{Stdout: " \n"}, 1, true},
		"answer": {shell, run.Completed{Stdout: "handled\n"}, 1, false},
		"failed": {shell, run.Completed{Returncode: 1}, 1, false},
		"false":  {"[steps]\non_limit = false\n", run.Completed{}, 0, false},
		"prompt": {"[steps]\non_limit = { prompt = \"/limit\", account = \"fake:second\" }\n", run.Completed{}, 0, false},
	} {
		t.Run(name, func(t *testing.T) {
			b := makeBarn(t, "[steps]\non_limit = { switch_to = \"fake:second\" }\n")
			switches := fakeSwitches(t)
			errOut := captureStderr(t)
			writeRecipe(t, b, "r", c.recipe)
			runnerOf(b).Script["sh -c handle"] = []run.Completed{c.result}
			inProgress(t, b, "a", "fake:work")
			remembers(t, b, "a", "r")
			writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
			poll(t, b)
			if n := len(handlerCalls(b, "handle")); n != c.runs {
				t.Errorf("the shell handler ran %d times", n)
			}
			if moved := len(*switches) == 1; moved != c.moves {
				t.Errorf("switches %v", *switches)
			}
			if warned := errOut.Len() > 0; warned != (name == "failed") {
				t.Errorf("stderr %q", errOut.String())
			}
		})
	}
}

// The task's account just hit its limit, so an on_limit prompt with no account runs on default_account.
func TestAnOnLimitPromptRunsOnDefaultAccount(t *testing.T) {
	b := makeBarn(t, "[steps]\non_limit = { prompt = \"/limit\" }\n")
	b.Config.DefaultOn = "fake:second"
	inProgress(t, b, "a", "fake:work")
	writeEvents(t, b, "work", limit5h("work", fixedNow.Add(-time.Minute)))
	poll(t, b)
	h, err := b.Harness("fake")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(h.(*fake.FakeHarness).Folder(), "sessions", "f0001.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"account": "second"`) {
		t.Errorf("session %s", data)
	}
}

// A handler in a task's recipe for a kind the watcher raises needs the watcher, as an on_limit does.
func TestARecipesHandlerForAWatcherEventNeedsTheWatcher(t *testing.T) {
	b := makeBarn(t, "")
	writeRecipe(t, b, "notify", "[events]\n\"task.stopped\" = { shell = \"notify\" }\n")
	inProgress(t, b, "a", "fake:work")
	if need, err := Needs(b); need != "" || err != nil {
		t.Fatalf("got %q %v", need, err)
	}
	remembers(t, b, "a", "notify")
	if need, err := Needs(b); need != "task.stopped" || err != nil {
		t.Fatalf("got %q %v", need, err)
	}
}
