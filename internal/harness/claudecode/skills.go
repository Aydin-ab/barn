package claudecode

import (
	"os"
	"path/filepath"

	"github.com/Aydin-ab/barn/internal/frontmatter"
	"github.com/Aydin-ab/barn/internal/model"
)

// HasSkill reports whether the account's own folder has name as a skill, by its folder's name or the name in its
// SKILL.md, or as a command. A skill from Claude Code itself, a plugin or a project isn't there.
func (c *ClaudeCode) HasSkill(account model.Account, name string) bool {
	dir := expandUser(account.ConfigDir)
	if info, err := os.Stat(filepath.Join(dir, "commands", name+".md")); err == nil && !info.IsDir() {
		return true
	}
	folders, _ := os.ReadDir(filepath.Join(dir, "skills"))
	for _, f := range folders {
		data, err := os.ReadFile(filepath.Join(dir, "skills", f.Name(), "SKILL.md"))
		if err != nil {
			continue
		}
		if f.Name() == name {
			return true
		}
		if meta, _, err := frontmatter.Split(string(data)); err == nil && meta.Get("name") == name {
			return true
		}
	}
	return false
}
