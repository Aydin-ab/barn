package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRecipes runs two recipes on the fake harness: logbook, a default with an event handler and a finish
// step that call a script in its own folder, and quick, picked on barn new, whose false steps give Barn's
// built-in prompt over the config's.
func TestRecipes(t *testing.T) {
	w := readyWorld(t)
	logFile := filepath.Join(w.root, "log.txt")
	recipes := filepath.Join(w.root, "recipes")
	w.write(filepath.Join(recipes, "logbook", "recipe.toml"), `description = "log what happens"
[steps]
check_finish = { shell = '"$BARN_RECIPE/log.sh" finished' }
[events]
"task.started" = { shell = '"$BARN_RECIPE/log.sh" started' }
`)
	w.write(filepath.Join(recipes, "logbook", "log.sh"), "#!/bin/sh\necho \"$1 $BARN_TASK\" >> "+logFile+"\n")
	if err := os.Chmod(filepath.Join(recipes, "logbook", "log.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	w.write(filepath.Join(recipes, "quick", "recipe.toml"), "[steps]\nstart_message = false\n")
	config := w.read(w.config)
	w.write(w.config, "recipes = [\"logbook\"]\n"+config+"[steps]\nstart_message = { shell = \"echo From the config.\" }\n")

	w.ok("new", "fix-auth", "--recipe", "quick")
	w.ok("new", "other")
	equal(t, w.ok("show", "fix-auth")["recipes"], []any{
		map[string]any{"name": "logbook", "reason": "default"},
		map[string]any{"name": "quick", "reason": "picked"},
	})

	w.ok("start", "fix-auth", "--no-open")
	w.ok("start", "other", "--no-open")
	prompts := func(id string) any {
		return loads(t, w.read(filepath.Join(w.fake, "sessions", id+".json")))["prompts"]
	}
	doing := filepath.Join(w.tasks, "fix-auth")
	equal(t, prompts("f0001"), []any{"Do the task in TASK.md at " + doing + "."})
	equal(t, prompts("f0002"), []any{"From the config."})
	equal(t, w.read(logFile), "started fix-auth\nstarted other\n")

	w.ok("finish", "fix-auth", "--no-recipe", "logbook")
	w.ok("finish", "other")
	equal(t, w.read(logFile), "started fix-auth\nstarted other\nfinished other\n")
	equal(t, w.ok("show", "fix-auth")["recipes"], []any{map[string]any{"name": "logbook", "reason": "default"}})

	_, out, _ := w.run("config")
	if !strings.Contains(out, "# recipe logbook: log what happens\n") || !strings.Contains(out, "# recipe quick") {
		t.Fatal(out)
	}
	w.fails("E005", "reopen", "fix-auth", "--recipe", "nope")
}

// A key set on barn new is in TASK.md before the first start, so a default recipe that matches it applies to the
// task from the start, and only to that task.
func TestASetKeyMakesARecipeMatch(t *testing.T) {
	w := readyWorld(t)
	w.write(filepath.Join(w.root, "recipes", "in-repo", "recipe.toml"), "description = \"tasks with a repo\"\nmatch = { repo = \"*\" }\n")
	config := w.read(w.config)
	w.write(w.config, "recipes = [\"in-repo\"]\n"+config)
	w.ok("new", "with-repo", "--set", "repo=barn")
	w.ok("new", "without")
	equal(t, w.ok("show", "with-repo")["recipes"], []any{map[string]any{"name": "in-repo", "reason": "match: repo"}})
	equal(t, w.ok("show", "without")["recipes"], []any{})
}
