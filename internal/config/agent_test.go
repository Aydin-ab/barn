package config

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Aydin-ab/barn/internal/testutil"
)

// An agent takes a message, the prompt it starts with: a string is its text, and a table is a message like the
// prompt step's.
func TestAnAgentTakesAMessage(t *testing.T) {
	testutil.Isolated(t)
	for value, want := range map[string]HandlerSpec{
		`"Sum up $BARN_TASK"`:                 {Kind: "text", Value: "Sum up $BARN_TASK"},
		`{ text = "Sum up $BARN_TASK" }`:      {Kind: "text", Value: "Sum up $BARN_TASK"},
		`{ skill = "/sum" }`:                  {Kind: "skill", Skill: "/sum"},
		`{ skill = "/sum", text = "" }`:       {Kind: "text", Skill: "/sum"},
		`{ skill = "/sum", file = "sum.md" }`: {Kind: "file", Value: "sum.md", Skill: "/sum"},
		`{ shell = "git log -1" }`:            {Kind: "shell", Value: "git log -1"},
	} {
		cfg := mustLoad(t, write(t, t.TempDir(), twoAccounts+"[events]\n\"task.finished\" = { agent = "+value+", account = \"codex:main\" }\n"))
		got := cfg.Events.Get("task.finished").([]HandlerSpec)[0]
		if got.Kind != "agent" || got.On != "codex:main" || got.Message == nil || !reflect.DeepEqual(*got.Message, want) {
			t.Errorf("agent = %s: %+v, message %+v", value, got, got.Message)
		}
	}
}

// An agent needs a message, in its own key, and the prompt handler it replaced is gone.
func TestAnAgentNeedsAMessage(t *testing.T) {
	testutil.Isolated(t)
	for value, want := range map[string]string{
		`{ agent = "" }`:                         `bad handler {agent = ""}: the agent's message is empty`,
		`{ agent = { text = "" } }`:              `bad handler {agent = {text = ""}}: the agent's message is empty`,
		`{ agent = { shell = "" } }`:             `bad handler {agent = {shell = ""}}: the agent's message is empty`,
		`{ agent = 1 }`:                          `bad handler {agent = 1}: agent takes text or a message`,
		`{ agent = {} }`:                         "bad message {}",
		`{ agent = { text = "a", file = "b" } }`: "bad message",
		`{ agent = { agent = "a" } }`:            "bad message",
		`{ agent = "a", colour = 1 }`:            `bad handler {agent = "a", colour = 1}: write a table with shell, agent or switch_to`,
		`{ agent = "a", skill = "/s" }`:          `bad handler {agent = "a", skill = "/s"}: skill, text and file work only in a message`,
		`{ prompt = "a" }`:                       `bad handler {prompt = "a"}: write a table with shell, agent or switch_to`,
	} {
		refused(t, "[events]\n\"task.finished\" = "+value+"\n", want)
	}
}

// An agent's message names only Barn's values, and its skill only a recipe's own, as a message's does.
func TestAnAgentsMessageNamesOnlyBarnsValues(t *testing.T) {
	testutil.Isolated(t)
	for value, want := range map[string]string{
		`"Sum up $BARN_TAKS"`:            "unknown $BARN_TAKS",
		`{ text = "Sum up $BARN_TAKS" }`: "unknown $BARN_TAKS",
		`{ skill = "/sum $BARN_TASK" }`:  "skill takes no $BARN_TASK: put it in text",
	} {
		refused(t, "[events]\n\"task.finished\" = { agent = "+value+" }\n", want)
	}
}

// In a recipe, an agent's message gets the recipe's folder and inputs, like the prompt step's: its skill keeps
// their names until it runs, and a relative file is in the recipe's folder.
func TestARecipesAgentGetsTheRecipesValues(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	folder := recipe(t, dir, "r", "[inputs]\nskill = { description = \"s\", default = \"/sum\" }\n"+
		"[events]\n\"task.finished\" = { agent = { skill = \"$BARN_INPUT_SKILL\", file = \"sum.md\" } }\n")
	cfg := mustLoad(t, write(t, dir, ""))
	r, err := cfg.LoadRecipe("r", "--recipe")
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"BARN_RECIPE": folder, "BARN_INPUT_SKILL": "/sum"}
	want := HandlerSpec{Kind: "agent", Message: &HandlerSpec{Kind: "file", Value: "sum.md", Skill: "$BARN_INPUT_SKILL", Env: env}, Env: env}
	spec := r.Events.Get("task.finished").([]HandlerSpec)[0]
	if !reflect.DeepEqual(spec, want) {
		t.Fatalf("%+v, message %+v", spec, spec.Message)
	}
	if got := cfg.MessageFile(*spec.Message, nil); got != filepath.Join(folder, "sum.md") {
		t.Error(got)
	}
}
