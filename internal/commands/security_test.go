package commands_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/model"
)

// Doctor warns about a $BARN_ name in a shell command that nothing sets, in the config and in a recipe, and
// exits as it would without it.
func TestDoctorWarnsAboutUnknownNamesInShellCommands(t *testing.T) {
	path, _ := configFile(t)
	t.Setenv("BARN_COMMANDS_TEST", "x")
	write(t, filepath.Join(filepath.Dir(path), "recipes", "r", "recipe.toml"),
		"[steps]\nopen = { shell = 'echo \"$BARN_RECIPE $BARN_TSK\"' }\n[events]\n\"*\" = { shell = 'echo \"$BARN_EVNT\"' }\n")
	write(t, path, "[steps]\nopen = { shell = 'echo \"${BARN_ATTCH}\" \"$BARN_ATTCH\"' }\n"+
		"queue = [{ shell = 'echo \"$BARN_TASK $BARN_VAR_X $BARN_CONFIG $BARN_COMMANDS_TEST $HOME\"' }, { shell = 'BARN_MINE=1; echo \"$BARN_MINE\"' }]\n")
	_, _, errOut := barn(t, "doctor")
	names := "$BARN_TASK, $BARN_TASK_PATH, $BARN_ACCOUNT, $BARN_SESSION, $BARN_TEXT, $BARN_LINK, $BARN_ATTACH, $BARN_EVENT, $BARN_STEP, $BARN_VAR_<KEY>"
	want := "barn: warning: step open uses $BARN_ATTCH, which Barn doesn't set; the names are " + names + "\n" +
		"barn: warning: recipe r step open uses $BARN_TSK, which Barn doesn't set; the names are " + names + ", $BARN_RECIPE, $BARN_INPUT_<NAME>\n" +
		"barn: warning: recipe r event * uses $BARN_EVNT, which Barn doesn't set; the names are " + names + ", $BARN_RECIPE, $BARN_INPUT_<NAME>\n"
	if errOut != want {
		t.Errorf("got %q\nwant %q", errOut, want)
	}
	_, checks, _ := checksOf(t, "doctor")
	for _, name := range []string{"step open", "recipe r step open", "recipe r event *"} {
		if c := checks[name]; c == nil || !ok(c) {
			t.Errorf("%s: %s", name, model.Dumps(c))
		}
	}
}

// A shell command gets the attach line as BARN_ATTACH; one still holding {attach} is refused with that name.
func TestAShellCommandWithAPlaceholderIsRefused(t *testing.T) {
	path, _ := configFile(t)
	write(t, path, "[steps]\nopen = { shell = \"tmux new-window {attach}\" }\n")
	code, out, errOut := barn(t, "doctor")
	if code == 0 || !strings.Contains(out+errOut, `{attach} was renamed: write $BARN_ATTACH`) {
		t.Errorf("%d %q %q", code, out, errOut)
	}
	write(t, path, "[steps]\nopen = { shell = 'tmux new-window \"$BARN_ATTACH\"' }\n")
	if _, out, errOut := barn(t, "doctor"); strings.Contains(out+errOut, "BARN_ATTACH") {
		t.Errorf("%q %q", out, errOut)
	}
}

func chmod(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func permOf(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

// A configured state_dir is the user's folder: Barn never changes its mode, and doctor names it when
// others can read it.
func TestACustomStateDirKeepsItsModeAndDoctorWarns(t *testing.T) {
	path, _ := configFile(t)
	noClaude(t)
	state := filepath.Join(t.TempDir(), "shared")
	chmod(t, state, 0o755)
	barn(t, "init")
	write(t, path, "state_dir = \""+state+"\"\n")
	if code, _, errOut := barn(t, "new", "fix-build"); code != 0 {
		t.Fatalf("new: %d %q", code, errOut)
	}
	if !exists(filepath.Join(state, "events.jsonl")) {
		t.Fatal("no event log in the state folder")
	}
	if m := permOf(t, state); m != 0o755 {
		t.Errorf("state_dir: %04o", m)
	}
	_, _, errOut := barn(t, "doctor")
	want := "barn: warning: state folder " + state + " is mode 0755, readable by others (chmod 700)\n"
	if errOut != want {
		t.Errorf("got %q", errOut)
	}
}

// A configured cache_dir is the user's folder too: a usage read keeps its mode, and doctor names it.
func TestACustomCacheDirKeepsItsModeAndDoctorWarns(t *testing.T) {
	path, _ := configFile(t)
	noClaude(t)
	cache := filepath.Join(t.TempDir(), "shared")
	chmod(t, cache, 0o755)
	barn(t, "init")
	write(t, path, "cache_dir = \""+cache+"\"\n[accounts.fake]\nwork = \"~/fake-work\"\n")
	if code, _, errOut := barn(t, "accounts"); code != 0 {
		t.Fatalf("accounts: %d %q", code, errOut)
	}
	if !exists(filepath.Join(cache, "accounts", "fake-work.json")) {
		t.Fatal("no account cache in the cache folder")
	}
	if m := permOf(t, cache); m != 0o755 {
		t.Errorf("cache_dir: %04o", m)
	}
	want := "barn: warning: cache folder " + cache + " is mode 0755, readable by others (chmod 700)\n"
	if _, _, errOut := barn(t, "doctor"); !strings.Contains(errOut, want) || strings.Contains(errOut, "state folder") {
		t.Errorf("got %q", errOut)
	}
	chmod(t, cache, 0o700)
	if _, _, errOut := barn(t, "doctor"); strings.Contains(errOut, "cache folder") {
		t.Errorf("at 0700: got %q", errOut)
	}
}

func TestTheDefaultStateDirIsTightened(t *testing.T) {
	configFile(t)
	noClaude(t)
	state := config.StateDir(nil)
	chmod(t, state, 0o755)
	barn(t, "init")
	if code, _, errOut := barn(t, "new", "fix-build"); code != 0 {
		t.Fatalf("new: %d %q", code, errOut)
	}
	if m := permOf(t, state); m != 0o700 {
		t.Errorf("state: %04o", m)
	}
	if _, _, errOut := barn(t, "doctor"); strings.Contains(errOut, "state folder") {
		t.Errorf("got %q", errOut)
	}
}
