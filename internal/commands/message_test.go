package commands_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/model"
)

// doctor checks a message's file, in the config and in a recipe, unless its path holds a value known only then.
func TestDoctorChecksMessageFiles(t *testing.T) {
	path, _ := configFile(t)
	dir := filepath.Dir(path)
	write(t, filepath.Join(dir, "a{b}.md"), "hi")
	write(t, filepath.Join(dir, "recipes", "r", "m.md"), "hi")
	write(t, filepath.Join(dir, "recipes", "r", "recipe.toml"), "[steps]\nprompt = { file = \"$BARN_RECIPE/m.md\" }\nhandoff = { file = \"$BARN_RECIPE\" }\n")
	write(t, path, "[steps]\nprompt = { file = \"a{b}.md\" }\nhandoff = { skill = \"/s\", file = \"nope.md\" }\n")
	_, checks, _ := checksOf(t, "doctor")
	for name, want := range map[string]struct {
		ok     bool
		detail string
	}{
		"step prompt":           {true, filepath.Join(dir, "a{b}.md")},
		"step handoff":          {false, filepath.Join(dir, "nope.md") + " doesn't exist"},
		"recipe r step prompt":  {true, filepath.Join(dir, "recipes", "r", "m.md")},
		"recipe r step handoff": {false, filepath.Join(dir, "recipes", "r") + " is a folder"},
	} {
		if c := checks[name]; c == nil || ok(c) != want.ok || c.Get("detail") != want.detail {
			t.Errorf("%s: %s", name, model.Dumps(c))
		}
	}
	t.Setenv("NOTES", dir)
	for file, want := range map[string]struct {
		ok     bool
		detail string
	}{
		"$BARN_TASK_PATH/m.md":    {true, "not checked"},
		"${NOTES}/$BARN_VAR_K.md": {true, "not checked"},
		"${NOTES}/a{b}.md":        {true, filepath.Join(dir, "a{b}.md")},
		"${NOTES}/nope.md":        {false, filepath.Join(dir, "nope.md") + " doesn't exist"},
		"${task}/m.md":            {false, "${task}/m.md doesn't exist"},
		"{nope}/m.md":             {false, filepath.Join(dir, "{nope}/m.md") + " doesn't exist"},
		"a$$b.md":                 {false, filepath.Join(dir, "a$b.md") + " doesn't exist"},
	} {
		write(t, path, "[vars]\nk = { description = \"k\" }\n[steps]\nprompt = { file = \""+file+"\" }\n")
		_, checks, _ = checksOf(t, "doctor")
		if c := checks["step prompt"]; c == nil || !strings.Contains(c.Get("detail").(string), want.detail) || ok(c) != want.ok {
			t.Errorf("%s: %s", file, model.Dumps(c))
		}
	}
}

func TestConfigShowsMessages(t *testing.T) {
	path, _ := configFile(t)
	write(t, path, "[steps]\nprompt = { text = \"Do $BARN_TASK\", skill = \"/work\" }\nhandoff = { skill = \"/resume\" }\n")
	_, out, _ := barn(t, "config")
	for _, line := range []string{`steps.prompt = { skill = "/work", text = "Do $BARN_TASK" }`, `steps.handoff = { skill = "/resume" }`} {
		if !strings.Contains(out, line+"\n") {
			t.Errorf("no %s in\n%s", line, out)
		}
	}
	_, data := runJSON(t, "config")
	if got, want := model.Dumps(dig(data, "config", "steps")), `{"prompt": {"skill": "/work", "text": "Do $BARN_TASK"}, "handoff": {"skill": "/resume"}}`; got != want {
		t.Errorf("got %s", got)
	}
}

// A skill prints as it's written in the config, so it can be pasted back; in a recipe its own values are filled
// in, a $ in one as $$, and an input with no value stays as written.
func TestShownSkillsLoadAgain(t *testing.T) {
	path, _ := configFile(t)
	dir := filepath.Dir(path)
	const line = `prompt = { skill = "/x $$HOME $$BARN_TASK $5" }`
	write(t, path, "[steps]\n"+line+"\n")
	_, out, _ := barn(t, "config")
	if !strings.Contains(out, "steps."+line+"\n") {
		t.Fatal(out)
	}
	write(t, filepath.Join(dir, "recipes", "r", "recipe.toml"), `[inputs]
who = { description = "w", default = "$HOME" }
later = { description = "l" }
[steps]
prompt = { skill = "/x $$HOME $BARN_INPUT_WHO" }
handoff = { skill = "/x $BARN_INPUT_LATER", text = "y" }
`)
	_, data := runJSON(t, "recipe", "show", "r")
	if got, want := model.Dumps(data.Get("steps")), `{"prompt": {"skill": "/x $$HOME $$HOME"}, "handoff": {"skill": "/x $BARN_INPUT_LATER", "text": "y"}}`; got != want {
		t.Errorf("got %s", got)
	}
}
