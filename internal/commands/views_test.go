package commands_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/commands"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

const focusView = "description = \"What's next\"\nshell = \"./focus.sh\"\n"

// viewBarn is statusBarn's barn with extra in its config and the view focus, whose view.toml is text, in the views
// folder next to the config. Each run of the view gets the next of replies. It returns the view's folder too.
func viewBarn(t *testing.T, extra, text string, replies ...run.Completed) (*app.Barn, *run.ScriptedRunner, string) {
	t.Helper()
	berlin(t)
	testutil.Isolated(t)
	tmp := t.TempDir()
	path := filepath.Join(tmp, "config.toml")
	write(t, path, `tasks_dir = "`+filepath.Join(tmp, "Tasks")+`"`+"\n"+extra+"\n[accounts.fake]\nwork = \""+filepath.Join(tmp, "fw")+"\"\n")
	dir := filepath.Join(tmp, "views", "focus")
	write(t, filepath.Join(dir, "view.toml"), text)
	cfg, err := config.LoadConfig(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	runner := &run.ScriptedRunner{Script: map[string][]run.Completed{"/bin/sh -c": replies}}
	b := app.FromConfig(cfg, runner)
	commands.SetLoad(t, b)
	return b, runner, dir
}

// viewRuns are the runs of views: the runner's calls to sh.
func viewRuns(r *run.ScriptedRunner) []run.Call {
	var out []run.Call
	for _, c := range r.Calls {
		if len(c.Argv) > 0 && c.Argv[0] == "/bin/sh" {
			out = append(out, c)
		}
	}
	return out
}

// env is a run's environment as Barn set it, with "unset" for a variable it removes or leaves alone.
func env(c run.Call, name string) string {
	if v, ok := c.Env[name]; ok && v != nil {
		return *v
	}
	return "unset"
}

func TestStatusShowsTheDefaultView(t *testing.T) {
	_, runner, dir := viewBarn(t, `default_view = "focus"`, focusView,
		run.Completed{Stdout: "Next: fix-login\n"}, run.Completed{Stdout: "Next: fix-login"})
	for _, argv := range [][]string{{"status"}, {}} {
		if code, out, errOut := barn(t, argv...); code != 0 || out != "Next: fix-login\n" || errOut != "" {
			t.Errorf("%q: %d %q %q", argv, code, out, errOut)
		}
	}
	runs := viewRuns(runner)
	if len(runs) != 2 {
		t.Fatalf("%d runs", len(runs))
	}
	c := runs[0]
	if !slices.Equal(c.Argv, []string{"/bin/sh", "-c", "./focus.sh"}) || c.Cwd != dir || c.Timeout != 10*time.Second {
		t.Errorf("%q %s %s", c.Argv, c.Cwd, c.Timeout)
	}
	if env(c, "BARN_VIEW") != dir || env(c, "NO_COLOR") != "1" || env(c, "COLUMNS") != "unset" {
		t.Errorf("%s %s %s", env(c, "BARN_VIEW"), env(c, "NO_COLOR"), env(c, "COLUMNS"))
	}
}

func TestViewPicksAViewForOneRun(t *testing.T) {
	_, runner, _ := viewBarn(t, "", focusView, run.Completed{Stdout: "focus\n"})
	if code, out, _ := barn(t, "status"); code != 0 || !strings.Contains(out, "Accounts") || len(viewRuns(runner)) != 0 {
		t.Errorf("no default view: %d %q", code, out)
	}
	if code, out, errOut := barn(t, "status", "--view", "focus"); code != 0 || out != "focus\n" || errOut != "" {
		t.Errorf("%d %q %q", code, out, errOut)
	}
}

// A view reads one JSON object: every task as barn list --all --json gives it, with whether its session runs, and
// every account as barn accounts --json gives it.
func TestAViewReadsEveryTaskAndAccountOnStdin(t *testing.T) {
	b, runner, _ := viewBarn(t, `default_view = "focus"`, focusView, run.Completed{Stdout: "ok\n"})
	fillBoard(t, b)
	if code, _, errOut := barn(t, "status"); code != 0 {
		t.Fatal(errOut)
	}
	var input struct {
		APIVersion int              `json:"api_version"`
		At         string           `json:"generated_at"`
		Tasks      []map[string]any `json:"tasks"`
		Accounts   []map[string]any `json:"accounts"`
	}
	if err := json.Unmarshal([]byte(*viewRuns(runner)[0].Stdin), &input); err != nil {
		t.Fatal(err)
	}
	if input.APIVersion != 1 || input.At != model.IsoFormat(clock.Now()) {
		t.Errorf("%d %s", input.APIVersion, input.At)
	}
	var list, accounts struct {
		Tasks    []map[string]any `json:"tasks"`
		Accounts []map[string]any `json:"accounts"`
	}
	_, out, _ := barn(t, "list", "--all", "--json")
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		t.Fatal(err)
	}
	_, out, _ = barn(t, "accounts", "--json")
	if err := json.Unmarshal([]byte(out), &accounts); err != nil {
		t.Fatal(err)
	}
	running := map[string]any{}
	for _, task := range input.Tasks {
		running[task["name"].(string)] = task["running"]
		delete(task, "running")
	}
	if !reflect.DeepEqual(input.Tasks, list.Tasks) || !reflect.DeepEqual(input.Accounts, accounts.Accounts) {
		t.Errorf("tasks %v\nwant %v\naccounts %v\nwant %v", input.Tasks, list.Tasks, input.Accounts, accounts.Accounts)
	}
	if !reflect.DeepEqual(running, map[string]any{"running": true, "next": nil, "shipped": nil}) {
		t.Errorf("%v", running)
	}
}

