package config

import (
	"testing"

	"github.com/Aydin-ab/barn/internal/testutil"
)

// [vars] is gone: a config or recipe that still has it is refused, and a former $BARN_VAR_ name in a shell
// command is the shell's own variable.
func TestVarsAreGone(t *testing.T) {
	testutil.Isolated(t)
	refused(t, "[vars]\nticket = { description = \"t\" }\n", `unknown key "vars"`)
	dir := t.TempDir()
	recipe(t, dir, "r", "[steps]\nsetup_folder = { shell = 'echo \"$BARN_VAR_TICKET\"' }\n")
	cfg := mustLoad(t, write(t, dir, "[steps]\nsetup_folder = { shell = 'echo \"$BARN_VAR_TICKET\"' }\n"))
	if _, err := cfg.LoadRecipe("r", "--recipe"); err != nil {
		t.Error(err)
	}
}
