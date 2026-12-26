package commands_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// varsBarn is tasksBarn on the fake, with every event handled by a shell handler that writes the event's
// kind and BARN_VAR_TOKEN to out.
func varsBarn(t *testing.T, out string) *app.Barn {
	t.Helper()
	acct := t.TempDir()
	b := tasksBarn(t, nil, varsConfig(acct, out))
	t.Setenv("BARN_FAKE_DIR", filepath.Join(acct, "fake"))
	return b
}

func varsConfig(acct, out string) string {
	return "default_account = \"fake:work\"\n[accounts.fake]\nwork = \"" + acct + "\"\nother = \"" + acct + "\"\n" +
		"[vars]\ntoken = { description = \"t\" }\n[events]\n\"*\" = [{ shell = 'echo \"$BARN_EVENT\" \"$BARN_VAR_TOKEN\" >> " + out + "' }]\n"
}

// Every lifecycle command takes --var and gives it to its handlers, and no file Barn writes holds it.
func TestVarsReachHandlersAndNoFile(t *testing.T) {
	out := filepath.Join(t.TempDir(), "handler.out")
	b := varsBarn(t, out)
	for _, argv := range [][]string{
		{"new", "fix-auth", "--var", "token=SECRET-new"},
		{"start", "fix-auth", "--no-open", "--var", "token=SECRET-start"},
		{"switch", "fix-auth", "fake:other", "--no-open", "--var=token=SECRET-switch"},
		{"reset", "fix-auth", "--var", "token=SECRET-reset"},
		{"start", "fix-auth", "--no-open"},
		{"finish", "fix-auth", "--var", "token=SECRET-finish"},
		{"reopen", "fix-auth", "--no-open", "--var", "token=SECRET-reopen"},
	} {
		if code, stdout, stderr := barn(t, argv...); code != 0 {
			t.Fatalf("%v: %d %s %s", argv, code, stdout, stderr)
		}
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want := "task.created SECRET-new\ntask.started SECRET-start\ntask.switched SECRET-switch\ntask.reset SECRET-reset\n" +
		"task.started \ntask.finished SECRET-finish\ntask.reopened SECRET-reopen\n"
	if string(got) != want {
		t.Fatalf("handler got %q, want %q", got, want)
	}
	roots := []string{filepath.Dir(b.Config.TasksDir), b.Config.StateDir, b.Config.CacheDir, os.Getenv("BARN_FAKE_DIR"), os.Getenv("HOME")}
	files := 0
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			files++
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), "SECRET") {
				t.Errorf("%s holds a var: %s", path, data)
			}
			return nil
		})
	}
	sidecar := filepath.Join(b.Store.Root, "fix-auth", ".barn.json")
	log := filepath.Join(b.Config.StateDir, "events.jsonl")
	if !exists(sidecar) || !exists(log) || files < 3 {
		t.Fatalf("the sidecar and the log should have been checked (%d files)", files)
	}
}

func TestVarRepeatsAndTheLastOneWins(t *testing.T) {
	runner := &run.ScriptedRunner{Script: map[string][]run.Completed{"sh": {{}}}}
	tasksBarn(t, runner, "[vars]\na = { description = \"a\" }\nb = { description = \"b\" }\nc = { description = \"c\" }\n[steps]\nintake = { shell = 'make-task \"$BARN_VAR_A\"' }\n")
	code, _, stderr := barn(t, "new", "later", "--var", "a=1", "--var", "b=x=y; z", "--var", "a=2", "--var", "c=")
	if code != 0 {
		t.Fatal(code, stderr)
	}
	call := runner.Calls[0]
	if call.Argv[2] != `make-task "$BARN_VAR_A"` || *call.Env["BARN_VAR_A"] != "2" || call.Env["BARN_VAR_B"] != nil || call.Env["BARN_VAR_C"] != nil {
		t.Errorf("argv %q, env %v", call.Argv, call.Env)
	}
	event, err := model.LoadsDict(*call.Stdin)
	if err != nil {
		t.Fatal(err)
	}
	if got := model.Dumps(event.Get("vars")); got != `{"a": "2", "b": "x=y; z", "c": ""}` {
		t.Errorf("vars %s", got)
	}
}

func TestABadVarIsAUsageError(t *testing.T) {
	tasksBarn(t, nil, "")
	for _, v := range []string{"novalue", "Key=1", "a-b=1", "=1", "a.b=1"} {
		code, _, stderr := barn(t, "start", "x", "--var", v)
		if code != 2 || !strings.Contains(stderr, "barn start: error: argument --var: invalid value: '"+v+"'") {
			t.Errorf("%s: %d %s", v, code, stderr)
		}
	}
	for _, command := range []string{"list", "show", "rm", "attach"} {
		if code, _, _ := barn(t, command, "x", "--var", "a=1"); code != 2 {
			t.Errorf("%s took --var", command)
		}
	}
}

func TestNewStartCreatesAndStarts(t *testing.T) {
	b := varsBarn(t, filepath.Join(t.TempDir(), "out"))
	folder := t.TempDir()
	code, stdout, stderr := barn(t, "new", "fix-auth", "Fix it", "--start", "--account", "fake:other", "--work-dir", folder, "--json", "--", "--model", "x")
	if code != 0 || strings.Count(stdout, "\n") != 1 {
		t.Fatal(code, stdout, stderr)
	}
	data, err := model.LoadsDict(stdout)
	if err != nil {
		t.Fatal(err)
	}
	if dig(data, "task", "name") != "fix-auth" || dig(data, "task", "status") != "in_progress" || dig(data, "task", "account") != "fake:other" ||
		dig(data, "task", "session_id") != "f0001" || data.Len() != 2 {
		t.Fatalf("%s", model.Dumps(data))
	}
	got := []string{}
	for _, e := range emitted(t, b) {
		got = append(got, e.Kind)
	}
	if strings.Join(got, " ") != "task.created task.started" {
		t.Fatal(got)
	}
	task, err := b.Store.Find("fix-auth")
	if err != nil {
		t.Fatal(err)
	}
	if task.State.Folder != folder {
		t.Errorf("folder %s, want %s", task.State.Folder, folder)
	}
	if args := model.Dumps(fakeArgs(t, filepath.Dir(os.Getenv("BARN_FAKE_DIR")), "f0001")); args != `["--model", "x"]` {
		t.Errorf("args %q", args)
	}
}

