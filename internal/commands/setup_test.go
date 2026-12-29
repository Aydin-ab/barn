package commands_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/Aydin-ab/barn/internal/accounts"
	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/commands"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

// configFile isolates the test and points BARN_CONFIG at tmp/cfg/config.toml, not written yet. It returns
// the path and the home folder.
func configFile(t *testing.T) (string, string) {
	t.Helper()
	home := testutil.Isolated(t)
	path := filepath.Join(t.TempDir(), "cfg", "config.toml")
	t.Setenv("BARN_CONFIG", path)
	return path, home
}

func noClaude(t *testing.T) {
	commands.SetWhich(t, func(string) string { return "" })
}

func entries(t *testing.T, dir string) []string {
	t.Helper()
	found, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range found {
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out
}

func loadConfig(t *testing.T, path string) *config.Config {
	t.Helper()
	cfg, err := config.LoadConfig(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestInitWritesAStarterConfigAndTheTasksFolder(t *testing.T) {
	path, home := configFile(t)
	noClaude(t)
	code, out, _ := barn(t, "init", "--json")
	want := model.Dumps(model.NewDict("api_version", 1, "config", path, "tasks_dir", filepath.Join(home, "barn-tasks"),
		"wrote", []any{path})) + "\n"
	if code != 0 || out != want {
		t.Errorf("got %d %q", code, out)
	}
	text, _ := os.ReadFile(path)
	for _, part := range []string{`tasks_dir = "~/barn-tasks"`, "# [steps]", "# [events]", `# state_dir = "~/.local/state/barn"`, `# cache_dir = "~/.cache/barn"`} {
		if !strings.Contains(string(text), part) {
			t.Errorf("no %q in %q", part, text)
		}
	}
	if !strings.Contains(string(text), "# Steps replace Barn's defaults. A handler is a shell command or a built-in message or switch_to.\n") {
		t.Errorf("the [steps] comment names a handler Barn doesn't have: %q", text)
	}
	if loadConfig(t, path).Raw.Has("default_account") {
		t.Error("default_account is set")
	}
	if got := entries(t, filepath.Join(home, "barn-tasks")); len(got) != 0 {
		t.Errorf("barn-tasks: %v", got)
	}
	if got := entries(t, filepath.Dir(path)); !reflect.DeepEqual(got, []string{"config.toml"}) {
		t.Errorf("cfg: %v", got)
	}
}

func TestInitDetectsClaude(t *testing.T) {
	path, home := configFile(t)
	commands.SetWhich(t, func(name string) string {
		if name == "claude" {
			return "/usr/local/bin/claude"
		}
		return ""
	})
	if code, _, errOut := barn(t, "init"); code != 0 {
		t.Fatalf("got %d %q", code, errOut)
	}
	cfg := loadConfig(t, path)
	account, err := cfg.Account("claude-code:default")
	if cfg.DefaultOn != "claude-code:default" || err != nil || account.ConfigDir != filepath.Join(home, ".claude") {
		t.Errorf("got %q %+v %v", cfg.DefaultOn, account, err)
	}
}

// Init gives each harness on PATH a default account at its usual sign-in folder, and the first, in harness
// name order, is the default account.
func TestInitAddsAnAccountForEachHarnessOnThePath(t *testing.T) {
	folders := map[string]string{"claude-code": ".claude", "codex": ".codex", "grok": ".grok"}
	for _, c := range []struct {
		found     []string
		accounts  []string
		defaultOn string
	}{
		{nil, nil, ""},
		{[]string{"claude"}, []string{"claude-code"}, "claude-code:default"},
		{[]string{"codex", "grok"}, []string{"codex", "grok"}, "codex:default"},
		{[]string{"grok", "codex", "claude"}, []string{"claude-code", "codex", "grok"}, "claude-code:default"},
	} {
		t.Run(strings.Join(c.found, "+"), func(t *testing.T) {
			path, home := configFile(t)
			commands.SetWhich(t, func(name string) string {
				if slices.Contains(c.found, name) {
					return "/usr/local/bin/" + name
				}
				return ""
			})
			if code, _, errOut := barn(t, "init"); code != 0 {
				t.Fatalf("got %d %q", code, errOut)
			}
			cfg := loadConfig(t, path)
			if cfg.DefaultOn != c.defaultOn {
				t.Errorf("default_account %q, want %q", cfg.DefaultOn, c.defaultOn)
			}
			for harness, folder := range folders {
				account, err := cfg.Account(harness + ":default")
				if want := slices.Contains(c.accounts, harness); want != (err == nil) {
					t.Errorf("%s:default exists: %v, want %v", harness, err == nil, want)
				} else if want && account.ConfigDir != filepath.Join(home, folder) {
					t.Errorf("%s:default is at %q", harness, account.ConfigDir)
				}
			}
		})
	}
}

// With a config, init makes the tasks folder if it's missing, and only --force replaces it.
func TestInitKeepsAnExistingConfigUnlessForced(t *testing.T) {
	path, _ := configFile(t)
	noClaude(t)
	tasks := filepath.Join(t.TempDir(), "T")
	mine := "# mine\ntasks_dir = \"" + tasks + "\"\n"
	write(t, path, mine)
	write(t, filepath.Join(tasks, "a", "TASK.md"), "x")
	code, out, errOut := barn(t, "init")
	if want := "Kept " + path + " (--force replaces it).\n"; code != 0 || out != want || errOut != "" {
		t.Errorf("got %d %q %q", code, out, errOut)
	}
	if got := entries(t, tasks); !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("tasks: %v", got)
	}
	want := model.Dumps(model.NewDict("api_version", 1, "config", path, "tasks_dir", tasks, "wrote", []any{})) + "\n"
	if code, out, _ := barn(t, "init", "--json"); code != 0 || out != want {
		t.Errorf("--json: %d %q", code, out)
	}
	if text, _ := os.ReadFile(path); string(text) != mine {
		t.Errorf("overwritten: %q", text)
	}
	if code, _, _ := barn(t, "init", "--force"); code != 0 {
		t.Errorf("--force: %d", code)
	}
	if text, _ := os.ReadFile(path); strings.Contains(string(text), "# mine") {
		t.Errorf("--force kept the old config: %q", text)
	}
}

func TestInitKeepsExistingTasks(t *testing.T) {
	_, home := configFile(t)
	noClaude(t)
	task := filepath.Join(home, "Tasks", "a")
	if err := os.MkdirAll(task, 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := barn(t, "init"); code != 0 || !isDir(task) {
		t.Errorf("got %d", code)
	}
}

func TestConfigPath(t *testing.T) {
	path, _ := configFile(t)
	if code, out, _ := barn(t, "config", "--path"); code != 0 || strings.TrimSpace(out) != path {
		t.Errorf("got %d %q", code, out)
	}
	if code, data := runJSON(t, "config", "--path"); code != 0 || data.Get("path") != path {
		t.Errorf("got %d %s", code, model.Dumps(data))
	}
}

func TestConfigFlagOverridesThePath(t *testing.T) {
	testutil.Isolated(t)
	other := filepath.Join(t.TempDir(), "other.toml")
	if code, out, _ := barn(t, "config", "--path", "--config", other); code != 0 || strings.TrimSpace(out) != other {
		t.Errorf("got %d %q", code, out)
	}
}

func TestConfigEditRunsTheEditorThroughTheRunner(t *testing.T) {
	path, _ := configFile(t)
	write(t, path, "")
	runner := &run.ScriptedRunner{Script: map[string][]run.Completed{"my-editor": {{}}}}
	commands.SetLoad(t, app.FromConfig(loadConfig(t, path), runner))
	t.Setenv("EDITOR", "my-editor --wait")
	if code, _, errOut := barn(t, "config", "--edit"); code != 0 {
		t.Fatalf("got %d %q", code, errOut)
	}
	want := []run.Call{{Argv: []string{"my-editor", "--wait", path}, Env: map[string]*string{}, Exec: true}}
	if !reflect.DeepEqual(runner.Calls, want) {
		t.Errorf("got %+v", runner.Calls)
	}
}

func TestEditOpensTheTasksTaskMDInTheEditor(t *testing.T) {
	runner := &run.ScriptedRunner{Script: map[string][]run.Completed{"my-editor": {{}}}}
	b := tasksBarn(t, runner, "")
	task, err := b.Store.Create("fix-login", model.NewDict(), "# fix-login\n")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("EDITOR", "my-editor --wait")
	if code, _, errOut := barn(t, "edit", "fix-login"); code != 0 {
		t.Fatalf("got %d %q", code, errOut)
	}
	want := []run.Call{{Argv: []string{"my-editor", "--wait", filepath.Join(task.Path, "TASK.md")}, Env: map[string]*string{}, Exec: true}}
	if !reflect.DeepEqual(runner.Calls, want) {
		t.Errorf("got %+v", runner.Calls)
	}
}

// A $EDITOR that can't be split into a command is the user's to fix, so it's E020, not a Barn bug.
func TestAMalformedEditorIsE020(t *testing.T) {
	b := tasksBarn(t, &run.ScriptedRunner{Lenient: true}, "")
	if _, err := b.Store.Create("fix-login", model.NewDict(), "# fix-login\n"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EDITOR", `code --wait "`)
	for _, argv := range [][]string{{"edit", "fix-login"}, {"config", "--edit"}} {
		code, _, errOut := barn(t, argv...)
		if code != 1 || !strings.Contains(errOut, `E020 EDITOR = "code --wait \"" can't run: no closing quotation`) {
			t.Errorf("%v: got %d %q", argv, code, errOut)
		}
	}
}

// Under --json, barn edit prints the command it would run, with vi when $EDITOR is empty, and runs nothing.
func TestEditJSONPrintsTheCommandInsteadOfRunningIt(t *testing.T) {
	runner := &run.ScriptedRunner{Lenient: true}
	b := tasksBarn(t, runner, "")
	task, err := b.Store.Create("fix-login", model.NewDict(), "# fix-login\n")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("EDITOR", "")
	code, out, errOut := barn(t, "edit", "fix-login", "--json")
	if code != 0 {
		t.Fatalf("got %d %q", code, errOut)
	}
	data, err := model.LoadsDict(out)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := data.Get("edit"), []any{"vi", filepath.Join(task.Path, "TASK.md")}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if len(runner.Calls) != 0 {
		t.Errorf("ran %+v", runner.Calls)
	}
}

const fullConfig = `
tasks_dir = "~/T"
state_dir = "~/S"
cache_dir = "~/C"
default_account = "fake:a"
[accounts.fake]
a = "~/fa"
[steps]
setup_folder = { shell = "make-tree" }
write_task = { text = "do $BARN_TEXT", account = "fake:a", session = "new" }
[events]
"task.finished" = [{ shell = "log-it" }, { text = "tell me", session = "task" }]
[watch]
auto = false
`

func TestConfigPrintsTheEffectiveConfig(t *testing.T) {
	path, home := configFile(t)
	write(t, path, fullConfig)
	code, out, _ := barn(t, "config")
	if code != 0 {
		t.Fatalf("got %d", code)
	}
	for _, line := range []string{
		`tasks_dir = "~/T"`,
		`state_dir = "~/S"`,
		`cache_dir = "~/C"`,
		`default_account = "fake:a"`,
		`accounts.fake.a = "~/fa"`,
		`steps.setup_folder = { shell = "make-tree" }`,
		`steps.write_task = { text = "do $BARN_TEXT", account = "fake:a", session = "new" }`,
		`events."task.finished" = [{ shell = "log-it" }, { text = "tell me", session = "task" }]`,
		`watch.auto = false`,
	} {
		if !strings.Contains(out, line) {
			t.Errorf("no %q in %q", line, out)
		}
	}
	code, data := runJSON(t, "config")
	cfg := data.Get("config").(*model.Dict)
	if code != 0 || data.Get("path") != path {
		t.Errorf("got %d %s", code, model.Dumps(data))
	}
	for key, want := range map[string]string{
		"accounts":  model.Dumps(model.NewDict("fake", model.NewDict("a", filepath.Join(home, "fa")))),
		"watch":     `{"auto": false}`,
		"state_dir": model.Dumps(filepath.Join(home, "S")),
		"cache_dir": model.Dumps(filepath.Join(home, "C")),
	} {
		if got := model.Dumps(cfg.Get(key)); got != want {
			t.Errorf("%s: got %s, want %s", key, got, want)
		}
	}
	if got := model.Dumps(dig(cfg, "steps", "setup_folder")); got != `{"shell": "make-tree"}` {
		t.Errorf("steps.setup_folder: %s", got)
	}
}

func TestConfigPrintsPathsAsBarnUsesThem(t *testing.T) {
	path, _ := configFile(t)
	t.Setenv("BARN_TEST_DIR", "work")
	elsewhere := t.TempDir()
	write(t, path, fmt.Sprintf("tasks_dir = \"$HOME/${BARN_TEST_DIR}/Tasks\"\n"+
		"recipes_dir = \"%s/r\"\n[accounts.fake]\na = \"~/./fa/\"\n", elsewhere))
	code, out, errOut := barn(t, "config")
	if code != 0 {
		t.Fatalf("got %d %q", code, errOut)
	}
	for _, line := range []string{
		`tasks_dir = "~/work/Tasks"`,
		fmt.Sprintf(`recipes_dir = "%s/r"`, elsewhere),
		`accounts.fake.a = "~/fa"`,
	} {
		if !strings.Contains(out, line+"\n") {
			t.Errorf("no %q in\n%s", line, out)
		}
	}
}

func TestConfigWithAPythonHandlerIsE005(t *testing.T) {
	path, _ := configFile(t)
	write(t, path, "[events]\n\"*\" = [{ python = \"m:f\" }]\n")
	code, _, errOut := barn(t, "config")
	want := `bad handler {python = "m:f"}: python handlers were removed, so write a shell handler, such as { shell = "python3 -m m" }`
	if code != 1 || !strings.HasPrefix(errOut, "barn: E005") || !strings.Contains(errOut, want) {
		t.Errorf("got %d %q", code, errOut)
	}
}

func TestConfigWithBadTomlIsE005(t *testing.T) {
	path, _ := configFile(t)
	write(t, path, "x = = 1")
	code, _, errOut := barn(t, "config")
	if code != 1 || !strings.Contains(errOut, "E005") || !strings.Contains(errOut, path) {
		t.Errorf("got %d %q", code, errOut)
	}
}

func checksOf(t *testing.T, argv ...string) (int, map[string]*model.Dict, []*model.Dict) {
	t.Helper()
	code, data := runJSON(t, argv...)
	byName := map[string]*model.Dict{}
	var list []*model.Dict
	for _, c := range data.Get("checks").([]any) {
		d := c.(*model.Dict)
		byName[d.Get("name").(string)] = d
		list = append(list, d)
	}
	return code, byName, list
}

func ok(c *model.Dict) bool { return c != nil && c.Get("ok") == true }

func TestDoctorPassesOnAFreshInit(t *testing.T) {
	configFile(t)
	noClaude(t)
	barn(t, "init")
	code, out, _ := barn(t, "doctor")
	got := lines(out)
	if code != 0 || len(got) != 4 || !strings.HasPrefix(got[0], "ok   config") {
		t.Fatalf("got %d %q", code, out)
	}
	for _, line := range got {
		if !strings.HasPrefix(line, "ok ") {
			t.Errorf("not ok: %q", line)
		}
	}
	if !strings.HasPrefix(got[1], "ok   config not writable by others: ") || got[3] != "ok   tasks valid: 0 tasks, 0 warnings" {
		t.Errorf("got %q", out)
	}
}

func TestDoctorReportsBadHandlers(t *testing.T) {
	path, _ := configFile(t)
	dir := t.TempDir()
	tasks := filepath.Join(dir, "T")
	if err := os.MkdirAll(tasks, 0o755); err != nil {
		t.Fatal(err)
	}
	hook := filepath.Join(dir, "hook.sh")
	script(t, hook)
	write(t, path, fmt.Sprintf("tasks_dir = \"%s\"\n[steps]\nsetup_folder = { shell = \"%s --x\" }\ncheck_launch = { shell = \"no-such-cmd-xyz now\" }\n", tasks, hook)+
		"check_finish = { shell = \"sh -c true\" }\nwrite_task = { text = \"p\", session = \"new\" }\n")
	code, checks, _ := checksOf(t, "doctor")
	if code != 1 || !ok(checks["config"]) || !ok(checks["tasks_dir"]) {
		t.Errorf("got %d %v", code, checks)
	}
	if !ok(checks["step setup_folder"]) || !ok(checks["step check_finish"]) {
		t.Errorf("setup %v, finish %v", checks["step setup_folder"], checks["step check_finish"])
	}
	if ok(checks["step check_launch"]) || !strings.Contains(checks["step check_launch"].Get("detail").(string), "no-such-cmd-xyz") {
		t.Errorf("launch: %v", model.Dumps(checks["step check_launch"]))
	}
	if _, found := checks["step write_task"]; found || len(checks) != 7 {
		t.Errorf("%d checks", len(checks))
	}
}

func TestDoctorListsEachEventHandler(t *testing.T) {
	path, _ := configFile(t)
	write(t, path, "[events]\n\"*\" = [{ shell = \"true\" }, { shell = \"no_such_cmd_xyz --f\" }, { shell = \"/nope/x\" }]\n")
	_, _, list := checksOf(t, "doctor")
	var got []bool
	for _, c := range list {
		if c.Get("name") == "event *" {
			got = append(got, ok(c))
		}
	}
	if !reflect.DeepEqual(got, []bool{true, false, false}) {
		t.Errorf("got %v", got)
	}
}

func TestDoctorOnABadConfig(t *testing.T) {
	path, _ := configFile(t)
	write(t, path, "[steps]\nstart = 'x'\n")
	code, out, _ := barn(t, "doctor")
	if code != 1 || !strings.HasPrefix(out, `fail config: config: unknown step "start"`) {
		t.Errorf("got %d %q", code, out)
	}
}

func TestDoctorOnAMissingNamedConfig(t *testing.T) {
	path, _ := configFile(t)
	code, out, _ := barn(t, "doctor")
	if code != 1 || !strings.HasPrefix(out, "fail config: config: no such file (in "+path+")\n") {
		t.Errorf("got %d %q", code, out)
	}
}

func TestAMissingNamedConfigIsE005(t *testing.T) {
	path, _ := configFile(t)
	code, out, errOut := barn(t, "list")
	if code != 1 || out != "" || errOut != "barn: E005 config: no such file (in "+path+")\n" {
		t.Errorf("BARN_CONFIG: got %d %q %q", code, out, errOut)
	}
	other := filepath.Join(t.TempDir(), "other.toml")
	code, _, errOut = barn(t, "list", "--config", other)
	if code != 1 || errOut != "barn: E005 config: no such file (in "+other+")\n" {
		t.Errorf("--config: got %d %q", code, errOut)
	}
}

// An [accounts.<h>] table for a harness Barn doesn't have is a config problem doctor reports.
func TestDoctorOnAnUnknownAccountsHarness(t *testing.T) {
	path, _ := configFile(t)
	write(t, path, "[accounts.nope]\nx = \"~/nope\"\n")
	code, out, _ := barn(t, "doctor")
	if code != 1 || !strings.HasPrefix(out, `fail config: config: unknown harness "nope" in [accounts.nope]`) {
		t.Errorf("got %d %q", code, out)
	}
}

func TestDoctorChecksEachAccount(t *testing.T) {
	path, _ := configFile(t)
	dir := t.TempDir()
	write(t, path, fmt.Sprintf("tasks_dir = \"%s\"\n[accounts.fake]\nwork = \"%s\"\nout = \"%s\"\n[harness.fake]\nsigned_out = [\"out\"]\n",
		filepath.Join(dir, "T"), filepath.Join(dir, "a"), filepath.Join(dir, "b")))
	code, checks, _ := checksOf(t, "doctor")
	if code != 1 {
		t.Errorf("got %d", code)
	}
	for name, want := range map[string]string{
		"account fake:work": `{"name": "account fake:work", "ok": true, "detail": "fake"}`,
		"account fake:out":  `{"name": "account fake:out", "ok": false, "detail": "not signed in"}`,
	} {
		if got := model.Dumps(checks[name]); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

func TestDoctorAccountDetailIsVersionAndOrg(t *testing.T) {
	path, _ := configFile(t)
	yes := true
	commands.SetAccountView(t, func(b *app.Barn, account model.Account, refresh, withUsage bool) (accounts.AccountView, error) {
		if !refresh || withUsage {
			t.Errorf("refresh %v, with usage %v", refresh, withUsage)
		}
		return accounts.AccountView{Account: account, Probe: model.Probe{Installed: true, SignedIn: &yes, Version: "2.1.352", Detail: "Acme"}, ReadAt: clock.Now()}, nil
	})
	write(t, path, fmt.Sprintf("[accounts.claude-code]\nwork = \"%s\"\n", filepath.Join(t.TempDir(), "cc")))
	_, checks, _ := checksOf(t, "doctor")
	want := `{"name": "account claude-code:work", "ok": true, "detail": "2.1.352, Acme"}`
	if got := model.Dumps(checks["account claude-code:work"]); got != want {
		t.Errorf("got %s", got)
	}
}

func TestDoctorFailsOnAConfigOthersCanWrite(t *testing.T) {
	path, _ := configFile(t)
	write(t, path, "# mine\n")
	name := "config not writable by others"
	for _, mode := range []os.FileMode{0o664, 0o646} {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		code, checks, _ := checksOf(t, "doctor")
		c := checks[name]
		if code != 1 || ok(c) || !strings.Contains(c.Get("detail").(string), fmt.Sprintf("%04o", mode)) {
			t.Errorf("%04o: got %d %s", mode, code, model.Dumps(c))
		}
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, checks, _ := checksOf(t, "doctor"); !ok(checks[name]) {
		t.Errorf("0644: %s", model.Dumps(checks[name]))
	}
}

func TestDoctorChecksTheModeOfABadConfigToo(t *testing.T) {
	path, _ := configFile(t)
	write(t, path, "x = = 1")
	if err := os.Chmod(path, 0o666); err != nil {
		t.Fatal(err)
	}
	_, checks, _ := checksOf(t, "doctor")
	if ok(checks["config"]) || ok(checks["config not writable by others"]) {
		t.Errorf("got %v", checks)
	}
}

func TestDoctorPassesTheModeCheckOnAMissingConfig(t *testing.T) {
	configFile(t)
	_, checks, _ := checksOf(t, "doctor")
	c := checks["config not writable by others"]
	if !ok(c) || !strings.Contains(c.Get("detail").(string), "missing") {
		t.Errorf("got %s", model.Dumps(c))
	}
}

// writeTask writes a task folder with this frontmatter, and a sidecar with its status unless it's to do.
func writeTask(t *testing.T, root, status, name, frontmatter string) {
	t.Helper()
	write(t, filepath.Join(root, name, "TASK.md"), "---\n"+frontmatter+"---\n")
	if status != "todo" {
		write(t, filepath.Join(root, name, ".barn.json"), `{"schema_version": 1, "status": "`+status+`"}`)
	}
}

func TestDoctorCountsWarningsButPasses(t *testing.T) {
	path, _ := configFile(t)
	tasks := filepath.Join(t.TempDir(), "T")
	write(t, path, fmt.Sprintf("tasks_dir = \"%s\"\n", tasks))
	writeTask(t, tasks, "todo", "a", "type: other\ncreated: 2026-12-01\nworkdir: x\n")
	writeTask(t, tasks, "done", "b", "type: other\ncreated: 2026-12-01\n")
	code, out, errOut := barn(t, "doctor")
	got := lines(out)
	if code != 0 || got[len(got)-1] != "ok   tasks valid: 2 tasks, 1 warning" || !strings.Contains(errOut, "barn: warning: a: unknown key workdir (did you mean work_dir?)\n") {
		t.Errorf("got %d %q %q", code, out, errOut)
	}
}

// Each task's errors get a line of their own, done tasks' too.
func TestDoctorGivesEachTaskErrorALine(t *testing.T) {
	path, _ := configFile(t)
	tasks := filepath.Join(t.TempDir(), "T")
	write(t, path, fmt.Sprintf("tasks_dir = \"%s\"\n", tasks))
	writeTask(t, tasks, "todo", "a", "type: 3\nwork_dir: 3\n")
	writeTask(t, tasks, "todo", "b", "created: 2026-12-01\nworkdir: 1\nwork_dir: 5\n")
	writeTask(t, tasks, "done", "c", "work_dir: [x]\n")
	writeTask(t, tasks, "in_progress", "d", "type: other\nwork_dir: 7\n")
	code, _, list := checksOf(t, "doctor")
	var got []string
	for _, c := range list {
		if name := c.Get("name").(string); strings.HasPrefix(name, "task ") {
			got = append(got, fmt.Sprint(name, ": ", c.Get("ok"), ": ", c.Get("detail")))
		}
	}
	want := []string{"task a: false: work_dir 3 isn't a path", "task b: false: work_dir 5 isn't a path",
		"task c: false: work_dir ['x'] isn't a path", "task d: false: work_dir 7 isn't a path"}
	if code != 1 || !slices.Equal(got, want) {
		t.Errorf("got %d %q", code, got)
	}
}

func TestDoctorExpandsVarsAndTildeInTheFirstWord(t *testing.T) {
	home := testutil.Isolated(t)
	setup := filepath.Join(home, "bin", "setup.sh")
	script(t, setup)
	t.Setenv("HOOKS", filepath.Dir(setup))
	for _, command := range []string{"$HOME/bin/setup.sh --x", "${HOOKS}/setup.sh", "~/bin/setup.sh"} {
		if c := commands.ShellCheck("step setup_folder", command); !ok(c) {
			t.Errorf("%s: %s", command, model.Dumps(c))
		}
	}
	missing := commands.ShellCheck("step setup_folder", "$HOME/bin/nope.sh")
	if ok(missing) || !strings.Contains(missing.Get("detail").(string), filepath.Join(home, "bin", "nope.sh")) {
		t.Errorf("got %s", model.Dumps(missing))
	}
}

func TestDoctorPassesShellBuiltinsAssignmentsAndSyntax(t *testing.T) {
	noClaude(t)
	for _, command := range []string{
		"cd /nope-xyz && make",
		"export A=1",
		": nothing",
		". ./env.sh",
		"source ./env.sh",
		"if true; then x; fi",
		"for f in a b; do echo $f; done",
		"test -f x",
		"[ -f x ]",
		"exec no-such-cmd-xyz",
		"true",
		"false",
		"echo hi",
		"printf hi",
		"A=1 no-such-cmd-xyz",
		"no-such-cmd-xyz; true",
		"no-such-cmd-xyz | cat",
		"no-such-cmd-xyz && true",
		"no-such-cmd-xyz $(date)",
	} {
		if c := commands.ShellCheck("step check_finish", command); !ok(c) {
			t.Errorf("%s: %s", command, model.Dumps(c))
		}
	}
}

func TestDoctorStillFailsAPlainMissingCommand(t *testing.T) {
	noClaude(t)
	if c := commands.ShellCheck("step check_finish", "no-such-cmd-xyz --flag"); ok(c) {
		t.Errorf("got %s", model.Dumps(c))
	}
}

func TestShlexSplit(t *testing.T) {
	noClaude(t)
	c := commands.ShellCheck("step x", `"unclosed`)
	if ok(c) || c.Get("detail") != `can't parse '"unclosed': no closing quotation` {
		t.Errorf("got %s", model.Dumps(c))
	}
}

func TestConfigTextIsTOMLThatReadsBackTheSameValues(t *testing.T) {
	path, home := configFile(t)
	odd := filepath.Join(home, `say "hi" \ there`)
	write(t, path, fmt.Sprintf(`tasks_dir = %s
state_dir = %s
[accounts.fake]
"a.b" = %s
[harness.fake]
dir = "line one\nline two \"quoted\""
[steps]
setup_folder = { shell = "printf 'a\tb\n'" }
[events]
"odd.\"x\"" = [{ shell = "echo \"hi\"" }]
`, config.Repr(odd), config.Repr(odd+"S"), config.Repr(odd+"A")))
	code, out, errOut := barn(t, "config")
	if code != 0 {
		t.Fatalf("got %d %q", code, errOut)
	}
	var got map[string]any
	if _, err := toml.Decode(out, &got); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, c := range []struct {
		keys []string
		want any
	}{
		{[]string{"tasks_dir"}, `~/say "hi" \ there`},
		{[]string{"state_dir"}, `~/say "hi" \ thereS`},
		{[]string{"accounts", "fake", "a.b"}, `~/say "hi" \ thereA`},
		{[]string{"harness", "fake", "dir"}, "line one\nline two \"quoted\""},
		{[]string{"steps", "setup_folder", "shell"}, "printf 'a\tb\n'"},
	} {
		var v any = got
		for _, k := range c.keys {
			m, _ := v.(map[string]any)
			v = m[k]
		}
		if v != c.want {
			t.Errorf("%v: got %#v, want %#v\n%s", c.keys, v, c.want, out)
		}
	}
	handlers, _ := got["events"].(map[string]any)[`odd."x"`].([]any)
	if len(handlers) != 1 || handlers[0].(map[string]any)["shell"] != `echo "hi"` {
		t.Errorf("events: %#v\n%s", got["events"], out)
	}
}
