package commands_test

import (
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// A flag Barn sets, after --, is a bad argument: exit 2 with the usage, no harness run and nothing changed.
func TestArgsAfterTheDashesCantSetABarnFlag(t *testing.T) {
	runner := &run.ScriptedRunner{Lenient: true}
	b := tasksBarn(t, runner, "default_account = \"codex:a\"\n[accounts.codex]\na = \"~/a\"\n[accounts.claude-code]\nb = \"~/b\"\n")
	for _, name := range []string{"planned", "going", "finished"} {
		if code, _, errOut := barn(t, "new", name, "x"); code != 0 {
			t.Fatal(errOut)
		}
	}
	move(t, b, "going", model.InProgress)
	move(t, b, "finished", model.Done)
	refused := func(flag string, argv ...string) {
		t.Helper()
		code, out, errOut := barn(t, argv...)
		command := argv[0]
		if code != 2 || out != "" || !strings.HasPrefix(errOut, "usage: barn "+command+" ") ||
			!strings.HasSuffix(errOut, "\nbarn "+command+": error: args after --: Barn sets "+flag+", so remove it\n") {
			t.Errorf("%v: %d %q %q", argv, code, out, errOut)
		}
	}
	refused("--json", "start", "planned", "--", "--json")
	refused("--resume", "start", "planned", "--account", "claude-code:b", "--", "--model", "x", "--resume=1")
	refused("-c", "switch", "going", "claude-code:b", "--", "-c")
	refused("--json", "reopen", "finished", "--", "--json")
	refused("--json", "new", "fresh", "x", "--start", "--", "--json")
	refused("-p", "new", "fresh", "x", "--start", "--account", "claude-code:b", "--", "-p")
	if len(runner.Calls) != 0 {
		t.Errorf("ran %v", runner.Calls)
	}
	for name, want := range map[string]model.Status{"planned": model.Todo, "going": model.InProgress, "finished": model.Done} {
		if task, err := b.Store.Find(name); err != nil || task.Status != want {
			t.Errorf("%s: %v %v", name, task, err)
		}
	}
	// The same flag on a harness where Barn doesn't set it goes through, as far as the harness.
	if code, _, errOut := barn(t, "start", "planned", "--", "-c", "model=x"); code != 1 || !strings.Contains(errOut, "E008") {
		t.Errorf("%d %q", code, errOut)
	}
}

// Only a choose handler can pick another account, so with any other recipe a clash is refused before the task is made.
func TestNewStartRefusesABarnFlagBeforeMakingTheTask(t *testing.T) {
	b := tasksBarn(t, &run.ScriptedRunner{Lenient: true}, "recipes = [\"plain\"]\ndefault_account = \"codex:a\"\n[accounts.codex]\na = \"~/a\"\n")
	write(t, recipeFile(b, "plain"), "includes = [\"inner\"]\n[steps]\nchoose_account = false\ncheck_launch = { shell = \"true\" }\n")
	write(t, recipeFile(b, "inner"), "")
	write(t, recipeFile(b, "chooses"), "[steps]\nchoose_account = { shell = \"echo codex:a\" }\n")
	made := func(name string) bool {
		_, err := b.Store.Find(name)
		return err == nil
	}
	if code, _, errOut := barn(t, "new", "one", "x", "--start", "--", "--json"); code != 2 || made("one") {
		t.Errorf("%d %q, made %v", code, errOut, made("one"))
	}
	if barn(t, "new", "two", "x", "--start", "--recipe", "chooses", "--", "--json"); !made("two") {
		t.Error("two: the choose handler wasn't left to pick the account")
	}
	write(t, recipeFile(b, "outer"), "includes = [\"chooses\"]\n")
	if barn(t, "new", "three", "x", "--start", "--recipe", "outer", "--", "--json"); !made("three") {
		t.Error("three: the included choose handler wasn't left to pick the account")
	}
}
