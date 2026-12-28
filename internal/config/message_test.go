package config

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/testutil"
)

// refused loads toml as the config, then as the recipe r, and wants E005 with want from both.
func refused(t *testing.T, toml, want string) {
	t.Helper()
	dir := t.TempDir()
	_, err := LoadConfig(write(t, dir, toml), nil)
	if err == nil {
		t.Errorf("config %q loaded", toml)
	} else if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, want) {
		t.Errorf("config %q: %s %s\nwant %s", toml, e.Code, e.Message, want)
	}
	recipe(t, dir, "r", toml)
	_, err = mustLoad(t, write(t, dir, "")).LoadRecipe("r", "--recipe")
	if err == nil {
		t.Errorf("recipe %q loaded", toml)
	} else if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, "recipe r: "+want) {
		t.Errorf("recipe %q: %s %s\nwant %s", toml, e.Code, e.Message, want)
	}
}

// A string is no handler: alone or in a list, on a step or an event, in the config or a recipe, it's E005
// with the table to write.
func TestAStringIsNotAHandler(t *testing.T) {
	testutil.Isolated(t)
	want := `bad handler "notify \"$BARN_TASK\"": write { shell = "notify \"$BARN_TASK\"" }`
	value := `'notify "$BARN_TASK"'`
	for _, step := range Steps {
		refused(t, "[steps]\n"+step+" = "+value+"\n", want)
		if !IsAnswerStep(step) {
			refused(t, "[steps]\n"+step+" = ["+value+"]\n", want)
			refused(t, "[steps]\n"+step+" = [{ shell = \"a\" }, "+value+"]\n", want)
		}
	}
	for _, kind := range []string{"task.finished", "*"} {
		refused(t, "[events]\n\""+kind+"\" = "+value+"\n", want)
		refused(t, "[events]\n\""+kind+"\" = [{ shell = \"a\" }, "+value+"]\n", want)
	}
}

func TestMessageForms(t *testing.T) {
	testutil.Isolated(t)
	for value, want := range map[string]HandlerSpec{
		`{ skill = "/work" }`:                          {Kind: "skill", Skill: "/work"},
		`{ text = "do $BARN_TASK" }`:                   {Kind: "text", Value: "do $BARN_TASK"},
		`{ text = "" }`:                                {Kind: "text"},
		`{ file = "~/m.md" }`:                          {Kind: "file", Value: "~/m.md"},
		`{ shell = "say" }`:                            {Kind: "shell", Value: "say"},
		`{ skill = "/work", text = "x" }`:              {Kind: "text", Value: "x", Skill: "/work"},
		`{ file = "$BARN_TASK_PATH/m", skill = "/w" }`: {Kind: "file", Value: "$BARN_TASK_PATH/m", Skill: "/w"},
	} {
		for _, step := range messageSteps {
			cfg := mustLoad(t, write(t, t.TempDir(), "[steps]\n"+step+" = "+value+"\n"))
			if got := cfg.Steps.Get(step).(RecipeStep).Handlers; !reflect.DeepEqual(got, []HandlerSpec{want}) {
				t.Errorf("%s = %s: %+v", step, value, got)
			}
		}
	}
}

