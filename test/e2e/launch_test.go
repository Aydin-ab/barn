package e2e

import (
	"path/filepath"
	"strings"
	"testing"
)

// The launch step runs before every command that launches a session, once the account is known, and its
// handler learns which command it is.
func TestLaunchRunsBeforeEveryLaunch(t *testing.T) {
	w := readyWorld(t)
	log := filepath.Join(w.root, "launches")
	w.writeConfig("[steps]\nlaunch = { shell = 'echo \"$BARN_COMMAND $BARN_ACCOUNT\" >> " + log + "' }\n")
	w.ok("new", "fix-auth")
	w.ok("start", "fix-auth")
	w.ok("switch", "fix-auth", "fake:second")
	stopSession(t, w, "f0002")
	if code, _, errOut := w.run("restore"); code != 0 {
		t.Fatalf("restore: %d %s", code, errOut)
	}
	w.ok("finish", "fix-auth")
	w.ok("reopen", "fix-auth")
	equal(t, w.read(log), "start fake:work\nswitch fake:second\nrestore fake:second\nreopen fake:second\n")
}

// A refused launch changes nothing: the task keeps its status, account and session, and no session starts or
// stops.
func TestARefusedLaunchChangesNothing(t *testing.T) {
	w := readyWorld(t)
	w.ok("new", "fix-auth")
	w.ok("start", "fix-auth")
	w.ok("new", "later")
	w.writeConfig("[steps]\nlaunch = { shell = 'echo no launches today >&2; exit 1' }\n")
	refused := "barn: E009 step launch failed: no launches today\n"
	equal(t, w.fails("E009", "start", "later", "--no-open"), refused)
	equal(t, w.taskOf("later")["status"], "todo")

	equal(t, w.fails("E009", "switch", "fix-auth", "fake:second", "--no-open"), refused)
	task := w.taskOf("fix-auth")
	equal(t, []any{task["status"], task["account"], task["session_id"]}, []any{"in_progress", "fake:work", "f0001"})
	session := filepath.Join(w.fake, "sessions", "f0001.json")
	equal(t, loads(t, w.read(session))["state"], "running")

	stopSession(t, w, "f0001")
	code, _, errOut := w.run("restore")
	equal(t, []any{code, errOut}, []any{1, "barn: E009 fix-auth: step launch failed: no launches today\n"})
	equal(t, loads(t, w.read(session))["state"], "stopped")

	w.ok("finish", "fix-auth")
	equal(t, w.fails("E009", "reopen", "fix-auth", "--no-open"), refused)
	equal(t, w.taskOf("fix-auth")["status"], "done")
}

// A switch at a limit is a launch by barn watch, which its launch step can tell apart and refuse.
func TestTheWatchersSwitchIsALaunchFromWatch(t *testing.T) {
	w := readyWorld(t)
	log := filepath.Join(w.root, "launches")
	w.writeConfig("[watch]\nauto = false\n[steps]\non_limit = { switch_to = \"fake:second\" }\n" +
		"launch = { shell = 'echo \"$BARN_COMMAND $BARN_ACCOUNT\" >> " + log + "' }\n")
	w.ok("new", "fix-auth")
	w.ok("start", "fix-auth")
	w.writeLimit("work")
	code, _, errOut := w.run("watch", "--once", "--json")
	equal(t, []any{code, errOut}, []any{0, ""})
	equal(t, w.read(log), "start fake:work\nwatch fake:second\n")
}

func TestALaunchCheckCanRefuseASwitchAtALimit(t *testing.T) {
	w := readyWorld(t)
	w.writeConfig("[watch]\nauto = false\n[steps]\non_limit = { switch_to = \"fake:second\" }\n" +
		"launch = { shell = 'test \"$BARN_COMMAND\" != watch || { echo not at a limit >&2; exit 1; }' }\n")
	w.ok("new", "fix-auth")
	w.ok("start", "fix-auth")
	w.writeLimit("work")
	_, _, errOut := w.run("watch", "--once", "--json")
	equal(t, errOut, "barn: warning: on_limit: switching fix-auth to fake:second failed: E009 step launch failed: not at a limit\n")
	equal(t, w.taskOf("fix-auth")["account"], "fake:work")
	equal(t, len(w.events("kind", "barn.handler_failed")), 1)
}

// barn restore takes --var, so a launch check that needs one can let a restore through.
func TestRestoreTakesVars(t *testing.T) {
	w := readyWorld(t)
	w.writeConfig("[vars]\nconfirm = { description = \"c\" }\n[steps]\nlaunch = { shell = 'test \"$BARN_VAR_CONFIRM\" = yes || { echo \"add --var confirm=yes\" >&2; exit 1; }' }\n")
	w.ok("new", "fix-auth")
	w.ok("start", "fix-auth", "--var", "confirm=yes")
	stopSession(t, w, "f0001")
	code, _, errOut := w.run("restore")
	equal(t, []any{code, errOut}, []any{1, "barn: E009 fix-auth: step launch failed: add --var confirm=yes\n"})
	code, out, errOut := w.run("restore", "--var", "confirm=yes")
	equal(t, []any{code, out, errOut}, []any{0, "Restored fix-auth on fake:work (session f0001).\n", ""})
}

// A var reaches only the handlers whose file declares it: a recipe's launch check gets the confirmation, and a
// config handler that sends every event elsewhere gets no var at all.
func TestAVarReachesOnlyTheHandlersThatDeclareIt(t *testing.T) {
	w := readyWorld(t)
	sent := filepath.Join(w.root, "sent.jsonl")
	w.writeConfig("[events]\n\"*\" = { shell = 'cat >> \"" + sent + "\"; echo >> \"" + sent + "\"' }\n")
	w.write(filepath.Join(filepath.Dir(w.config), "recipes", "guard", "recipe.toml"), "[vars]\nconfirm = { description = \"the profile to allow\" }\n"+
		"[steps]\nlaunch = { shell = 'test \"$BARN_VAR_CONFIRM\" = yes || { echo \"add --var confirm=yes\" >&2; exit 1; }' }\n")
	w.ok("new", "fix-auth")
	code, _, errOut := w.run("start", "fix-auth", "--recipe", "guard", "--no-open", "--var", "confirm=no")
	equal(t, []any{code, errOut}, []any{1, "barn: E009 step launch failed: add --var confirm=yes\n"})
	code, _, errOut = w.run("start", "fix-auth", "--recipe", "guard", "--no-open", "--var", "confirm=yes", "--var", "token=s3cret")
	equal(t, []any{code, errOut}, []any{0, "barn: warning: --var token reaches no handler: nothing declares it under [vars]\n"})
	lines := strings.Split(strings.TrimSpace(w.read(sent)), "\n")
	for _, line := range lines {
		if !strings.Contains(line, `"vars": {}`) || strings.Contains(line, "s3cret") {
			t.Errorf("the config's handler got vars: %s", line)
		}
	}
	if len(lines) < 2 {
		t.Fatalf("the config's handler should have seen task.created and task.started: %q", lines)
	}
}
