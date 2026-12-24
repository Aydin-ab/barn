package hooks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// printArgs is a shell handler that prints each word it gets on its own line, in brackets.
const printArgs = `for a in "$@"; do printf '[%s]\n' "$a"; done`

// A shell handler runs as written and gets each value as a BARN_ variable: a var holding spaces, ; and $(...)
// arrives whole, and nothing in it runs.
func TestShellHandlerGetsEachValueAsAVariable(t *testing.T) {
	f := setup(t)
	h := f.make("", nil)
	h.Vars = model.NewDict("ticket", "AB 12; touch PWNED $(touch PWNED2)", "empty", "")
	event := f.taskEvent("task.switched", "session", "s-2")
	spec := config.HandlerSpec{Kind: "shell", Value: `set -- "$BARN_TASK" "$BARN_TASK_PATH" "$BARN_ACCOUNT" "$BARN_SESSION" "$BARN_VAR_TICKET" "$BARN_VAR_EMPTY" "$BARN_VAR_UNSET"; ` + printArgs,
		Vars: []string{"ticket", "empty", "unset"}}
	got, err := h.RunHandler(spec, event, 5*time.Second, "")
	if err != nil {
		t.Fatal(err)
	}
	path := event.Data.Get("path").(string)
	want := "[fix-auth]\n[" + path + "]\n[fake:a]\n[s-2]\n[AB 12; touch PWNED $(touch PWNED2)]\n[]\n[]\n"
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
	event := f.taskEvent("task.switched", "session", "s-2")
	for _, value := range []string{
		"x $(touch " + pwned + ") 'q' \"d\" \\e ;",
		"a`b`touch " + pwned + "`c",
		"line1\nEOF\ntouch " + pwned + "\n#x",
	} {
		h.Vars = model.NewDict("v", value)
		for template, before := range map[string]string{
			`printf '%s\n' "$BARN_VAR_V"`:                           "",
			`x="Task $BARN_VAR_V"; printf '%s\n' "$x"`:              "Task ",
			"# don't break\nprintf '%s\\n' \"$BARN_VAR_V\"":         "",
			"cat <<EOF\n$BARN_VAR_V\nEOF":                           "",
			"cat <<'EOF' | sh\nprintf '%s\\n' \"$BARN_VAR_V\"\nEOF": "",
			`sh -c 'printf "%s\n" "$BARN_VAR_V"'`:                   "",
		} {
			got, _ := h.RunHandler(config.HandlerSpec{Kind: "shell", Value: template, Vars: []string{"v"}}, event, 5*time.Second, "")
			if _, err := os.Stat(pwned); err == nil {
				t.Fatalf("%q ran the value as code", template)
			}
			if got != before+value+"\n" {
				t.Errorf("%q: got %q", template, got)
			}
		}
	}
}

func TestIntakeGetsTextAndLinkAndOpenGetsAttach(t *testing.T) {
	f := setup(t)
	h := f.make("", nil)
	intake := f.taskEvent("step.intake", "text", "fix it; now", "link", "https://x/1")
	got, err := h.RunHandler(config.HandlerSpec{Kind: "shell", Value: `set -- "$BARN_TEXT" "$BARN_LINK" "${BARN_ATTACH-unset}"; ` + printArgs}, intake, 5*time.Second, "intake")
	if err != nil || got != "[fix it; now]\n[https://x/1]\n[unset]\n" {
		t.Fatalf("%q %v", got, err)
	}
	open := f.taskEvent("step.open", "attach", "fake attach 1")
	got, err = h.RunHandler(config.HandlerSpec{Kind: "shell", Value: `set -- "$BARN_ATTACH" "${BARN_TEXT-unset}"; ` + printArgs}, open, 5*time.Second, "open")
	if err != nil || got != "[fake attach 1]\n[unset]\n" {
		t.Fatalf("%q %v", got, err)
	}
}

// A barn run from a handler doesn't hand its own handlers the values of the run that started it.
func TestHandlersGetNoValuesLeftOverFromAnotherRun(t *testing.T) {
	t.Setenv("BARN_VAR_OLD", "stale")
	t.Setenv("BARN_TEXT", "stale")
	t.Setenv("BARN_TASK", "outer")
	f := setup(t)
	h := f.make("", nil)
	spec := config.HandlerSpec{Kind: "shell", Value: `env | grep -cE '^BARN_VA[R]_OLD=|^BARN_TEX[T]='; printf '%s\n' "$BARN_TASK"`}
	got, _ := h.RunHandler(spec, f.taskEvent("task.started"), 5*time.Second, "")
	if got != "0\nfix-auth\n" {
		t.Fatalf("%q", got)
	}
}

// A var may carry a secret, and every program a handler starts inherits its environment, so the environment holds
// only the vars its file declares and its command names: each one given, or empty.
func TestAHandlerGetsOnlyTheVarsItsFileDeclares(t *testing.T) {
	f := setup(t)
	h := f.make("", nil)
	h.Vars = model.NewDict("token", "S3CRET", "title", "T", "other", "O")
	spec := config.HandlerSpec{Kind: "shell", Value: `: "$BARN_VAR_TITLE $BARN_VAR_MISSING $BARN_VAR_TOKEN"; env | grep '^BARN_VA[R]_' | sort`,
		Vars: []string{"title", "missing", "other"}}
	got, _ := h.RunHandler(spec, f.taskEvent("task.started"), 5*time.Second, "")
	if got != "BARN_VAR_MISSING=\nBARN_VAR_TITLE=T\n" {
		t.Fatalf("%q", got)
	}
}