func TestMessageRefusals(t *testing.T) {
	testutil.Isolated(t)
	for value, want := range map[string]string{
		`{ skill = "work" }`:          `skill must start with /, such as "/work-on-task"`,
		`{ skill = "" }`:              `skill must start with /, such as "/work-on-task"`,
		`{ skill = 3, text = "x" }`:   `skill must start with /, such as "/work-on-task"`,
		`{}`:                          "bad message {}: write a table with a skill, a text or a file, or a skill and one of the others",
		`3`:                           "bad message 3",
		`{ text = "a", file = "b" }`:  `bad message {text = "a", file = "b"}`,
		`{ text = "a", shell = "b" }`: "bad message",
		`{ skill = "/s", file = "a", shell = "b"}`: "bad message",
		`{ skill = "/s", shell = "b" }`:            `bad message {skill = "/s", shell = "b"}: shell works only on its own, as a shell handler that prints the whole message`,
		`{ text = 1 }`:                             "bad message",
		`{ file = "" }`:                            "bad message",
		`{ python = "m:f" }`:                       "bad message",
	} {
		for _, step := range messageSteps {
			refused(t, "[steps]\n"+step+" = "+value+"\n", want)
		}
	}
	for _, step := range messageSteps {
		for key, value := range map[string]string{"session": `{ text = "p", session = "new" }`, "account": `{ text = "a", account = "fake:a" }`, "args": `{ skill = "/s", args = ["x"] }`} {
			refused(t, "[steps]\n"+step+" = "+value+"\n", "steps."+step+"'s message goes to the session Barn starts, so it takes no "+key)
		}
		refused(t, "[steps]\n"+step+" = { agent = { skill = \"/s\" } }\n", "steps."+step+
			" can't take agent: write the message itself, such as {skill = \"/s\"}")
		refused(t, "[steps]\n"+step+" = { switch_to = \"fake:a\" }\n", "steps."+step+
			" can't take switch_to: it works only on on_limit; write { text = \"…\" }")
		refused(t, "[steps]\n"+step+" = [{ text = \"a\" }]\n", "steps."+step+" takes one handler, not a list")
	}
}

// Outside start_message and continue_message, a message says which session it goes to: write_task and the events ask
// for it, and the other steps refuse a message.
func TestMessageKeysElsewhereAreRefused(t *testing.T) {
	testutil.Isolated(t)
	for _, value := range []string{`{ skill = "/s" }`, `{ text = "a" }`, `{ file = "a" }`} {
		for _, step := range Steps {
			switch {
			case contains(messageSteps, step):
			case step == "write_task":
				refused(t, "[steps]\n"+step+" = "+value+"\n", `a message on steps.write_task needs session = "new"`)
			default:
				refused(t, "[steps]\n"+step+" = "+value+"\n", "steps."+step+" can't take a message")
			}
		}
		want := "bad handler {" + strings.Trim(value, "{} ") + `}: write where the message goes: session = "new" or "task"`
		refused(t, "[events]\n\"task.finished\" = "+value+"\n", want)
		refused(t, "[events]\n\"*\" = [{ shell = \"a\" }, "+value+"]\n", want)
	}
}

// In a recipe, text and file hold the recipe's own values from when it loads, for when they run.
func TestRecipeMessagesGetTheRecipeAndItsInputs(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	folder := recipe(t, dir, "r", `[inputs]
who = { description = "w", default = "a $BARN_TASK" }
[steps]
start_message = { skill = "/go", text = "$BARN_RECIPE for $BARN_INPUT_WHO on $BARN_TASK" }
continue_message = { file = "$BARN_RECIPE/$BARN_INPUT_WHO/$BARN_TASK.md" }
`)
	env := map[string]string{"BARN_RECIPE": folder, "BARN_INPUT_WHO": "a $BARN_TASK"}
	cfg := mustLoad(t, write(t, dir, ""))
	r, err := cfg.LoadRecipe("r", "--recipe")
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Steps.Get("start_message").(RecipeStep).Handlers[0]; got.Value != "$BARN_RECIPE for $BARN_INPUT_WHO on $BARN_TASK" || !reflect.DeepEqual(got.Env, env) || got.Skill != "/go" {
		t.Errorf("%+v", got)
	}
	if got := r.Steps.Get("continue_message").(RecipeStep).Handlers[0]; cfg.MessageFile(got, map[string]string{"BARN_TASK": "t"}) != folder+"/a $BARN_TASK/t.md" {
		t.Errorf("%+v", got)
	}
	recipe(t, dir, "bad", "[steps]\nstart_message = { text = \"$BARN_INPUT_NOPE\" }\n")
	if _, err := mustLoad(t, write(t, dir, "")).LoadRecipe("bad", "--recipe"); err == nil || !strings.Contains(err.Error(), "uses $BARN_INPUT_NOPE, which it doesn't declare") {
		t.Error(err)
	}
}

