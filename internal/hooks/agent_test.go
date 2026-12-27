package hooks

import (
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/config"
)

// An agent starts with its message, built as the prompt step's is: a file's contents with Barn's values filled
// in, or a command's output, after the skill.
func TestAnAgentStartsWithItsMessage(t *testing.T) {
	f := setup(t)
	f.file("intake.md", "Write $BARN_TASK from $BARN_TEXT, for $$5.\n")
	for value, want := range map[string]string{
		`{ file = "intake.md" }`:                 "Write fix-auth from the text, for $5.\n",
		`{ skill = "/new", file = "intake.md" }`: "/new Write fix-auth from the text, for $5.\n",
		`{ shell = "say" }`:                      "Do $BARN_TASK.",
		`{ skill = "/new", shell = "say" }`:      "/new Do $BARN_TASK.",
	} {
		h := f.make("[steps]\nintake = { agent = "+value+", account = \"fake:b\" }\n", script("say", "\n Do $BARN_TASK. \n"))
		if _, err := h.RunStep("intake", f.taskEvent("step.intake", "text", "the text"), none); err != nil {
			t.Fatal(value, err)
		}
		launched := f.stub.launched[len(f.stub.launched)-1]
		if launched.Prompt != want || launched.Account.On() != "fake:b" {
			t.Errorf("agent = %s: %q on %s; want %q", value, launched.Prompt, launched.Account.On(), want)
		}
	}
}

// An agent whose message comes out empty fails, and starts nothing.
func TestAnAgentWithAnEmptyMessageFails(t *testing.T) {
	f := setup(t)
	f.file("blank.md", " \n")
	for _, value := range []string{`{ shell = "quiet" }`, `{ file = "blank.md" }`, `"$BARN_TEXT"`} {
		h := f.make("[events]\n\"task.finished\" = { agent = "+value+", account = \"fake:b\" }\n", script("quiet", " \n"))
		spec := h.Config.Events.Get("task.finished").([]config.HandlerSpec)[0]
		_, err := h.RunHandler(spec, f.taskEvent("task.finished"), EventTimeout, "")
		if e := barnErr(t, err, "E009"); !strings.Contains(e.Message, "the agent's message is empty") {
			t.Errorf("agent = %s: %s", value, e.Message)
		}
	}
	if len(f.stub.launched) != 0 {
		t.Fatal(f.stub.launched)
	}
}
