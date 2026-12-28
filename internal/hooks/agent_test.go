package hooks

import (
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/config"
)

// An agent starts with its message, built as the start_message step's is: a text or a file's contents with
// Barn's values filled in, after the skill.
func TestAnAgentStartsWithItsMessage(t *testing.T) {
	f := setup(t)
	f.file("intake.md", "Write $BARN_TASK from $BARN_TEXT, for $$5.\n")
	for value, want := range map[string]string{
		`{ file = "intake.md" }`:                 "Write fix-auth from the text, for $5.\n",
		`{ skill = "/new", file = "intake.md" }`: "/new Write fix-auth from the text, for $5.\n",
		`"Write $BARN_TASK."`:                    "Write fix-auth.",
	} {
		h := f.make("[steps]\nwrite_task = { agent = "+value+", account = \"fake:b\" }\n", nil)
		if _, err := h.RunStep("write_task", f.taskEvent("step.write_task", "text", "the text"), none); err != nil {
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
	for _, value := range []string{`{ file = "blank.md" }`, `"$BARN_TEXT"`} {
		h := f.make("[events]\n\"task.finished\" = { agent = "+value+", account = \"fake:b\" }\n", nil)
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
