package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/commands"
	"github.com/Aydin-ab/barn/internal/lifecycle"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/testutil"
)

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// completeWorld is a config with two accounts and three recipes, one of them broken, and tasks in every status. It
// returns its folder.
func completeWorld(t *testing.T) string {
	t.Helper()
	testutil.Isolated(t)
	dir := t.TempDir()
	config := filepath.Join(dir, "config.toml")
	writeFile(t, config, fmt.Sprintf("tasks_dir = %q\nstate_dir = %q\ndefault_account = \"claude-code:work\"\n"+
		"[accounts.claude-code]\nwork = \"/a/work\"\n[accounts.fake]\ndemo = \"/a/demo\"\n",
		filepath.Join(dir, "Tasks"), filepath.Join(dir, "state")))
	for _, task := range []struct{ status, name string }{{"todo", "plan"}, {"todo", "write"}, {"in_progress", "fix"}, {"done", "ship"}} {
		writeFile(t, filepath.Join(dir, "Tasks", task.name, "TASK.md"), "---\ntype: coding\n---\n# x\n")
		if task.status != "todo" {
			writeFile(t, filepath.Join(dir, "Tasks", task.name, ".barn.json"), `{"schema_version": 1, "status": "`+task.status+`"}`)
		}
	}
	for _, intake := range []string{"empty", "two\nlines"} {
		writeFile(t, filepath.Join(dir, "Tasks", intake, ".barn.json"), `{"schema_version": 1, "status": "todo"}`)
	}
	writeFile(t, filepath.Join(dir, "recipes", "quick", "recipe.toml"), "description = \"Small fixes: fast\"\n")
	writeFile(t, filepath.Join(dir, "recipes", "bad", "recipe.toml"), "nope nope\n")
	writeFile(t, filepath.Join(dir, "cookbooks", "alice", "recipes", "daily", "recipe.toml"), "")
	writeFile(t, filepath.Join(dir, "views", "focus", "view.toml"), "description = \"What's next\"\nshell = \"cat\"\n")
	writeFile(t, filepath.Join(dir, "cookbooks", "alice", "views", "plan", "view.toml"), "shell = \"cat\"\n")
	t.Setenv("BARN_CONFIG", config)
	return dir
}

// tab runs barn __complete with words and returns its candidates, each "value\tdescription", and its directive.
func tab(t *testing.T, words ...string) ([]string, string) {
	t.Helper()
	code, out, errOut := call(append([]string{"__complete"}, words...)...)
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	last := lines[len(lines)-1]
	if code != 0 || errOut != "" || !strings.HasPrefix(last, ":") || !strings.HasSuffix(out, "\n") {
		t.Fatalf("%q: got %d %q %q", words, code, out, errOut)
	}
	for _, l := range lines[:len(lines)-1] {
		if strings.Count(l, "\t") != 1 {
			t.Fatalf("%q: line %q", words, l)
		}
	}
	return lines[:len(lines)-1], last
}

func tabValues(t *testing.T, words ...string) []string {
	t.Helper()
	found, _ := tab(t, words...)
	values := []string{}
	for _, l := range found {
		value, _, _ := strings.Cut(l, "\t")
		values = append(values, value)
	}
	return values
}