func TestAViewGetsItsFolderAndInputs(t *testing.T) {
	_, runner, dir := viewBarn(t, "[view.focus]\nowner = \"sam\"", "shell = 'echo \"$BARN_INPUT_OWNER\"'\n[inputs]\n"+
		"owner = { description = \"whose tasks\" }\nteam = { description = \"which team\", default = \"core\" }\n",
		run.Completed{Stdout: "sam\n"})
	if code, _, errOut := barn(t, "status", "--view", "focus"); code != 0 {
		t.Fatal(errOut)
	}
	c := viewRuns(runner)[0]
	if env(c, "BARN_VIEW") != dir || env(c, "BARN_INPUT_OWNER") != "sam" || env(c, "BARN_INPUT_TEAM") != "core" {
		t.Errorf("%v", c.Env)
	}
}

// On a terminal a view gets its width, may print in color, and its output goes out as it is.
func TestAViewOnATerminal(t *testing.T) {
	_, runner, _ := viewBarn(t, `default_view = "focus"`, focusView, run.Completed{Stdout: "\x1b[1mbold\x1b[0m\n"})
	var out, styled bytes.Buffer
	code, err := commands.Status(&commands.Args{Command: "status", Stdout: &out, Styled: &styled, Width: 100})
	if code != 0 || err != nil || out.String() != "" || styled.String() != "\x1b[1mbold\x1b[0m\n" {
		t.Errorf("%d %v %q %q", code, err, out.String(), styled.String())
	}
	if c := viewRuns(runner)[0]; env(c, "COLUMNS") != "100" || env(c, "NO_COLOR") != "unset" {
		t.Errorf("%s %s", env(c, "COLUMNS"), env(c, "NO_COLOR"))
	}
}

// A view that fails or takes too long leaves Barn's board on the screen, with why.
func TestAFailingViewFallsBackToTheBoard(t *testing.T) {
	b, _, _ := viewBarn(t, "", focusView,
		run.Completed{Returncode: 1, Stderr: "jq: error\nboom\n"},
		run.Completed{Returncode: 124, Stderr: "timed out after 10s"},
		run.Completed{Returncode: 2})
	fillBoard(t, b)
	_, board, _ := barn(t, "status")
	for _, why := range []string{"exit 1: boom", "timed out after 10s", "exit 2"} {
		code, out, errOut := barn(t, "status", "--view", "focus")
		if code != 0 || out != board || errOut != "barn: warning: view focus failed: "+why+"\n" {
			t.Errorf("%d %q %q", code, out, errOut)
		}
	}
}

