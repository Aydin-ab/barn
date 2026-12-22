package claudecode

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

func TestHasSkill(t *testing.T) {
	home := testutil.Isolated(t)
	put := func(rel, text string) {
		t.Helper()
		path := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c := New(map[string]any{}, &run.ScriptedRunner{}, t.TempDir())
	account := model.Account{Harness: "claude-code", Name: "a", ConfigDir: "~/acct"}
	check := func(want bool, names ...string) {
		t.Helper()
		for _, name := range names {
			if got := c.HasSkill(account, name); got != want {
				t.Errorf("%s: %v", name, got)
			}
		}
	}

	check(false, "anything")

	put("acct/skills/work-on-task/SKILL.md", "")
	put("acct/skills/folder/SKILL.md", "---\nname: named\ndescription: d\n---\nx\n")
	put("acct/skills/broken/SKILL.md", "---\nname: [\n---\n")
	put("acct/skills/empty/notes.md", "")
	put("acct/commands/fix.md", "")
	check(true, "work-on-task", "folder", "named", "broken", "fix")
	check(false, "work-on-tasks", "empty", "notes", "init", "kit:build")
}