func TestCompleteValues(t *testing.T) {
	completeWorld(t)
	const todo, doing, done = "\tto do", "\tin progress", "\tdone"
	all := []string{"plan" + todo, "write" + todo, "fix" + doing, "ship" + done}
	doingTask := []string{"fix" + doing}
	accounts := []string{"claude-code:work\t/a/work (default)", "fake:demo\t/a/demo"}
	recipes := []string{"bad\t", "quick\tSmall fixes: fast", "alice/daily\t"}
	statuses := []string{"todo\t", "in_progress\t", "done\t"}
	common := []string{"-h\tshow this help message and exit", "--help\tshow this help message and exit", "--json\tprint JSON for scripts",
		"--config\tuse this config file instead of BARN_CONFIG or the default path"}
	newFlags := append(slices.Clone(common), "--set\tset a key in its TASK.md, such as repo=web (repeatable)", "--start\tstart the task once it is created",
		"--account\tthe account to start it on, such as claude-code:work, with --start", "--work-dir\tthe folder its session works in, with --start",
		"--no-open\tdon't open the session, with --start", "--recipe\tadd this recipe to the ones that match (repeatable)",
		"--no-recipe\tleave out this recipe and its includes (repeatable)")
	for _, c := range []struct {
		words []string
		want  []string
		more  string
	}{
		{[]string{"start", ""}, []string{"plan" + todo, "write" + todo}, ":0"},
		{[]string{"switch", ""}, doingTask, ":0"},
		{[]string{"finish", ""}, doingTask, ":0"},
		{[]string{"reset", ""}, doingTask, ":0"},
		{[]string{"attach", ""}, doingTask, ":0"},
		{[]string{"reopen", ""}, []string{"ship" + done}, ":0"},
		// remove deletes a folder with no TASK.md too.
		{[]string{"remove", ""}, []string{"empty" + todo, "plan" + todo, "write" + todo, "ship" + done}, ":0"},
		{[]string{"show", ""}, all, ":0"},
		{[]string{"cd", ""}, all, ":0"},
		{[]string{"doctor", ""}, all, ":0"},
		{[]string{"events", "--task", ""}, all, ":0"},
		{[]string{"start", "--no-open", ""}, []string{"plan" + todo, "write" + todo}, ":0"},
		{[]string{"show", "fix", ""}, common, ":0"},

		{[]string{"switch", "fix", ""}, accounts, ":0"},
		{[]string{"switch", "fix", "--no-open", ""}, accounts, ":0"},
		{[]string{"start", "plan", "--account", ""}, accounts, ":0"},
		{[]string{"new", "x", "--account=cl"}, []string{"--account=claude-code:work\t/a/work (default)", "--account=fake:demo\t/a/demo"}, ":0"},

		{[]string{"start", "--recipe", ""}, recipes, ":0"},
		{[]string{"status", "--view", ""}, []string{"focus\tWhat's next", "alice/plan\t"}, ":0"},
		{[]string{"finish", "fix", "--no-recipe", ""}, recipes, ":0"},
		{[]string{"recipe", ""}, []string{"list\tlists every recipe with its description", "show\tshows what a recipe would run", "new\tcreates a recipe"}, ":0"},
		{[]string{"recipe", "show", ""}, recipes, ":0"},
		{[]string{"recipe", "nope", ""}, nil, ":0"},

		{[]string{"list", "--status", ""}, statuses, ":0"},
		{[]string{"list", "--status", ""}, statuses, ":0"},
		{[]string{"list", "--status="}, []string{"--status=todo\t", "--status=in_progress\t", "--status=done\t"}, ":0"},
		{[]string{"completion", ""}, []string{"fish\tfor fish", "zsh\tfor zsh"}, ":0"},

		{[]string{"start", "--work-dir", ""}, nil, ":2"},
		{[]string{"start", "--work-dir=/t"}, nil, ":2"},
		{[]string{"new", "x", "--work-dir", ""}, nil, ":2"},
		{[]string{"--config", ""}, nil, ":1"},
		{[]string{"--config="}, nil, ":1"},
		{[]string{"show", "--config", ""}, nil, ":1"},

		{[]string{"new", ""}, newFlags, ":0"},
		{[]string{"config", ""}, append(slices.Clone(common), "--path\tprint the config file's path", "--edit\topen the config in $EDITOR"), ":0"},
		{[]string{"recipe", "new", ""}, append(slices.Clone(common), "--dir\tmake it in this folder, not your recipes folder"), ":0"},
		{[]string{"cookbook", "check", ""}, nil, ":2"},
		{[]string{"config", "p"}, nil, ":0"},
		{[]string{"completion", "bash", ""}, nil, ":0"},
		{[]string{"new", "x", ""}, newFlags, ":0"},
		{[]string{"events", "--tail", ""}, nil, ":0"},
		{[]string{"start", "--json="}, nil, ":0"},
		{[]string{"nope", ""}, nil, ":0"},
		{[]string{"events", "--t=x", ""}, nil, ":0"}, // ambiguous

		{[]string{"start", "plan", "--", ""}, nil, ":1"},
		{[]string{"start", "plan", "--", "--account", ""}, nil, ":1"},
		{[]string{"start", "plan", "--", "-"}, nil, ":1"},
		{[]string{"switch", "fix", "fake:demo", "--", ""}, nil, ":1"},
		{[]string{"reopen", "ship", "--", "a", ""}, nil, ":1"},
		{[]string{"--json", "new", "x", "--start", "--", ""}, nil, ":1"},
		{[]string{"new", "x", "--", ""}, nil, ":0"},
		{[]string{"new", "x", "--", "--start", ""}, nil, ":0"},
		{[]string{"show", "--", ""}, nil, ":0"},
		{[]string{"finish", "fix", "--", "-"}, nil, ":0"},
		{[]string{"list", "--status", "--", ""}, nil, ":0"},
		{[]string{"--", ""}, nil, ":0"},
	} {
		got, more := tab(t, c.words...)
		if !slices.Equal(got, c.want) || more != c.more {
			t.Errorf("%q: got %q %s, want %q %s", c.words, got, more, c.want, c.more)
		}
	}
}