func TestMessageFileExpandsAndResolves(t *testing.T) {
	home := testutil.Isolated(t)
	t.Setenv("NOTES", "/notes")
	dir := t.TempDir()
	cfg := mustLoad(t, write(t, dir, ""))
	for path, want := range map[string]string{
		"~/m.md":        filepath.Join(home, "m.md"),
		"$NOTES/m.md":   "/notes/m.md",
		"${NOTES}/m.md": "/notes/m.md",
		"/a/m.md":       "/a/m.md",
		"m.md":          filepath.Join(dir, "m.md"),
		"$UNSET_X/m.md": filepath.Join(dir, "$UNSET_X/m.md"),
		"/$$NOTES/{x}":  "/$NOTES/{x}",
		"/a/$BARN_TEXT": "/a",
	} {
		if got := cfg.MessageFile(HandlerSpec{Kind: "file", Value: path}, nil); got != want {
			t.Errorf("%s: %s, want %s", path, got, want)
		}
	}
	if got := cfg.MessageFile(HandlerSpec{Kind: "file", Value: "m.md", Env: map[string]string{"BARN_RECIPE": "/r"}}, nil); got != "/r/m.md" {
		t.Error(got)
	}
}

// A skill takes only a recipe's own values, kept as written with them in Env. $$ and braces pass; any other
// name, and a skill that doesn't start with / once filled in, are refused.
func TestSkillIsFixedText(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	recipe(t, dir, "r", `[inputs]
who = { description = "w", default = "a $BARN_TASK" }
go = { description = "g", default = "/go" }
[steps]
start_message = { skill = '/work $BARN_RECIPE ${BARN_INPUT_WHO} $$BARN_TASK $5 {"a": {{b}}}' }
continue_message = { skill = "$BARN_INPUT_GO", text = "x" }
`)
	r, err := mustLoad(t, write(t, dir, "")).LoadRecipe("r", "--recipe")
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Steps.Get("start_message").(RecipeStep).Handlers[0].Skill; got != `/work $BARN_RECIPE ${BARN_INPUT_WHO} $$BARN_TASK $5 {"a": {{b}}}` {
		t.Error(got)
	}
	if got := r.Steps.Get("continue_message").(RecipeStep).Handlers[0]; got.Skill != "$BARN_INPUT_GO" || got.Env["BARN_INPUT_GO"] != "/go" {
		t.Errorf("%+v", got)
	}
	recipe(t, dir, "noslash", "[inputs]\nwho = { description = \"w\", default = \"go\" }\n[steps]\nstart_message = { skill = \"$BARN_INPUT_WHO\" }\n")
	if _, err := mustLoad(t, write(t, dir, "")).LoadRecipe("noslash", "--recipe"); err == nil || !strings.Contains(err.Error(), "skill must start with /") {
		t.Error(err)
	}
	recipe(t, dir, "missing", "[inputs]\nwho = { description = \"w\" }\n[steps]\nstart_message = { skill = \"$BARN_INPUT_WHO\" }\n")
	r, err = mustLoad(t, write(t, dir, "")).LoadRecipe("missing", "--recipe")
	if err != nil {
		t.Fatalf("an input with no value yet: %v", err)
	}
	if got := r.Steps.Get("start_message").(RecipeStep).Handlers[0].Skill; got != "$BARN_INPUT_WHO" {
		t.Error(got)
	}
	for _, name := range []string{"BARN_TASK", "BARN_TASK_PATH", "BARN_ACCOUNT", "BARN_SESSION", "BARN_TEXT", "BARN_STEP", "HOME"} {
		refused(t, "[steps]\nstart_message = { skill = \"/work $"+name+"\" }\n", "skill takes no $"+name+": put it in text")
		refused(t, "[steps]\nstart_message = { skill = \"/work ${"+name+"}\" }\n", "skill takes no $"+name+": put it in text")
	}
}

// On a message step, a shell handler on its own is the base form: what it prints is the message.
func TestAShellHandlerGivesAMessageStepItsMessage(t *testing.T) {
	testutil.Isolated(t)
	for _, step := range messageSteps {
		cfg := mustLoad(t, write(t, t.TempDir(), "[steps]\n"+step+" = { shell = 'cat notes.md' }\n"))
		got := cfg.Steps.Get(step).(RecipeStep).Handlers
		if !reflect.DeepEqual(got, []HandlerSpec{{Kind: "shell", Value: "cat notes.md"}}) {
			t.Errorf("%s: %+v", step, got)
		}
	}
}
