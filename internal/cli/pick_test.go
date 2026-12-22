package cli

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/commands"
)

// fakeFzf puts an fzf on PATH, before anything else, that writes its args and its lines to a new file each time,
// then runs script, and makes Barn see a terminal. It returns what each run got.
func fakeFzf(t *testing.T, script string) func() []fzfRun {
	t.Helper()
	old := onTerminal
	onTerminal = func(io.Reader, io.Writer) bool { return true }
	t.Cleanup(func() { onTerminal = old })
	bin, seen := t.TempDir(), t.TempDir()
	text := fmt.Sprintf("#!/bin/sh\nn=$(ls '%[1]s' | grep -c lines)\nprintf '%%s\\n' \"$@\" >'%[1]s/args'$n\nprintf '%%s\\n' \"$BARN_PICK_BIN\" \"$BARN_PICK_CONFIG\" \"$SHELL\" >'%[1]s/env'$n\ncat >'%[1]s/lines'$n\n"+
		"lines='%[1]s/lines'$n\n%[2]s\n", seen, script)
	if err := os.WriteFile(filepath.Join(bin, "fzf"), []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+"/usr/bin:/bin")
	return func() []fzfRun {
		var runs []fzfRun
		for n := 0; ; n++ {
			args, err := os.ReadFile(filepath.Join(seen, fmt.Sprint("args", n)))
			if err != nil {
				return runs
			}
			lines, err := os.ReadFile(filepath.Join(seen, fmt.Sprint("lines", n)))
			if err != nil {
				t.Fatal(err)
			}
			env, err := os.ReadFile(filepath.Join(seen, fmt.Sprint("env", n)))
			if err != nil {
				t.Fatal(err)
			}
			runs = append(runs, fzfRun{strings.Split(strings.TrimSuffix(string(args), "\n"), "\n"), string(lines), string(env)})
		}
	}
}

type fzfRun struct {
	args  []string
	lines string
	env   string // BARN_PICK_BIN, BARN_PICK_CONFIG and SHELL, a line each
}

// arg is the value of fzf's option name.
func (r fzfRun) arg(t *testing.T, name string) string {
	t.Helper()
	for _, a := range r.args {
		if v, ok := strings.CutPrefix(a, name+"="); ok {
			return v
		}
	}
	t.Fatalf("no %s in %q", name, r.args)
	return ""
}

const (
	first  = `head -n 1 "$lines"`
	last   = `tail -n 1 "$lines"`
	cancel = `exit 130`
)

// ran replaces command and returns the args it gets; nil until it runs.
func ran(t *testing.T, command string) func() *commands.Args {
	var got *commands.Args
	replace(t, command, func(a *commands.Args) (int, error) { got = a; return 0, nil })
	return func() *commands.Args { return got }
}

// Each picker offers what a tab does, and the command gets the choice as if it was typed.
func TestPick(t *testing.T) {
	completeWorld(t)
	for _, c := range []struct {
		argv   []string
		task   string
		prompt string
	}{
		{[]string{"show"}, "ship", "barn show> "},
		{[]string{"cd"}, "ship", "barn cd> "},
		{[]string{"attach"}, "fix", "barn attach> "},
		{[]string{"rm", "-f"}, "ship", "barn rm> "},
		{[]string{"start", "--no-open", "--var", "a=b"}, "write", "barn start> "},
		{[]string{"finish"}, "fix", "barn finish> "},
		{[]string{"reopen"}, "ship", "barn reopen> "},
		{[]string{"reset"}, "fix", "barn reset> "},
	} {
		t.Run(c.argv[0], func(t *testing.T) {
			runs, got := fakeFzf(t, last), ran(t, c.argv[0])
			offered, _ := tab(t, append(slices.Clone(c.argv), "")...)
			if code, out, errOut := call(c.argv...); code != 0 || out != "" || errOut != "" {
				t.Fatalf("got %d %q %q", code, out, errOut)
			}
			if got() == nil || got().Task != c.task {
				t.Fatalf("got %+v", got())
			}
			if r := runs(); len(r) != 1 || r[0].lines != strings.Join(offered, "\n")+"\n" || r[0].arg(t, "--prompt") != c.prompt {
				t.Errorf("fzf got %q, a tab offers %q", r, offered)
			}
			switch a := got(); c.argv[0] {
			case "start":
				if !a.NoOpen || a.Vars.Get("a") != "b" || a.Vars.Len() != 1 {
					t.Errorf("options %+v", a)
				}
			case "rm":
				if !a.Force {
					t.Error("no --force")
				}
			}
		})
	}
}

func TestPickARecipe(t *testing.T) {
	completeWorld(t)
	runs, got := fakeFzf(t, `sed -n 2p "$lines"`), ran(t, "recipe")
	if code, _, errOut := call("recipe", "show"); code != 0 || got() == nil || got().Name != "quick" || got().Action != "show" {
		t.Fatalf("got %d %q %+v", code, errOut, got())
	}
	r := runs()[0]
	if r.lines != "bad\t\nquick\tSmall fixes: fast\nalice/daily\t\n" || r.arg(t, "--prompt") != "barn recipe show> " || r.arg(t, "--preview") != "" {
		t.Errorf("fzf got %q", r)
	}
}