func TestCompleteCommands(t *testing.T) {
	completeWorld(t)
	_, subs := buildParsers(nil)
	want := []string{}
	for _, p := range subs {
		for _, name := range append([]string{p.command()}, p.aliases...) {
			want = append(want, name+"\t"+p.help)
		}
	}
	if !contains(want, "remove\tdeletes a task") || contains(want, "ls\tlists to do and in progress; --all adds done") {
		t.Fatal(want)
	}
	for _, words := range [][]string{{}, {""}, {"--json", ""}, {"--config", "x.toml", ""}, {"--config=x", "s"}} {
		if got, more := tab(t, words...); !slices.Equal(got, want) || more != ":0" {
			t.Errorf("%q: got %q %s", words, got, more)
		}
	}
}

func TestCompleteOptions(t *testing.T) {
	completeWorld(t)
	for _, c := range []struct {
		words []string
		want  []string
	}{
		{[]string{"-"}, []string{"-h", "--help", "--version", "--json", "--config"}},
		{[]string{"--json", "--"}, []string{"-h", "--help", "--version", "--config"}},
		{[]string{"list", "--status", "done", "--"}, []string{"-h", "--help", "--json", "--config", "--all"}},
		{[]string{"--json", "list", "--status=done", "--config", "x", "--"}, []string{"-h", "--help", "--all"}},
		{[]string{"config", "--path", "-"}, []string{"-h", "--help", "--json", "--config", "--edit"}},
		{[]string{"remove", "x", "-"}, []string{"-h", "--help", "--json", "--config"}},
		{[]string{"start", "x", "--recipe", "r", "--no-recipe=s", "--account", "a:b", "--"},
			[]string{"-h", "--help", "--json", "--config", "--work-dir", "--no-open", "--recipe", "--no-recipe"}},
	} {
		if got := tabValues(t, c.words...); !slices.Equal(got, c.want) {
			t.Errorf("%q: got %q, want %q", c.words, got, c.want)
		}
	}
	if got, _ := tab(t, "events", "-"); !contains(got, "--follow\tthen print new events as they come, or only new ones with --tail 0") {
		t.Errorf("no help: %q", got)
	}
}

// --config on the line wins over BARN_CONFIG, as for every command. The last one given counts.
func TestCompleteReadsTheConfigOnTheLine(t *testing.T) {
	completeWorld(t)
	other := filepath.Join(t.TempDir(), "other.toml")
	writeFile(t, other, "[accounts.fake]\nelsewhere = \"/b\"\n")
	home := os.Getenv("HOME")
	writeFile(t, filepath.Join(home, "alt.toml"), "[accounts.fake]\nelsewhere = \"/b\"\n")
	t.Setenv("ALT_NAME", "alt")
	t.Setenv("NOT_SET", "")
	os.Unsetenv("NOT_SET")
	for _, words := range [][]string{
		{"--config", other, "start", "x", "--account", ""},
		{"--config=" + other, "start", "x", "--account", ""},
		{"--config", "~/alt.toml", "start", "x", "--account", ""},
		{"--config", "$HOME/alt.toml", "start", "x", "--account", ""},
		{"--config=${HOME}/${ALT_NAME}.toml", "start", "x", "--account", ""},
		{"start", "--config", "$HOME/$ALT_NAME$NOT_SET.toml", "x", "--account", ""},
		{"--config", "/nope", "start", "--config", other, "x", "--account", ""},
	} {
		if got := tabValues(t, words...); !slices.Equal(got, []string{"fake:elsewhere"}) {
			t.Errorf("%q: got %q", words, got)
		}
	}
}

