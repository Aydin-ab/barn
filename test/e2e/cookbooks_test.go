package e2e

import (
	"os"
	"path/filepath"
	"testing"
)

// TestCookbook runs a scratch cookbook, alice, on the fake harness: daily includes log, which needs an input,
// and greet. barn start --recipe alice/daily is refused until the config sets the input, then runs all three.
func TestCookbook(t *testing.T) {
	w := readyWorld(t)
	alice := filepath.Join(w.root, "cookbooks", "alice")
	w.write(filepath.Join(alice, "README.md"), "# alice's recipes\n\nSet [recipe.\"alice/log\"] file.\n")
	w.write(filepath.Join(alice, "recipes", "daily", "recipe.toml"), "description = \"alice's day\"\nincludes = [\"log\", \"greet\"]\n")
	w.write(filepath.Join(alice, "recipes", "greet", "recipe.toml"), "[steps]\nstart_message = { shell = \"echo Hello from greet.\" }\n")
	w.write(filepath.Join(alice, "recipes", "log", "recipe.toml"), `[inputs]
file = { description = "where the log goes" }
[events]
"task.started" = { shell = '"$BARN_RECIPE/log.sh" "$BARN_INPUT_FILE"' }
`)
	w.write(filepath.Join(alice, "recipes", "log", "log.sh"), "#!/bin/sh\nmkdir -p \"$(dirname \"$1\")\"\necho \"started $BARN_TASK\" >> \"$1\"\n")
	if err := os.Chmod(filepath.Join(alice, "recipes", "log", "log.sh"), 0o755); err != nil {
		t.Fatal(err)
	}

	w.ok("new", "x")
	errOut := w.fails("E005", "start", "x", "--recipe", "alice/daily", "--no-open")
	equal(t, errOut, `barn: E005 config: alice/log needs input "file" (where the log goes): add  file = "…"  under [recipe."alice/log"] in your config (in `+w.config+")\n")
	if _, err := os.Stat(filepath.Join(w.tasks, "x")); err != nil {
		t.Fatal("the refused start moved the task:", err)
	}

	config := w.read(w.config)
	w.write(w.config, config+"[recipe.\"alice/log\"]\nfile = \"~/barn logs/started.txt\"\n")
	equal(t, w.ok("recipe", "show", "alice/log")["inputs"], []any{map[string]any{
		"name": "file", "description": "where the log goes", "value": filepath.Join(w.home, "barn logs", "started.txt"), "source": "yours",
	}})
	w.ok("start", "x", "--recipe", "alice/daily", "--no-open")
	equal(t, w.read(filepath.Join(w.home, "barn logs", "started.txt")), "started x\n")
	equal(t, loads(t, w.read(filepath.Join(w.fake, "sessions", "f0001.json")))["prompts"], []any{"Hello from greet."})
	equal(t, w.ok("show", "x")["recipes"], []any{
		map[string]any{"name": "alice/log", "reason": "included by alice/daily"},
		map[string]any{"name": "alice/greet", "reason": "included by alice/daily"},
		map[string]any{"name": "alice/daily", "reason": "picked"},
	})
}
