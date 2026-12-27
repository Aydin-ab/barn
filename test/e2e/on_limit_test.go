package e2e

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const noAuto = "[watch]\nauto = false\n"

// recipeWorld is a watchWorld with the recipe auto, which sets on_limit. top goes first in the config, and match at the
// top of the recipe.
func recipeWorld(t *testing.T, top, extra, match string) *world {
	t.Helper()
	w := watchWorld(t, extra)
	w.write(filepath.Join(w.root, "recipes", "auto", "recipe.toml"), match+onLimit)
	w.write(w.config, top+w.read(w.config))
	return w
}

func (w *world) accountsOf(names ...string) []any {
	w.t.Helper()
	var out []any
	for _, name := range names {
		out = append(out, w.taskOf(name)["account"])
	}
	return out
}

func TestALimitMovesOnlyTheTasksWhoseRecipesSetOnLimit(t *testing.T) {
	t.Run("picked", func(t *testing.T) {
		w := recipeWorld(t, "", noAuto, "")
		w.ok("start", "a", "--recipe", "auto", "--no-open")
		w.ok("start", "b", "--no-open")
		w.writeLimit("work")
		w.ok("watch", "--once")
		equal(t, w.accountsOf("a", "b"), []any{"fake:second", "fake:work"})
	})
	t.Run("match", func(t *testing.T) {
		w := recipeWorld(t, "recipes = [\"auto\"]\n", noAuto, "match = { type = \"research\" }\n")
		w.ok("new", "c")
		taskMD := filepath.Join(w.tasks, "c", "TASK.md")
		w.write(taskMD, "---\ntype: research\n---\n"+w.read(taskMD))
		w.ok("start", "a", "--no-open")
		w.ok("start", "c", "--no-open")
		w.writeLimit("work")
		w.ok("watch", "--once")
		equal(t, w.accountsOf("a", "c"), []any{"fake:work", "fake:second"})
	})
	t.Run("dropped", func(t *testing.T) {
		w := recipeWorld(t, "recipes = [\"auto\"]\n", noAuto, "")
		w.ok("new", "c")
		w.ok("start", "a", "--no-recipe", "auto", "--no-open")
		w.ok("start", "b", "--no-open")
		w.ok("start", "c", "--no-open")
		w.writeLimit("work")
		w.ok("watch", "--once")
		equal(t, w.accountsOf("a", "b", "c"), []any{"fake:work", "fake:second", "fake:second"})
	})
}

func TestTheWatcherRunsWhileATaskHasAnOnLimit(t *testing.T) {
	w := recipeWorld(t, "", fastWatch, "")
	w.ok("start", "b", "--no-open")
	equal(t, []any{w.watcher(), exists(w.state("watch.log"))}, []any{0, false})
	w.ok("start", "a", "--recipe", "auto", "--no-open")
	pid := w.running()
	time.Sleep(500 * time.Millisecond)
	equal(t, w.running(), pid)
	w.ok("finish", "a")
	w.stopped()
	equal(t, w.taskOf("b")["status"], "in_progress")
	equal(t, w.read(w.state("watch.log")), "No task in progress needs barn watch, so it stopped.\n")
}

func TestDoctorWarnsForATasksOwnOnLimit(t *testing.T) {
	w := recipeWorld(t, "", noAuto, "")
	warns := func() bool {
		_, _, errOut := w.run("doctor")
		return strings.Contains(errOut, "a task in progress has an on_limit, but no barn watch is running")
	}
	w.ok("start", "b", "--no-open")
	equal(t, warns(), false)
	w.ok("start", "a", "--recipe", "auto", "--no-open")
	equal(t, warns(), true)
	w.ok("finish", "a")
	equal(t, warns(), false)
}

func TestAnEmptyOnLimitAnswerFallsBackToTheConfigsSwitch(t *testing.T) {
	for shell, want := range map[string]string{"true": "fake:second", "echo handled": "fake:work"} {
		w := watchWorld(t, noAuto+onLimit)
		w.write(filepath.Join(w.root, "recipes", "own", "recipe.toml"), "[steps]\non_limit = { shell = '"+shell+"' }\n")
		w.ok("start", "a", "--recipe", "own", "--no-open")
		w.writeLimit("work")
		w.ok("watch", "--once")
		equal(t, w.accountsOf("a"), []any{want})
	}
}

// An on_limit shell handler can switch its own task with barn switch: the watcher holds nothing that the switch
// waits on.
func TestAnOnLimitShellHandlerCanSwitchItsTask(t *testing.T) {
	w := watchWorld(t, noAuto+"[steps]\non_limit = { shell = '\""+barn+"\" switch \"$BARN_TASK\" fake:second --no-open' }\n")
	w.ok("start", "a", "--no-open")
	w.writeLimit("work")
	w.ok("watch", "--once")
	equal(t, w.accountsOf("a"), []any{"fake:second"})
}
