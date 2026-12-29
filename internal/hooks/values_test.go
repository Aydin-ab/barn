package hooks

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/config"
)

// printArgs is a shell handler that prints each word it gets on its own line, in brackets.
const printArgs = `for a in "$@"; do printf '[%s]\n' "$a"; done`

// A shell handler runs as written and gets each value as a BARN_ variable: a text holding spaces, ; and $(...)
// arrives whole, and nothing in it runs.
func TestShellHandlerGetsEachValueAsAVariable(t *testing.T) {
	f := setup(t)
	h := f.make("", nil)
	event := f.taskEvent("step.open_session", "attach", "AB 12; touch PWNED $(touch PWNED2)", "session_id", "s-2")
	spec := config.HandlerSpec{Kind: "shell", Value: `set -- "$BARN_TASK" "$BARN_TASK_PATH" "$BARN_ACCOUNT" "$BARN_SESSION" "$BARN_ATTACH"; ` + printArgs}
	got, err := h.RunHandler(spec, event, 5*time.Second, "open_session")
	if err != nil {
		t.Fatal(err)
	}
	path := event.Data.Get("path").(string)
	want := "[fix-auth]\n[" + path + "]\n[fake:a]\n[s-2]\n[AB 12; touch PWNED $(touch PWNED2)]\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	for _, name := range []string{"PWNED", "PWNED2"} {
		if _, err := os.Stat(filepath.Join(path, name)); err == nil {
			t.Fatalf("%s ran", name)
		}
	}
}

// The usual ways to use a value get it exactly and never run it, a shell started by the handler included.
func TestAValueNeverRunsAsCode(t *testing.T) {
	f := setup(t)
	h := f.make("", nil)
	pwned := filepath.Join(t.TempDir(), "PWNED")
	for _, value := range []string{
		"x $(touch " + pwned + ") 'q' \"d\" \\e ;",
		"a`b`touch " + pwned + "`c",
		"line1\nEOF\ntouch " + pwned + "\n#x",
	} {
		event := f.taskEvent("step.open_session", "attach", value)
		for template, before := range map[string]string{
			`printf '%s\n' "$BARN_ATTACH"`:                           "",
			`x="Task $BARN_ATTACH"; printf '%s\n' "$x"`:              "Task ",
			"# don't break\nprintf '%s\\n' \"$BARN_ATTACH\"":         "",
			"cat <<EOF\n$BARN_ATTACH\nEOF":                           "",
			"cat <<'EOF' | sh\nprintf '%s\\n' \"$BARN_ATTACH\"\nEOF": "",
			`sh -c 'printf "%s\n" "$BARN_ATTACH"'`:                   "",
		} {
			got, _ := h.RunHandler(config.HandlerSpec{Kind: "shell", Value: template}, event, 5*time.Second, "open_session")
			if _, err := os.Stat(pwned); err == nil {
				t.Fatalf("%q ran the value as code", template)
			}
			if got != before+value+"\n" {
				t.Errorf("%q: got %q", template, got)
			}
		}
	}
}

func TestCheckGetsCommandAndOpenGetsAttach(t *testing.T) {
	f := setup(t)
	h := f.make("", nil)
	check := f.taskEvent("step.check_launch", "command", "start")
	got, err := h.RunHandler(config.HandlerSpec{Kind: "shell", Value: `set -- "$BARN_COMMAND" "${BARN_ATTACH-unset}"; ` + printArgs}, check, 5*time.Second, "check_launch")
	if err != nil || got != "[start]\n[unset]\n" {
		t.Fatalf("%q %v", got, err)
	}
	open := f.taskEvent("step.open_session", "attach", "fake attach 1")
	got, err = h.RunHandler(config.HandlerSpec{Kind: "shell", Value: `set -- "$BARN_ATTACH" "${BARN_COMMAND-unset}"; ` + printArgs}, open, 5*time.Second, "open_session")
	if err != nil || got != "[fake attach 1]\n[unset]\n" {
		t.Fatalf("%q %v", got, err)
	}
}

// A barn run from a handler doesn't hand its own handlers the values of the run that started it.
func TestHandlersGetNoValuesLeftOverFromAnotherRun(t *testing.T) {
	t.Setenv("BARN_INPUT_OLD", "stale")
	t.Setenv("BARN_ATTACH", "stale")
	t.Setenv("BARN_TASK", "outer")
	f := setup(t)
	h := f.make("", nil)
	spec := config.HandlerSpec{Kind: "shell", Value: `env | grep -cE '^BARN_INPU[T]_OLD=|^BARN_ATTAC[H]='; printf '%s\n' "$BARN_TASK"`}
	got, _ := h.RunHandler(spec, f.taskEvent("task.started"), 5*time.Second, "")
	if got != "0\nfix-auth\n" {
		t.Fatalf("%q", got)
	}
}

// A recipe's shell handler gets its folder and inputs beside the run's values.
func TestARecipesShellHandlerGetsItsFolderAndInputs(t *testing.T) {
	f := setup(t)
	h := f.make("", nil)
	spec := config.HandlerSpec{Kind: "shell", Value: `printf '%s|%s|%s' "$BARN_RECIPE" "$BARN_INPUT_ROOT" "$BARN_TASK"`,
		Env: map[string]string{"BARN_RECIPE": "/my recipes/wt", "BARN_INPUT_ROOT": "it's; $(x)"}}
	got, _ := h.RunHandler(spec, f.taskEvent("task.started"), 5*time.Second, "")
	if got != "/my recipes/wt|it's; $(x)|fix-auth" {
		t.Fatalf("%q", got)
	}
}

func TestRunStepForGivesTheSession(t *testing.T) {
	f := setup(t)
	h := f.make("[steps]\nstart_message = { shell = 'echo \"$BARN_SESSION\"' }\n", nil)
	got, err := h.RunStepFor("start_message", f.taskEvent("step.start_message"), "s-9", none)
	if err != nil || got != "s-9" {
		t.Fatal(got, err)
	}
	got, err = h.RunStep("start_message", f.taskEvent("step.start_message"), none)
	if err != nil || got != "" {
		t.Fatalf("no session should give an empty BARN_SESSION: %q %v", got, err)
	}
	got, err = h.RunStep("start_message", f.taskEvent("step.start_message", "session_id", "s-3"), none)
	if err != nil || got != "s-3" {
		t.Fatal(got, err)
	}
}

func TestAnAgentGetsEveryValue(t *testing.T) {
	f := setup(t)
	h := f.make("", nil)
	spec := config.HandlerSpec{Kind: "text", Value: "$BARN_TASK $BARN_ACCOUNT [$BARN_SESSION] [$BARN_COMMAND] [$BARN_ATTACH] $BARN_EVENT [$BARN_STEP]", On: "fake:b", Session: "new"}
	if _, err := h.RunHandler(spec, f.taskEvent("task.finished", "session_id", "s-1"), EventTimeout, ""); err != nil {
		t.Fatal(err)
	}
	if got := f.stub.launched[0].Prompt; got != "fix-auth fake:a [s-1] [] [] task.finished []" {
		t.Fatal(got)
	}
}
