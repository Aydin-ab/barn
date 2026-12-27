package hooks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

func (f *fixture) file(rel, text string) string {
	f.t.Helper()
	path := filepath.Join(f.dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
	return path
}

// Each source with and without a skill, the skill alone, and an empty text: the skill, or no answer, which
// is Barn's default.
func TestMessages(t *testing.T) {
	f := setup(t)
	f.file("msg.md", "  Keep $BARN_TASK, {task} and $HOME\n")
	f.file("blank.md", " \n")
	for value, want := range map[string]string{
		`{ skill = "/work" }`:                          "/work",
		`{ text = "Do $BARN_TASK." }`:                  "Do fix-auth.",
		`{ skill = "/work", text = "Do $BARN_TASK." }`: "/work Do fix-auth.",
		`{ file = "msg.md" }`:                          "  Keep $BARN_TASK, {task} and $HOME\n",
		`{ skill = "/work", file = "msg.md" }`:         "/work   Keep $BARN_TASK, {task} and $HOME\n",
		`{ shell = "say" }`:                            "Do $BARN_TASK.",
		`{ skill = "/work", shell = "say" }`:           "/work Do $BARN_TASK.",
		`{ text = "" }`:                                "",
		`{ text = "$BARN_VAR_UNSET" }`:                 "",
		`{ file = "blank.md" }`:                        "",
		`{ shell = "quiet" }`:                          "",
		`{ skill = "/work", text = "" }`:               "/work",
		`{ skill = "/work", file = "blank.md" }`:       "/work",
		`{ skill = "/work", shell = "quiet" }`:         "/work",
	} {
		for _, step := range []string{"prompt", "handoff"} {
			h := f.make("[vars]\nunset = { description = \"u\" }\n[steps]\n"+step+" = "+value+"\n", script("say", "\n Do $BARN_TASK. \n", "quiet", " \n"))
			got, err := h.RunStep(step, f.taskEvent("step."+step), answer("unused"))
			if err != nil || got != want {
				t.Errorf("%s = %s: %q, %v; want %q", step, value, got, err, want)
			}
		}
	}
}

// text and the file path get the values when the step runs.
func TestMessagesGetTheRunsValues(t *testing.T) {
	f := setup(t)
	event := f.taskEvent("step.handoff")
	path := event.Data.Get("path").(string)
	f.file("fix-auth/s1/AB-12.md", "from the file")
	t.Setenv("MESSAGES", f.dir)
	for value, want := range map[string]string{
		`{ text = "$BARN_TASK $BARN_TASK_PATH $BARN_ACCOUNT $BARN_SESSION $BARN_VAR_TICKET [$BARN_TEXT$BARN_ATTACH] $BARN_EVENT $BARN_STEP {{x}}" }`: "fix-auth " + path + " fake:a s1 AB-12 [] step.handoff handoff {{x}}",
		`{ file = "$MESSAGES/$BARN_TASK/$BARN_SESSION/$BARN_VAR_TICKET.md" }`:                                                                        "from the file",
	} {
		h := f.make("[vars]\nticket = { description = \"t\" }\n[steps]\nhandoff = "+value+"\n", nil)
		h.Vars = model.NewDict("ticket", "AB-12")
		got, err := h.RunStepFor("handoff", event, "s1", none)
		if err != nil || got != want {
			t.Errorf("%s: %q, %v; want %q", value, got, err, want)
		}
	}
}

// A file that can't be read fails the step, naming the path, even with a skill.
func TestAMessageFileThatCantBeReadIsE009(t *testing.T) {
	f := setup(t)
	missing := filepath.Join(f.dir, "fix-auth.md")
	h := f.make("[steps]\nprompt = { skill = \"/work\", file = \""+f.dir+"/$BARN_TASK.md\" }\n", nil)
	_, err := h.RunStep("prompt", f.taskEvent("step.prompt"), answer("unused"))
	if e := barnErr(t, err, "E009"); e.Message != "step prompt failed: can't read "+missing+": no such file or directory" {
		t.Error(e.Message)
	}
	h = f.make("[steps]\nprompt = { file = \""+f.dir+"\" }\n", nil)
	_, err = h.RunStep("prompt", f.taskEvent("step.prompt"), answer("unused"))
	if e := barnErr(t, err, "E009"); !strings.Contains(e.Message, "can't read "+f.dir+": ") {
		t.Error(e.Message)
	}
}

// A recipe's message is read from the recipe's folder, its command gets the recipe's variables, and an empty
// one falls back to the layer before.
func TestRecipeMessages(t *testing.T) {
	f := setup(t)
	f.file("recipes/r/alice.md", "Hi from the file")
	inputs := "[inputs]\nwho = { description = \"w\", default = \"alice\" }\n[steps]\n"
	folder := filepath.Join(f.dir, "recipes", "r")
	for value, want := range map[string]string{
		`{ text = "$BARN_RECIPE $BARN_INPUT_WHO $BARN_TASK" }`:            folder + " alice fix-auth",
		`{ skill = "/s", file = "$BARN_RECIPE/$BARN_INPUT_WHO.md" }`:      "/s Hi from the file",
		`{ file = "$BARN_INPUT_WHO.md" }`:                                 "Hi from the file",
		`{ skill = "/s", shell = 'echo "$BARN_RECIPE $BARN_INPUT_WHO"' }`: "/s " + folder + " alice",
		`{ text = "" }`: "from the config",
	} {
		h := f.layered("[steps]\nprompt = { text = \"from the config\" }\n", run.SubprocessRunner{}, "r", inputs+"prompt = "+value+"\n")
		got, err := h.RunStep("prompt", f.taskEvent("step.prompt"), answer("unused"))
		if err != nil || got != want {
			t.Errorf("%s: %q, %v; want %q", value, got, err, want)
		}
	}
}

// Braces are text, whatever they hold, and so are other names and $$, in a message and in a prompt handler,
// in the config and in a recipe.
func TestPromptsKeepEverythingButBarnsNames(t *testing.T) {
	f := setup(t)
	t.Setenv("HOOKS_TEST_SECRET", "s3cret")
	text := `{"a": {"b": [1]}} {{x}} {} {task ${HOOKS_TEST_SECRET} $HOOKS_TEST_SECRET $1 ${x:-y} $(id) $$BARN_TASK $${BARN_TASK} $$$BARN_TASK a$$b on ${BARN_TASK}.`
	want := `{"a": {"b": [1]}} {{x}} {} {task ${HOOKS_TEST_SECRET} $HOOKS_TEST_SECRET $1 ${x:-y} $(id) $BARN_TASK ${BARN_TASK} $fix-auth a$b on fix-auth.`
	steps := "[steps]\nprompt = { text = '" + text + "' }\nintake = { prompt = '" + text + "', account = \"fake:a\" }\n"
	for i, h := range []*Hooks{f.make(steps, nil), f.layered("", nil, "r", steps)} {
		got, err := h.RunStep("prompt", f.taskEvent("step.prompt"), answer("unused"))
		if err != nil || got != want {
			t.Errorf("message: %q, %v; want %q", got, err, want)
		}
		if _, err := h.RunStep("intake", f.taskEvent("step.intake"), none); err != nil {
			t.Fatal(err)
		}
		if got := f.stub.launched[i].Prompt; got != want {
			t.Errorf("prompt handler: %q, want %q", got, want)
		}
	}
}

// A value is filled in once: a var, an input, a recipe's folder or a variable that holds a name, $$ or half
// of a reference is used as written, and never joins the text around it into another name.
func TestAFilledValueIsNeverExpanded(t *testing.T) {
	f := setup(t)
	f.dir = filepath.Join(f.dir, "$BARN_TASK $$")
	if err := os.MkdirAll(filepath.Join(f.dir, "Tasks"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOOKS_TEST_REF", "$BARN_ACCOUNT")
	f.file("recipes/r/$BARN_ACCOUNT/~/$HOME.md", "from the file")
	inputs := "[inputs]\nref = { description = \"r\", default = \"$HOME\" }\nname = { description = \"n\", default = \"BARN_TASK\" }\n[vars]\nv = { description = \"v\" }\ntilde = { description = \"t\" }\n[steps]\n"
	for value, want := range map[string]string{
		`{ text = "$BARN_VAR_V $BARN_INPUT_REF" }`:                        "$BARN_TASK $$ $HOME",
		`{ text = "$BARN_RECIPE" }`:                                       filepath.Join(f.dir, "recipes", "r"),
		`{ text = "${$BARN_INPUT_NAME} $BARN_TASK${BARN_INPUT_NAME}" }`:   "${BARN_TASK} fix-authBARN_TASK",
		`{ skill = "/s $BARN_INPUT_REF" }`:                                "/s $HOME",
		`{ file = "$HOOKS_TEST_REF/$BARN_VAR_TILDE/$BARN_INPUT_REF.md" }`: "from the file",
	} {
		h := f.layered("", nil, "r", inputs+"prompt = "+value+"\n")
		h.Vars = model.NewDict("v", "$BARN_TASK $$", "tilde", "~")
		got, err := h.RunStep("prompt", f.taskEvent("step.prompt"), none)
		if err != nil || got != want {
			t.Errorf("%s: %q, %v; want %q", value, got, err, want)
		}
	}
}