func TestPickForSwitch(t *testing.T) {
	completeWorld(t)
	const accounts = "claude-code:work\t/a/work (default)\nfake:demo\t/a/demo\n"
	for _, c := range []struct {
		argv    []string
		prompts []string
		model   string
	}{
		{[]string{"switch"}, []string{"barn switch> ", "barn switch fix> "}, ""},
		{[]string{"switch", "--no-open"}, []string{"barn switch> ", "barn switch fix> "}, ""},
		{[]string{"switch", "fix"}, []string{"barn switch fix> "}, ""},
		{[]string{"switch", "fix", "--no-open", "--", "--model", "x"}, []string{"barn switch fix> "}, "x"},
	} {
		runs, got := fakeFzf(t, last), ran(t, "switch")
		code, _, errOut := call(c.argv...)
		if code != 0 || got() == nil || got().Task != "fix" || got().Account != "fake:demo" {
			t.Fatalf("%q: got %d %q %+v", c.argv, code, errOut, got())
		}
		if c.model != "" && !slices.Equal(got().HarnessArgs, []string{"--model", c.model}) {
			t.Errorf("%q: args %q", c.argv, got().HarnessArgs)
		}
		r := runs()
		var prompts []string
		for _, x := range r {
			prompts = append(prompts, x.arg(t, "--prompt"))
		}
		if !slices.Equal(prompts, c.prompts) || r[len(r)-1].lines != accounts || r[len(r)-1].arg(t, "--preview") != "" {
			t.Errorf("%q: fzf got %q", c.argv, r)
		}
	}
}

// Escape, Ctrl-C and enter on no match all leave without a word; so does leaving the second of two pickers.
func TestPickCancelled(t *testing.T) {
	completeWorld(t)
	for _, script := range []string{cancel, "exit 1", `[ $n = 0 ] && ` + first + ` || exit 130`} {
		fakeFzf(t, script)
		got := ran(t, "switch")
		if code, out, errOut := call("switch"); code != 130 || out != "" || errOut != "" || got() != nil {
			t.Errorf("%s: got %d %q %q %+v", script, code, out, errOut, got())
		}
	}
}

func TestNothingToPick(t *testing.T) {
	dir := completeWorld(t)
	empty := filepath.Join(dir, "none", "empty.toml")
	writeFile(t, empty, fmt.Sprintf("tasks_dir = %q\n", filepath.Join(dir, "none", "Tasks")))
	runs := fakeFzf(t, first)
	for command, want := range map[string]string{
		"show": "No tasks.", "cd": "No tasks.", "attach": "No tasks in progress.", "rm": "No tasks to do or done.",
		"start": "No tasks to do.", "switch": "No tasks in progress.", "finish": "No tasks in progress.",
		"reset": "No tasks in progress.", "reopen": "No tasks done.", "recipe show": "No recipes.",
		"switch fix": "No accounts.",
	} {
		argv := append([]string{"--config", empty}, strings.Fields(command)...)
		if code, out, errOut := call(argv...); code != 1 || out != "" || errOut != want+"\n" {
			t.Errorf("%s: got %d %q %q", command, code, out, errOut)
		}
	}
	if len(runs()) != 0 {
		t.Error("opened fzf")
	}
}

// A config that can't be read is the command's error, not an empty list.
func TestPickWithABrokenConfig(t *testing.T) {
	dir := completeWorld(t)
	broken := filepath.Join(dir, "broken.toml")
	writeFile(t, broken, "tasks_dir = [\n")
	t.Setenv("BARN_CONFIG", broken)
	runs := fakeFzf(t, first)
	_, _, want := call("finish", "x")
	if code, out, errOut := call("finish"); code != 1 || out != "" || errOut != want || !strings.HasPrefix(errOut, "barn: E005 ") {
		t.Errorf("got %d %q %q, want %q", code, out, errOut, want)
	}
	if len(runs()) != 0 {
		t.Error("opened fzf")
	}
}

// A single value is still asked for, whatever the user's own fzf options say.
func TestPickNeverPicksAlone(t *testing.T) {
	completeWorld(t)
	runs := fakeFzf(t, cancel)
	if code, _, _ := call("finish"); code != 130 {
		t.Fatalf("got %d", code)
	}
	r := runs()
	if len(r) != 1 || r[0].lines != "fix\tin progress\n" {
		t.Fatalf("fzf got %q", r)
	}
	for _, o := range []string{"--no-select-1", "--no-exit-0", "--no-multi"} {
		if !contains(r[0].args, o) {
			t.Errorf("no %s in %q", o, r[0].args)
		}
	}
}