func TestAViewThatCantRunIsAnError(t *testing.T) {
	viewBarn(t, `default_view = "nope"`, "shell = 'echo \"$BARN_INPUT_OWNER\"'\n[inputs]\nowner = { description = \"whose tasks\" }\n")
	for _, c := range []struct {
		argv []string
		want string
	}{
		{[]string{"status"}, `unknown view "nope" in default_view`},
		{[]string{}, `unknown view "nope" in default_view`},
		{[]string{"status", "--view", "fcus"}, `unknown view "fcus" (did you mean "focus"?) in --view`},
		{[]string{"status", "--view", "focus"}, `view focus needs input "owner" (whose tasks)`},
	} {
		if code, out, errOut := barn(t, c.argv...); code != 1 || out != "" || !strings.Contains(errOut, "E005") || !strings.Contains(errOut, c.want) {
			t.Errorf("%q: %d %q %q", c.argv, code, out, errOut)
		}
	}
}

// --json is Barn's board as data, so it runs no view and doesn't go with the options that only change the text.
func TestJSONIsTheBoardWithoutAView(t *testing.T) {
	_, runner, _ := viewBarn(t, `default_view = "focus"`, focusView)
	if code, data := runJSON(t, "status"); code != 0 || data.Get("in_progress") == nil || len(viewRuns(runner)) != 0 {
		t.Errorf("%d %s", code, model.Dumps(data))
	}
	for _, option := range [][]string{{"--view", "focus"}, {"--live"}, {"--interval", "5s"}} {
		code, out, errOut := barn(t, append([]string{"status", "--json"}, option...)...)
		if code != 2 || out != "" || !strings.Contains(errOut, "barn status: error: argument "+option[0]+": not allowed with argument --json\n") {
			t.Errorf("%q: %d %q %q", option, code, out, errOut)
		}
	}
	if code, _, errOut := barn(t, "status", "--interval", "soon"); code != 2 || !strings.Contains(errOut, "argument --interval: not a duration") {
		t.Errorf("%d %q", code, errOut)
	}
}

func TestLiveRedrawsWhenWhatItShowsChanges(t *testing.T) {
	_, runner, _ := viewBarn(t, "", focusView, run.Completed{Stdout: "one\n"}, run.Completed{Stdout: "one\n"},
		run.Completed{Stdout: "two\n"}, run.Completed{Returncode: 1, Stderr: "boom"}, run.Completed{Returncode: 1, Stderr: "boom"})
	_, board, _ := barn(t, "status")
	waits := commands.SetLive(t, 5)
	code, out, errOut := barn(t, "status", "--view", "focus", "--live")
	if code != 130 || out != "one\n\ntwo\n\n"+board || errOut != "barn: warning: view focus failed: exit 1: boom\n" {
		t.Errorf("%d %q %q", code, out, errOut)
	}
	if len(viewRuns(runner)) != 5 || !slices.Equal(*waits, slices.Repeat([]time.Duration{30 * time.Second}, 5)) {
		t.Errorf("%d runs, waits %v", len(viewRuns(runner)), *waits)
	}
}

func TestLiveOnATerminalClearsTheScreenForEachChange(t *testing.T) {
	viewBarn(t, `default_view = "focus"`, focusView, run.Completed{Stdout: "one\n"}, run.Completed{Stdout: "one\n"}, run.Completed{Stdout: "two\n"})
	commands.SetLive(t, 3)
	var out bytes.Buffer
	code, err := commands.Status(&commands.Args{Command: "status", Live: true, Stdout: &out, Screen: &out, Width: 80})
	if clear := "\x1b[H\x1b[2J"; code != 130 || err != nil || out.String() != clear+"one\n"+clear+"two\n" {
		t.Errorf("%d %v %q", code, err, out.String())
	}
}

