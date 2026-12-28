package config

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Aydin-ab/barn/internal/testutil"
)

// Outside the message steps, a message says which session it goes to: a new one, which can name its account and
// args, or the task's.
func TestAMessageOnAnEventGoesToItsSession(t *testing.T) {
	testutil.Isolated(t)
	for value, want := range map[string]HandlerSpec{
		`{ text = "Sum up $BARN_TASK", session = "new", account = "codex:main" }`: {Kind: "text", Value: "Sum up $BARN_TASK", Session: "new", On: "codex:main"},
		`{ skill = "/sum", session = "new" }`:                                     {Kind: "skill", Skill: "/sum", Session: "new"},
		`{ skill = "/sum", text = "", session = "task" }`:                         {Kind: "text", Skill: "/sum", Session: "task"},
		`{ skill = "/sum", file = "sum.md", session = "task", args = ["--x"] }`:   {Kind: "file", Value: "sum.md", Skill: "/sum", Session: "task", Args: []string{"--x"}},
	} {
		cfg := mustLoad(t, write(t, t.TempDir(), twoAccounts+"[events]\n\"task.finished\" = "+value+"\n"))
		if got := cfg.Events.Get("task.finished").([]HandlerSpec)[0]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v", value, got)
		}
	}
}

// A message outside the message steps needs content and a session. The agent key it replaced shows the form to
// write instead.
func TestAMessageOnAnEventNeedsContentAndASession(t *testing.T) {
	testutil.Isolated(t)
	for value, want := range map[string]string{
		`{ text = "a" }`:                                           `bad handler {text = "a"}: write where the message goes: session = "new" or "task"`,
		`{ text = "", session = "new" }`:                           `bad handler {text = "", session = "new"}: the message is empty`,
		`{ session = "new" }`:                                      `bad message {session = "new"}: write a table with a skill, a text or a file`,
		`{ shell = "git log -1", session = "new" }`:                `bad handler {shell = "git log -1", session = "new"}: a message's keys are skill, text, file, session, account and args`,
		`{ text = "a", file = "b", session = "new" }`:              "bad message",
		`{ text = "a", colour = 1, session = "new" }`:              `bad handler {text = "a", colour = 1, session = "new"}: a message's keys are`,
		`{ text = "a", session = "fork" }`:                         `a message's session is "fork": write "new" or "task"`,
		`{ text = "a", session = 1 }`:                              `a message's session is 1: write "new" or "task"`,
		`{ text = "a", session = "task", account = "codex:main" }`: `a message with session = "task" takes no account: it goes to the task's session, on its account`,
		`{ agent = "a" }`:                                          `bad handler {agent = "a"}: write the message itself with its session: {text = "a", session = "new"}`,
		`{ agent = { file = "f.md" }, session = "task" }`:          `bad handler {agent = {file = "f.md"}, session = "task"}: write the message itself with its session: {file = "f.md", session = "task"}`,
		`{ prompt = "a" }`:                                         `bad handler {prompt = "a"}: write a table with shell, switch_to or a message`,
	} {
		refused(t, "[events]\n\"task.finished\" = "+value+"\n", want)
	}
}

// A sent message names only Barn's values, and its skill only a recipe's own, as a message on start_message does.
func TestASentMessageNamesOnlyBarnsValues(t *testing.T) {
	testutil.Isolated(t)
	for value, want := range map[string]string{
		`{ text = "Sum up $BARN_TAKS", session = "new" }`: "unknown $BARN_TAKS",
		`{ skill = "/sum $BARN_TASK", session = "new" }`:  "skill takes no $BARN_TASK: put it in text",
	} {
		refused(t, "[events]\n\"task.finished\" = "+value+"\n", want)
	}
}

// In a recipe, a sent message gets the recipe's folder and inputs: its skill keeps their names until it runs, and
// a relative file is in the recipe's folder.
func TestARecipesSentMessageGetsTheRecipesValues(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	folder := recipe(t, dir, "r", "[inputs]\nskill = { description = \"s\", default = \"/sum\" }\n"+
		"[events]\n\"task.finished\" = { skill = \"$BARN_INPUT_SKILL\", file = \"sum.md\", session = \"new\" }\n")
	cfg := mustLoad(t, write(t, dir, ""))
	r, err := cfg.LoadRecipe("r", "--recipe")
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"BARN_RECIPE": folder, "BARN_INPUT_SKILL": "/sum"}
	want := HandlerSpec{Kind: "file", Value: "sum.md", Skill: "$BARN_INPUT_SKILL", Session: "new", Env: env}
	spec := r.Events.Get("task.finished").([]HandlerSpec)[0]
	if !reflect.DeepEqual(spec, want) {
		t.Fatalf("%+v", spec)
	}
	if got := cfg.MessageFile(spec, nil); got != filepath.Join(folder, "sum.md") {
		t.Error(got)
	}
}

// Only write_task and events send a message to a session of its own. The other steps answer with output or an exit
// status, or act on the task, so they refuse a message before asking for its session.
func TestOnlyWriteTaskAndEventsSendAMessage(t *testing.T) {
	testutil.Isolated(t)
	for step, want := range map[string]string{
		"choose_account": "steps.choose_account can't take a message: it answers with a handler's output; write a shell handler",
		"setup_folder":   "steps.setup_folder can't take a message: it answers with a handler's output; write a shell handler",
		"check_launch":   "steps.check_launch can't take a message: it answers with a handler's exit status; write a shell handler",
		"check_finish":   "steps.check_finish can't take a message: it answers with a handler's exit status; write a shell handler",
		"open_session":   "steps.open_session can't take a message: it would start a session of its own, not open the task's; write a shell handler",
		"on_limit":       "steps.on_limit can't take a message: it would start a session of its own, not move the task; write switch_to or a shell handler",
	} {
		for _, value := range []string{`{ text = "x", session = "new" }`, `{ text = "x" }`} {
			refused(t, "[steps]\n"+step+" = "+value+"\n", want)
		}
	}
}

// write_task and the events with no task session take only a new session, and say so when the session is missing.
func TestWhereThereIsNoTaskSessionAMessageStartsANewOne(t *testing.T) {
	testutil.Isolated(t)
	for toml, want := range map[string]string{
		"[steps]\nwrite_task = { text = \"x\" }\n":                             `a message on steps.write_task needs session = "new": there's no task session there`,
		"[steps]\nwrite_task = { text = \"x\", session = \"task\" }\n":         `steps.write_task can't take session = "task": there's no task session there; write session = "new"`,
		"[events]\n\"task.created\" = { text = \"x\" }\n":                      `a message on events."task.created" needs session = "new": there's no task session there`,
		"[events]\n\"harness.limit\" = { text = \"x\", session = \"task\" }\n": `events."harness.limit" can't take session = "task"`,
	} {
		refused(t, toml, want)
	}
}

// A message on start_message or continue_message goes to the session Barn starts, so it takes no session, account
// or args. The agent key is gone there too.
func TestAMessageStepsMessageTakesNoSession(t *testing.T) {
	testutil.Isolated(t)
	for value, want := range map[string]string{
		`{ text = "x", session = "new" }`:        "steps.start_message's message goes to the session Barn starts, so it takes no session",
		`{ text = "x", account = "codex:main" }`: "steps.start_message's message goes to the session Barn starts, so it takes no account",
		`{ text = "x", args = ["--y"] }`:         "steps.start_message's message goes to the session Barn starts, so it takes no args",
		`{ agent = "x" }`:                        `steps.start_message can't take agent: write the message itself, such as {text = "x"}`,
	} {
		refused(t, "[steps]\nstart_message = "+value+"\n", want)
	}
}