// Commands, options and fixed values still complete with a broken or missing config, or no tasks folder.
func TestCompleteWithoutLiveValues(t *testing.T) {
	dir := completeWorld(t)
	broken := filepath.Join(dir, "broken.toml")
	writeFile(t, broken, "tasks_dir = [\n")
	noTasks := filepath.Join(dir, "no-tasks.toml")
	writeFile(t, noTasks, fmt.Sprintf("tasks_dir = %q\n", filepath.Join(dir, "nowhere")))
	for _, config := range []string{broken, filepath.Join(dir, "missing.toml"), noTasks} {
		t.Setenv("BARN_CONFIG", config)
		if got := tabValues(t, "show", ""); len(got) != 0 {
			t.Errorf("%s: tasks %q", config, got)
		}
		if got := tabValues(t, "start", "--account", ""); len(got) != 0 {
			t.Errorf("%s: accounts %q", config, got)
		}
		if got := tabValues(t, ""); !contains(got, "start") {
			t.Errorf("%s: commands %q", config, got)
		}
		if got := tabValues(t, "start", "-"); !contains(got, "--account") {
			t.Errorf("%s: options %q", config, got)
		}
		if got := tabValues(t, "list", "--status", ""); len(got) != 3 {
			t.Errorf("%s: statuses %q", config, got)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "nowhere")); err == nil {
		t.Error("completing made the tasks folder")
	}
}