// A message fills in only the vars its file declares, so no other var reaches a session.
func TestAMessageFillsInOnlyTheDeclaredVars(t *testing.T) {
	f := setup(t)
	h := f.make("", nil)
	h.Vars = model.NewDict("token", "S3CRET", "title", "T")
	spec := config.HandlerSpec{Kind: "text", Value: "[$BARN_VAR_TITLE][$BARN_VAR_TOKEN]", Vars: []string{"title"}}
	got, err := h.RunHandler(spec, f.taskEvent("step.prompt"), 5*time.Second, "prompt")
	if err != nil || !strings.HasPrefix(got, "[T][") || strings.Contains(got, "S3CRET") {
		t.Fatalf("%q %v", got, err)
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
	h := f.make("[steps]\nprompt = { shell = 'echo \"$BARN_SESSION\"' }\n", nil)
	got, err := h.RunStepFor("prompt", f.taskEvent("step.prompt"), "s-9", none)
	if err != nil || got != "s-9" {
		t.Fatal(got, err)
	}
	got, err = h.RunStep("prompt", f.taskEvent("step.prompt"), none)
	if err != nil || got != "" {
		t.Fatalf("no session should give an empty BARN_SESSION: %q %v", got, err)
	}
	got, err = h.RunStep("prompt", f.taskEvent("step.prompt", "session", "s-3"), none)
	if err != nil || got != "s-3" {
		t.Fatal(got, err)
	}
}

func TestPromptHandlerGetsEveryValue(t *testing.T) {
	f := setup(t)
	h := f.make("[vars]\nticket = { description = \"t\" }\nunset = { description = \"u\" }\n[steps]\nintake = { prompt = '$BARN_TASK $BARN_ACCOUNT [$BARN_SESSION] $BARN_VAR_TICKET [$BARN_VAR_UNSET] $BARN_LINK $BARN_TEXT [$BARN_ATTACH] $BARN_EVENT $BARN_STEP', account = 'fake:b' }\n", nil)
	h.Vars = model.NewDict("ticket", "AB-12")
	event := f.taskEvent("step.intake", "text", "the text", "link", "L")
	if _, err := h.RunStepFor("intake", event, "s-1", none); err != nil {
		t.Fatal(err)
	}
	if got := f.stub.launched[0].Prompt; got != "fix-auth fake:a [s-1] AB-12 [] L the text [] step.intake intake" {
		t.Fatal(got)
	}
}

// The payload carries the vars the handler's file declares that the command was given, and no other.
func TestThePayloadCarriesTheDeclaredVars(t *testing.T) {
	given := model.NewDict("ticket", "AB-12", "env", "prod")
	for _, tc := range []struct {
		vars     *model.Dict
		declared []string
		want     string
	}{
		{nil, []string{"ticket"}, `{}`},
		{given, nil, `{}`},
		{given, []string{"ticket", "env"}, `{"ticket": "AB-12", "env": "prod"}`},
		{given, []string{"ticket", "missing"}, `{"ticket": "AB-12"}`},
	} {
		f := setup(t)
		runner := scripted(run.Completed{})
		h := f.make("", runner)
		h.Vars = tc.vars
		event := f.taskEvent("task.started")
		if _, err := h.RunHandler(config.HandlerSpec{Kind: "shell", Value: "cat", Vars: tc.declared}, event, 5*time.Second, ""); err != nil {
			t.Fatal(err)
		}
		got, err := model.LoadsDict(*runner.Calls[0].Stdin)
		if err != nil {
			t.Fatal(err)
		}
		if v := model.Dumps(got.Get("vars")); v != tc.want {
			t.Errorf("vars %s, want %s", v, tc.want)
		}
		if model.Dumps(got.Get("data")) != model.Dumps(event.Data) || got.Get("kind") != "task.started" {
			t.Errorf("payload %s", *runner.Calls[0].Stdin)
		}
	}
}

// A var reaches the handler but never the event log.
func TestEmitNeverLogsVars(t *testing.T) {
	f := setup(t)
	out := filepath.Join(f.dir, "handler.out")
	h := f.make("[vars]\ntoken = { description = \"t\" }\n[events]\n\"task.started\" = [{ shell = 'cat > "+out+"; echo \"$BARN_VAR_TOKEN\" >> "+out+"' }]\n", nil)
	h.Vars = model.NewDict("token", "s3cret-value")
	h.Emit(f.taskEvent("task.started", "session", "s-1"))
	if got := lines(t, out); strings.Count(got, "s3cret-value") != 2 {
		t.Fatalf("the handler should get the var in its payload and environment: %s", got)
	}
	logged, err := os.ReadFile(h.Log.Path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(logged), "s3cret-value") || strings.Contains(string(logged), "vars") {
		t.Fatalf("the log holds the var: %s", logged)
	}
}

// An intake handler gets barn new's --type, --priority and --due. Another step doesn't.
func TestIntakeGetsTheNewFlags(t *testing.T) {
	f := setup(t)
	h := f.make("", nil)
	show := config.HandlerSpec{Kind: "shell", Value: `set -- "${BARN_TYPE-unset}" "${BARN_PRIORITY-unset}" "${BARN_DUE-unset}"; ` + printArgs}
	got, err := h.RunHandler(show, f.taskEvent("step.intake", "type", "coding", "priority", "high", "due", "2027-01-15"), 5*time.Second, "intake")
	if err != nil || got != "[coding]\n[high]\n[2027-01-15]\n" {
		t.Fatalf("intake: %q %v", got, err)
	}
	got, err = h.RunHandler(show, f.taskEvent("step.open", "attach", "a"), 5*time.Second, "open")
	if err != nil || got != "[unset]\n[unset]\n[unset]\n" {
		t.Fatalf("open: %q %v", got, err)
	}
}