func TestPickPreview(t *testing.T) {
	dir := completeWorld(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ran(t, "show")
	odd := filepath.Join(dir, "it's $mine {}{1}{q}.toml")
	text, err := os.ReadFile(os.Getenv("BARN_CONFIG"))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, odd, string(text))
	for _, c := range []struct {
		argv   []string
		config string
		want   string
	}{
		{[]string{"show"}, "", `"$BARN_PICK_BIN" show {1}`},
		{[]string{"--config", odd, "show"}, odd, `"$BARN_PICK_BIN" --config="$BARN_PICK_CONFIG" show {1}`},
		{[]string{"show", "--config=" + odd}, odd, `"$BARN_PICK_BIN" --config="$BARN_PICK_CONFIG" show {1}`},
	} {
		runs := fakeFzf(t, first)
		if code, _, errOut := call(c.argv...); code != 0 {
			t.Fatalf("%q: got %d %q", c.argv, code, errOut)
		}
		r := runs()[0]
		if got := r.arg(t, "--preview"); got != c.want {
			t.Errorf("%q: got %s, want %s", c.argv, got, c.want)
		}
		if want := self + "\n" + c.config + "\n/bin/sh\n"; r.env != want {
			t.Errorf("%q: env %q, want %q", c.argv, r.env, want)
		}
	}
}

// Where Barn can't ask, or asking wouldn't make the command right, the usage error is the one it always was.
func TestNoPickerKeepsTheUsageError(t *testing.T) {
	completeWorld(t)
	type usage struct {
		code        int
		out, errOut string
	}
	usageOf := func(argv ...string) usage {
		code, out, errOut := call(argv...)
		return usage{code, out, errOut}
	}
	pickable := [][]string{{"show"}, {"cd"}, {"attach"}, {"rm"}, {"start"}, {"switch"}, {"switch", "fix"}, {"finish"},
		{"reopen"}, {"reset"}, {"recipe", "show"}}
	others := [][]string{{"new"}, {"recipe"}, {"recipe", "nope"}, {"completion"}, {"show", "--nope"}, {"show", "--", "x"},
		{"finish", "--force=1"}, {"show", "--config"}}
	want := map[string]usage{}
	for _, argv := range append(slices.Clone(pickable), others...) {
		u := usageOf(argv...)
		if u.code != 2 || u.out != "" || !strings.HasPrefix(u.errOut, "usage: barn ") {
			t.Errorf("%q: got %+v", argv, u)
		}
		want[strings.Join(argv, " ")] = u
	}
	if e := want["switch"].errOut; !strings.HasSuffix(e, "\nbarn switch: error: the following arguments are required: task, account\n") {
		t.Errorf("got %q", e)
	}
	same := func(why string, argvs [][]string, extra ...string) {
		t.Helper()
		for _, argv := range argvs {
			if got := usageOf(append(slices.Clone(argv), extra...)...); got != want[strings.Join(argv, " ")] {
				t.Errorf("%s: %q: got %+v", why, argv, got)
			}
		}
	}

	runs := fakeFzf(t, first)
	same("json", pickable, "--json")
	same("another mistake", others)
	terminal := onTerminal
	onTerminal = func(io.Reader, io.Writer) bool { return false }
	same("no terminal", pickable)
	onTerminal = terminal
	if len(runs()) != 0 {
		t.Error("opened fzf")
	}

	fakeFzf(t, "exit 2")
	same("fzf failed", pickable)
	fakeFzf(t, "echo nonsense")
	same("fzf answered something else", pickable)
	t.Setenv("PATH", "/usr/bin:/bin")
	if _, err := os.Stat("/usr/bin/fzf"); err != nil {
		same("no fzf", pickable)
	}
}

// An fzf that can't start says why, then the usage error follows.
func TestPickWithABrokenFzf(t *testing.T) {
	completeWorld(t)
	_, _, usage := call("show")
	fakeFzf(t, first)
	fzf, err := exec.LookPath("fzf")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fzf, []byte("#!/no/such/interpreter\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := call("show")
	if why, ok := strings.CutSuffix(errOut, usage); code != 2 || out != "" || !ok || !strings.HasPrefix(why, "barn: warning: fzf: ") {
		t.Errorf("got %d %q %q", code, out, errOut)
	}
}

func TestDevNullIsNoTerminal(t *testing.T) {
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	if onTerminal(null, null) || onTerminal(strings.NewReader(""), io.Discard) {
		t.Error("took it for a terminal")
	}
}

// Neither while fzf runs nor after it.
func TestPickMakesNoFiles(t *testing.T) {
	completeWorld(t)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	for script, want := range map[string]int{first: 0, cancel: 130, "exit 2": 2} {
		fakeFzf(t, `[ -z "$(ls -A "$TMPDIR")" ] || exit 1`+"\n"+script)
		ran(t, "show")
		if code, _, errOut := call("show"); code != want {
			t.Errorf("%s: got %d %q", script, code, errOut)
		}
	}
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}