// Completing every value leaves every file and folder as it was, and runs no command.
func TestCompleteChangesNothing(t *testing.T) {
	dir := completeWorld(t)
	for name := range Commands {
		replace(t, name, func(*commands.Args) (int, error) { t.Errorf("ran %s", name); return 0, nil })
	}
	tree := func() map[string]string {
		found := map[string]string{}
		if err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := os.Lstat(path)
			if err == nil {
				found[path] = fmt.Sprint(info.Mode(), info.Size(), info.ModTime())
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return found
	}
	before := tree()
	_, subs := buildParsers(nil)
	for _, p := range subs {
		words := []string{p.command()}
		for _, o := range p.opts {
			if o.value {
				tab(t, p.command(), o.flags[0], "")
			}
		}
		for range p.pos {
			tab(t, append(slices.Clone(words), "")...)
			words = append(words, "show")
		}
	}
	if after := tree(); !reflect.DeepEqual(before, after) {
		t.Errorf("before %v\nafter %v", before, after)
	}
}

// Every option and positional that takes a value says what a tab offers for it: its choices, a completer, or nothing,
// said outright. A new one fails here until it does.
func TestEveryValueHasACompletion(t *testing.T) {
	main, subs := buildParsers(nil)
	for _, p := range append([]*parser{main}, subs...) {
		for _, o := range p.opts {
			if o.value && len(o.choices) == 0 && o.complete == nil {
				t.Errorf("%s %s: no completion decided; set complete, to nothing for free text", p.prog, o.name())
			}
			if repeats := strings.Contains(o.help, "(repeatable)"); repeats != o.repeat {
				t.Errorf("%s %s: repeat is %v, and its help says %q", p.prog, o.name(), o.repeat, o.help)
			}
		}
		for _, ps := range p.pos {
			if len(ps.choices) == 0 && ps.complete == nil {
				t.Errorf("%s %s: no completion decided; set complete, to nothing for free text", p.prog, ps.name)
			}
		}
	}
}

// Each command that takes its task in some statuses only offers the tasks in those.
func TestTaskCompletionFollowsTheCommand(t *testing.T) {
	completeWorld(t)
	_, subs := buildParsers(nil)
	for command, statuses := range lifecycle.TaskStatuses {
		if find(subs, command) == nil {
			t.Errorf("no command %s", command)
		}
		found, _ := tab(t, command, "")
		offered := map[string]bool{}
		for _, l := range found {
			_, label, _ := strings.Cut(l, "\t")
			offered[label] = true
		}
		for _, s := range model.Statuses {
			if offered[s.Label()] != slices.Contains(statuses, s) {
				t.Errorf("%s: tasks %q for statuses %v", command, found, statuses)
			}
		}
	}
}

func TestCompleteIsHidden(t *testing.T) {
	testutil.Isolated(t)
	emptyTasks(t)
	_, help, _ := call("--help")
	_, _, unknown := call("nope")
	if strings.Contains(help+unknown, "__complete") {
		t.Errorf("%s%s", help, unknown)
	}
	if contains(tabValues(t, "__"), "__complete") {
		t.Error("completes itself")
	}
}

func TestCompletionPrintsAScript(t *testing.T) {
	testutil.Isolated(t)
	t.Setenv("BARN_CONFIG", "/nope/config.toml")
	for shell, first := range map[string]string{"fish": "# fish completion for barn", "zsh": "#compdef barn\n"} {
		code, out, errOut := call("completion", shell)
		if code != 0 || errOut != "" || !strings.HasPrefix(out, first) || !strings.Contains(out, " __complete ") {
			t.Errorf("%s: got %d %q %q", shell, code, out, errOut)
		}
		_, object, _ := call("completion", shell, "--json")
		if d := jsonOf(t, object); d.Get("shell") != shell || d.Get("script") != out {
			t.Errorf("%s: %s", shell, object)
		}
	}
	for want, argv := range map[string][]string{
		"barn completion: error: argument shell: invalid choice: 'bash' (choose from fish, zsh)\n": {"completion", "bash"},
		"barn completion: error: the following arguments are required: shell\n":                    {"completion"},
	} {
		if code, out, errOut := call(argv...); code != 2 || out != "" || !strings.HasSuffix(errOut, "\n"+want) {
			t.Errorf("%q: got %d %q %q", argv, code, out, errOut)
		}
	}
}

func TestCompleteSessionsOfTheTaskOnTheLine(t *testing.T) {
	dir := completeWorld(t)
	writeFile(t, filepath.Join(dir, "Tasks", "ship", ".barn.json"), `{"schema_version": 1, "status": "done", "sessions": [`+
		`{"harness": "claude-code", "account": "claude-code:work", "id": "46457969", "extra": {}, "started_at": "2026-12-20T09:00:00+00:00", "end_reason": "switched"},`+
		`{"harness": "fake", "account": "fake:demo", "id": "f0002", "extra": {}, "started_at": "2026-12-21T10:30:00+00:00", "end_reason": "stopped"}]}`)
	got, more := tab(t, "attach", "ship", "--session", "")
	want := []string{"46457969\t2026-12-20 09:00, claude-code:work, switched", "f0002\t2026-12-21 10:30, fake:demo, stopped"}
	if !slices.Equal(got, want) || more != ":0" {
		t.Fatalf("got %q %s", got, more)
	}
	if got, _ := tab(t, "attach", "--session", ""); len(got) != 0 {
		t.Fatalf("without a task: %q", got)
	}
}

// An option that goes with some actions only, such as cookbook's --force, isn't offered after another action.
func TestCompletionOffersAnOptionOnlyWithItsActions(t *testing.T) {
	completeWorld(t)
	for _, action := range []string{"add", "update"} {
		if got := tabValues(t, "cookbook", action, "-"); slices.Contains(got, "-f") || slices.Contains(got, "--force") {
			t.Errorf("cookbook %s offers %v", action, got)
		}
	}
	if got := tabValues(t, "cookbook", "remove", "-"); !slices.Contains(got, "--force") {
		t.Errorf("cookbook remove offers %v", got)
	}
}