func TestLiveRedrawsAtTheViewsIntervalUnlessIntervalSaysOtherwise(t *testing.T) {
	for _, c := range []struct {
		text string
		argv []string
		want time.Duration
	}{
		{focusView, []string{"--live"}, 30 * time.Second},
		{focusView + "interval = \"10s\"\n", []string{"--live"}, 10 * time.Second},
		{focusView + "interval = \"10s\"\n", []string{"--interval", "2s"}, 2 * time.Second},
		{focusView + "interval = \"10s\"\n", []string{"--live", "--interval", "1m"}, time.Minute},
	} {
		t.Run(strings.Join(c.argv, " "), func(t *testing.T) {
			viewBarn(t, `default_view = "focus"`, c.text, run.Completed{Stdout: "one\n"})
			waits := commands.SetLive(t, 1)
			if code, out, _ := barn(t, append([]string{"status"}, c.argv...)...); code != 130 || out != "one\n" ||
				!slices.Equal(*waits, []time.Duration{c.want}) {
				t.Errorf("%d %q %v", code, out, *waits)
			}
		})
	}
}

func TestBarnsBoardGoesLiveToo(t *testing.T) {
	b, runner, _ := viewBarn(t, "", focusView)
	fillBoard(t, b)
	_, board, _ := barn(t, "status")
	waits := commands.SetLive(t, 2)
	code, out, _ := barn(t, "status", "--live")
	if code != 130 || out != board || len(viewRuns(runner)) != 0 || !slices.Equal(*waits, []time.Duration{30 * time.Second, 30 * time.Second}) {
		t.Errorf("%d %q %v", code, out, *waits)
	}
}

func TestDoctorChecksEachView(t *testing.T) {
	b := tasksBarn(t, &run.ScriptedRunner{Lenient: true}, "default_view = \"gone\"\n")
	views := filepath.Join(filepath.Dir(b.Config.Path), "views")
	write(t, filepath.Join(views, "focus", "view.toml"), "shell = \"./focus.sh\"\n")
	script(t, filepath.Join(views, "focus", "focus.sh"))
	write(t, filepath.Join(views, "lazy", "view.toml"), "shell = '\"$BARN_VIEW/lazy.sh\"'\n")
	write(t, filepath.Join(views, "lazy", "lazy.sh"), "#!/bin/sh\n")
	write(t, filepath.Join(views, "broken", "view.toml"), "shell = [\n")
	write(t, filepath.Join(views, "plan", "view.toml"), "shell = \"cat\"\n[inputs]\nowner = { description = \"whose tasks\" }\n")
	code, data := runJSON(t, "doctor")
	got := map[string]string{}
	for _, c := range data.Get("checks").([]any) {
		d := c.(*model.Dict)
		if name := d.Get("name").(string); strings.HasPrefix(name, "view ") {
			mark := "ok"
			if d.Get("ok") != true {
				mark = "FAIL"
			}
			got[name] = mark + " " + d.Get("detail").(string)
		}
	}
	cat := onPath(t, "cat")
	want := map[string]string{
		"view broken":      "FAIL config: bad TOML",
		"view focus":       "ok " + filepath.Join(views, "focus", "view.toml"),
		"view focus shell": "ok " + filepath.Join(views, "focus", "focus.sh"),
		"view lazy":        "ok " + filepath.Join(views, "lazy", "view.toml"),
		"view lazy shell":  "FAIL " + filepath.Join(views, "lazy", "lazy.sh") + " isn't executable (chmod +x)",
		"view plan":        "ok " + filepath.Join(views, "plan", "view.toml"),
		"view plan shell":  "ok " + cat,
		"view plan inputs": `FAIL config: view plan needs input "owner" (whose tasks): add  owner = "…"  under [view."plan"] in your config`,
		"view gone":        `FAIL config: unknown view "gone" in default_view: no folder ` + filepath.Join(views, "gone"),
	}
	for name, line := range want {
		if !strings.HasPrefix(got[name], line) {
			t.Errorf("%s: %q, want %q", name, got[name], line)
		}
	}
	if len(got) != len(want) || code != 1 {
		t.Errorf("%d %v", code, got)
	}
}