func TestNewStartText(t *testing.T) {
	varsBarn(t, filepath.Join(t.TempDir(), "out"))
	code, stdout, stderr := barn(t, "new", "fix-auth", "--start", "--no-open")
	if code != 0 || stderr != "" {
		t.Fatal(code, stdout, stderr)
	}
	lines := lines(stdout)
	if len(lines) != 2 || lines[0] != "Created fix-auth." || !strings.HasPrefix(lines[1], "Started fix-auth on fake:work in ") {
		t.Fatalf("%q", stdout)
	}
}

// The start options and harness args need --start on barn new.
func TestNewStartOptionsNeedStart(t *testing.T) {
	tasksBarn(t, nil, "")
	for _, argv := range [][]string{{"--account", "fake:a"}, {"--work-dir", "/tmp"}, {"--no-open"}} {
		code, _, stderr := barn(t, append([]string{"new", "x"}, argv...)...)
		if code != 2 || !strings.Contains(stderr, "argument "+argv[0]+": not allowed without argument --start") {
			t.Errorf("%v: %d %s", argv, code, stderr)
		}
	}
	if code, _, stderr := barn(t, "new", "x", "--", "--model", "y"); code != 2 || !strings.HasPrefix(stderr, "usage: barn new ") ||
		!strings.HasSuffix(stderr, "\nbarn new: error: takes no args after --\n") {
		t.Errorf("%d %s", code, stderr)
	}
}

// Picks and vars apply to intake and start alike: one --var reaches both.
func TestNewStartVarsReachIntakeAndStart(t *testing.T) {
	runner := &run.ScriptedRunner{Script: map[string][]run.Completed{"sh": {{}}}}
	acct := t.TempDir()
	tasksBarn(t, runner, "default_account = \"fake:work\"\n[accounts.fake]\nwork = \""+acct+"\"\n"+
		"[vars]\nk = { description = \"k\" }\n[steps]\nlaunch = { shell = 'launch \"$BARN_VAR_K\"' }\n[events]\n\"task.created\" = [{ shell = 'created \"$BARN_VAR_K\"' }]\n")
	t.Setenv("BARN_FAKE_DIR", filepath.Join(acct, "fake"))
	code, _, stderr := barn(t, "new", "fix-auth", "--start", "--no-open", "--var", "k=v 1")
	if code != 0 {
		t.Fatal(stderr)
	}
	got := []string{}
	for _, c := range runner.Calls {
		got = append(got, c.Argv[len(c.Argv)-1]+" = "+*c.Env["BARN_VAR_K"])
	}
	if strings.Join(got, "|") != `created "$BARN_VAR_K" = v 1|launch "$BARN_VAR_K" = v 1` {
		t.Fatalf("%q", got)
	}
}

// A prompt intake writes TASK.md later, so there's nothing to start yet.
func TestNewStartWithARunningIntakeWarns(t *testing.T) {
	runner := &run.ScriptedRunner{Script: map[string][]run.Completed{"sh": {{}}}}
	tasksBarn(t, runner, "[steps]\nintake = { shell = \"make-task\" }\n")
	code, stdout, stderr := barn(t, "new", "later", "--start", "--json")
	if code != 0 || strings.TrimSpace(stdout) != `{"api_version": 1, "task": null, "intake": "running"}` ||
		!strings.Contains(stderr, "later isn't started: its intake is still running") {
		t.Fatalf("%d %q %q", code, stdout, stderr)
	}
}

// A --var that no recipe or config declares reaches no handler, so Barn warns and names a close declared key.
func TestAVarNothingDeclaresWarns(t *testing.T) {
	b := varsBarn(t, filepath.Join(t.TempDir(), "out"))
	write(t, filepath.Join(b.Config.RecipesDir, "guard", "recipe.toml"), "[vars]\nconfirm = { description = \"the profile to allow\" }\n")
	code, _, stderr := barn(t, "new", "fix-auth", "--var", "token=t", "--var", "confirm=c", "--var", "confrim=1", "--var", "zzz=2")
	want := "barn: warning: --var confrim reaches no handler: nothing declares it under [vars] (did you mean \"confirm\"?)\n" +
		"barn: warning: --var zzz reaches no handler: nothing declares it under [vars]\n"
	if code != 0 || stderr != want {
		t.Fatalf("%d %q", code, stderr)
	}
}

// barn config prints the config's [vars], and --json gives them under vars.
func TestConfigShowsItsVars(t *testing.T) {
	tasksBarn(t, nil, "[vars]\nticket = { description = \"the ticket\" }\n")
	code, out, _ := barn(t, "config")
	if code != 0 || !strings.Contains(out, "\nvars.ticket.description = \"the ticket\"\n") {
		t.Fatalf("%d %s", code, out)
	}
	code, data := runJSON(t, "config")
	if got := model.Dumps(dig(data, "config", "vars")); code != 0 || got != `{"ticket": {"description": "the ticket"}}` {
		t.Fatalf("%d %s", code, got)
	}
}
