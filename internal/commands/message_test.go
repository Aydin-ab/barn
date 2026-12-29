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
	write(t, filepath.Join(dir, "recipes", "r", "recipe.toml"), "[steps]\nstart_message = { file = \"$BARN_RECIPE/m.md\" }\ncontinue_message = { file = \"$BARN_RECIPE\" }\n")
	write(t, path, "[steps]\nstart_message = { file = \"a{b}.md\" }\ncontinue_message = { skill = \"/s\", file = \"nope.md\" }\n")
	_, checks, _ := checksOf(t, "doctor")
	for name, want := range map[string]struct {
		ok     bool
		detail string
	}{
		"step start_message":             {true, filepath.Join(dir, "a{b}.md")},
		"step continue_message":          {false, filepath.Join(dir, "nope.md") + " doesn't exist"},
		"recipe r step start_message":    {true, filepath.Join(dir, "recipes", "r", "m.md")},
		"recipe r step continue_message": {false, filepath.Join(dir, "recipes", "r") + " is a folder"},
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
		"$BARN_TASK_PATH/m.md": {true, "not checked"},
		"${NOTES}/a{b}.md":     {true, filepath.Join(dir, "a{b}.md")},
		"${NOTES}/nope.md":     {false, filepath.Join(dir, "nope.md") + " doesn't exist"},
		"${task}/m.md":         {false, "${task}/m.md doesn't exist"},
		"{nope}/m.md":          {false, filepath.Join(dir, "{nope}/m.md") + " doesn't exist"},
		"a$$b.md":              {false, filepath.Join(dir, "a$b.md") + " doesn't exist"},
	} {
		write(t, path, "[steps]\nstart_message = { file = \""+file+"\" }\n")
		_, checks, _ = checksOf(t, "doctor")
		if c := checks["step start_message"]; c == nil || !strings.Contains(c.Get("detail").(string), want.detail) || ok(c) != want.ok {
			t.Errorf("%s: %s", file, model.Dumps(c))
		}
	}
}

func TestConfigShowsMessages(t *testing.T) {
	path, _ := configFile(t)
	write(t, path, "[steps]\nstart_message = { text = \"Do $BARN_TASK\", skill = \"/work\" }\ncontinue_message = { skill = \"/resume\" }\n")
	_, out, _ := barn(t, "config")
	for _, line := range []string{`steps.start_message = { skill = "/work", text = "Do $BARN_TASK" }`, `steps.continue_message = { skill = "/resume" }`} {
		if !strings.Contains(out, line+"\n") {
			t.Errorf("no %s in\n%s", line, out)
		}
	}
	_, data := runJSON(t, "config")
	if got, want := model.Dumps(dig(data, "config", "steps")), `{"start_message": {"skill": "/work", "text": "Do $BARN_TASK"}, "continue_message": {"skill": "/resume"}}`; got != want {
		t.Errorf("got %s", got)
	}
}

// A skill prints as it's written in the config, so it can be pasted back; in a recipe its own values are filled
// in, a $ in one as $$, and an input with no value stays as written.
func TestShownSkillsLoadAgain(t *testing.T) {
	path, _ := configFile(t)
	dir := filepath.Dir(path)
	const line = `start_message = { skill = "/x $$HOME $$BARN_TASK $5" }`
	write(t, path, "[steps]\n"+line+"\n")
	_, out, _ := barn(t, "config")
	if !strings.Contains(out, "steps."+line+"\n") {
		t.Fatal(out)
	}
	write(t, filepath.Join(dir, "recipes", "r", "recipe.toml"), `[inputs]
who = { description = "w", default = "$HOME" }
later = { description = "l" }
[steps]
start_message = { skill = "/x $$HOME $BARN_INPUT_WHO" }
continue_message = { skill = "/x $BARN_INPUT_LATER", text = "y" }
`)
	_, data := runJSON(t, "recipe", "show", "r")
	if got, want := model.Dumps(data.Get("steps")), `{"start_message": {"skill": "/x $$HOME $$HOME"}, "continue_message": {"skill": "/x $BARN_INPUT_LATER", "text": "y"}}`; got != want {
		t.Errorf("got %s", got)
	}
}

// doctor checks an agent's message file as it checks a message step's, in the config and in a recipe.
func TestDoctorChecksAnAgentsMessage(t *testing.T) {
	path, _ := configFile(t)
	dir := filepath.Dir(path)
	write(t, filepath.Join(dir, "recipes", "r", "sum.md"), "hi")
	write(t, filepath.Join(dir, "recipes", "r", "recipe.toml"), "[events]\n\"task.finished\" = { skill = \"/s\", file = \"sum.md\", session = \"new\" }\n")
	write(t, path, "[events]\n\"task.created\" = { file = \"nope.md\", session = \"new\" }\n\"task.reopened\" = { file = \"gone.md\", session = \"new\" }\n")
	_, checks, _ := checksOf(t, "doctor")
	for name, want := range map[string]struct {
		ok     bool
		detail string
	}{
		"event task.created":           {false, filepath.Join(dir, "nope.md") + " doesn't exist"},
		"recipe r event task.finished": {true, filepath.Join(dir, "recipes", "r", "sum.md")},
	} {
		if c := checks[name]; c == nil || ok(c) != want.ok || c.Get("detail") != want.detail {
			t.Errorf("%s: %s", name, model.Dumps(c))
		}
	}
	if c := checks["event task.reopened"]; c == nil || ok(c) || c.Get("detail") != filepath.Join(dir, "gone.md")+" doesn't exist" {
		t.Errorf("event task.reopened: %s", model.Dumps(c))
	}
}

// barn config shows a sent message as it's written, with its account, session and args, so it loads again.
func TestConfigShowsASentMessageAsWritten(t *testing.T) {
	path, _ := configFile(t)
	write(t, path, "[accounts.fake]\na = \"~/fa\"\n[events]\n\"task.finished\" = [{ skill = \"/sum\", file = \"sum.md\", session = \"task\" }, "+
		"{ text = \"Sum up.\", account = \"fake:a\", session = \"new\", args = [\"--model\", \"haiku\"] }]\n")
	code, out, _ := barn(t, "config")
	for _, want := range []string{`{ skill = "/sum", file = "sum.md", session = "task" }`,
		`{ text = "Sum up.", account = "fake:a", session = "new", args = ["--model", "haiku"] }`} {
		if code != 0 || !strings.Contains(out, want) {
			t.Errorf("%d: no %q in %q", code, want, out)
		}
	}
}