func TestCookbookViews(t *testing.T) {
	b := bookBarn(t, "default_view = \"community/board\"\n")
	src := upstream(t, "community", "quick")
	write(t, filepath.Join(src, "views", "board", "view.toml"), "shell = \"cat\"\n")
	commitAll(t, src, "a view")
	if out := barnOK(t, "cookbook", "add", src); !strings.HasSuffix(out, "\nIts views: board.\n") {
		t.Errorf("%q", out)
	}
	write(t, filepath.Join(src, "views", "board", "view.toml"), "shell = \"cat -n\"\n")
	write(t, filepath.Join(src, "views", "plan", "view.toml"), "shell = \"cat\"\n")
	commitAll(t, src, "second")
	if out := barnOK(t, "cookbook", "update"); out != "community: updated, views changed: board, plan\n" {
		t.Errorf("%q", out)
	}
	write(t, filepath.Join(src, "recipes", "quick", "recipe.toml"), "description = \"changed\"\n")
	write(t, filepath.Join(src, "views", "board", "view.toml"), "shell = \"tac\"\n")
	commitAll(t, src, "third")
	if out := barnOK(t, "cookbook", "update"); out != "community: updated, recipes changed: quick; views changed: board\n" {
		t.Errorf("%q", out)
	}
	code, out, errOut := barn(t, "cookbook", "remove", "community")
	want := "barn: E018 cookbook community: in use: your config's default_view is community/board (-f removes it anyway)\n"
	if code != 1 || out != "" || errOut != want || !isDir(filepath.Join(b.Config.CookbooksDir, "community")) {
		t.Errorf("%d %q %q", code, out, errOut)
	}
}

func TestConfigListsViews(t *testing.T) {
	path, _ := configFile(t)
	dir := filepath.Dir(path)
	write(t, path, "default_view = \"alice/plan\"\n[view.\"alice/plan\"]\nowner = \"me\"\n")
	write(t, filepath.Join(dir, "cookbooks", "alice", "views", "plan", "view.toml"), "description = \"my plan\"\nshell = \"cat\"\n[inputs]\nowner = { description = \"who\" }\n")
	write(t, filepath.Join(dir, "views", "own", "view.toml"), "nope nope\n")
	code, out, _ := barn(t, "config")
	for _, line := range []string{
		`default_view = "alice/plan"`,
		`views_dir = "` + filepath.Join(dir, "views") + `"`,
		`view."alice/plan".owner = "me"`,
		"# view own: can't load it: config: bad TOML",
		"# view alice/plan: my plan\n",
	} {
		if code != 0 || !strings.Contains(out, line) {
			t.Errorf("no %q in %q", line, out)
		}
	}
	_, data := runJSON(t, "config")
	if got := model.Dumps(dig(data, "config", "view")); got != `{"alice/plan": {"owner": "me"}}` || dig(data, "config", "default_view") != "alice/plan" {
		t.Error(got)
	}
	if got := dig(data, "views", 1, "name"); got != "alice/plan" {
		t.Error(got)
	}
	write(t, path, "")
	if _, out, _ := barn(t, "config"); !strings.Contains(out, "# default_view is unset\n") {
		t.Errorf("%q", out)
	}
}

// onPath is the path of the program name on PATH.
func onPath(t *testing.T, name string) string {
	t.Helper()
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil && !info.IsDir() {
			return filepath.Join(dir, name)
		}
	}
	t.Fatalf("no %s on PATH", name)
	return ""
}
