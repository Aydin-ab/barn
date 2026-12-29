package hooks

import (
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/config"
)

// A sent message is built as a message on start_message is: a text or a file's contents with Barn's values filled
// in, after the skill. A new session starts with it.
func TestASentMessageStartsANewSession(t *testing.T) {
	f := setup(t)
	f.file("wrap.md", "Wrap $BARN_TASK up, for $$5.\n")
	for value, want := range map[string]string{
		`file = "wrap.md"`:                  "Wrap fix-auth up, for $5.\n",
		`skill = "/wrap", file = "wrap.md"`: "/wrap Wrap fix-auth up, for $5.\n",
		`text = "Wrap $BARN_TASK up."`:      "Wrap fix-auth up.",
	} {
		h := f.make("[events]\n\"task.finished\" = { "+value+", account = \"fake:b\", session = \"new\" }\n", nil)
		before := len(f.stub.launched)
		h.Emit(f.taskEvent("task.finished"))
		if len(f.stub.launched) != before+1 {
			t.Fatal(value, f.stderr.String())
		}
		launched := f.stub.launched[len(f.stub.launched)-1]
		if launched.Prompt != want || launched.Account.On() != "fake:b" {
			t.Errorf("{ %s }: %q on %s; want %q", value, launched.Prompt, launched.Account.On(), want)
		}
	}
}

// A sent message that comes out empty fails, and starts nothing.
func TestASentMessageThatComesOutEmptyFails(t *testing.T) {
	f := setup(t)
	f.file("blank.md", " \n")
	for _, value := range []string{`file = "blank.md"`, `text = "$BARN_SESSION"`} {
		h := f.make("[events]\n\"task.finished\" = { "+value+", account = \"fake:b\", session = \"new\" }\n", nil)
		spec := h.Config.Events.Get("task.finished").([]config.HandlerSpec)[0]
		_, err := h.RunHandler(spec, f.taskEvent("task.finished"), EventTimeout, "")
		if e := barnErr(t, err, "E009"); !strings.Contains(e.Message, "the message is empty") {
			t.Errorf("{ %s }: %s", value, e.Message)
		}
	}
	if len(f.stub.launched) != 0 {
		t.Fatal(f.stub.launched)
	}
}
