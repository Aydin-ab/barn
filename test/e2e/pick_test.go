package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fzf puts an fzf on PATH that keeps its args and runs script, with the lines to pick from on stdin.
func (w *world) fzf(script string) {
	w.t.Helper()
	text := "#!/bin/sh\nprintf '%s\\n' \"$@\" >'" + filepath.Join(w.root, "fzf-args") + "'\n" + script + "\n"
	if err := os.WriteFile(filepath.Join(w.stubs, "fzf"), []byte(text), 0o755); err != nil {
		w.t.Fatal(err)
	}
}

// onTerminal runs argv on a terminal and returns what it showed, typing keys once it shows wait.
func (w *world) onTerminal(wait, keys string, argv ...string) string {
	w.t.Helper()
	if _, err := exec.LookPath("zsh"); err != nil {
		w.t.Skip("needs zsh")
	}
	if _, err := exec.LookPath(argv[0]); err != nil {
		w.t.Skip("needs " + argv[0])
	}
	if exec.Command("zsh", "-f", "-c", "zmodload zsh/zpty").Run() != nil {
		w.t.Skip("needs zsh's zpty module")
	}
	script := filepath.Join(repo, "test", "e2e", "testdata", "pty.zsh")
	return strings.ReplaceAll(w.shell(append([]string{"zsh", "-f", script, wait, keys}, argv...)...), "\r\n", "\n")
}

// wrapper is the function for shell in the install page, by its first line, without the indent of the tab it
// sits in.
func wrapper(t *testing.T, start string) string {
	t.Helper()
	page, err := os.ReadFile(filepath.Join(repo, "docs", "pages", "install.md"))
	if err != nil {
		t.Fatal(err)
	}
	var body []string
	indent := ""
	for _, line := range strings.Split(string(page), "\n") {
		code := strings.TrimLeft(line, " ")
		switch {
		case body == nil && strings.HasPrefix(code, start):
			indent = line[:len(line)-len(code)]
			body = []string{code}
		case body != nil && line == indent+"```":
			return strings.Join(body, "\n") + "\n"
		case body != nil:
			body = append(body, strings.TrimPrefix(line, indent))
		}
	}
	t.Fatalf("no %q in install.md", start)
	return ""
}

func TestPickOnATerminal(t *testing.T) {
	w := tabWorld(t)
	ship := filepath.Join(w.tasks, "ship-release")

	w.fzf("head -n 1")
	if got := w.onTerminal("", "", "sh", "-c", `x=$(barn cd); echo "$? [$x]"`); got != "0 ["+ship+"]\n" {
		t.Errorf("captured: %q", got)
	}
	w.fzf("exit 130")
	if got := w.onTerminal("", "", "sh", "-c", `barn finish; echo "$?"`); got != "130\n" {
		t.Errorf("cancelled: %q", got)
	}
	w.fzf("head -n 1")
	if got := w.onTerminal("", "", "sh", "-c", `barn reopen; echo "$?"`); got != "No tasks done.\n1\n" {
		t.Errorf("nothing to pick: %q", got)
	}
	const usage = "barn cd: error: the following arguments are required: task\n2\n"
	for _, line := range []string{`barn cd --json; echo "$?"`, `barn cd </dev/null; echo "$?"`, `x=$(barn cd 2>&1); echo "$x"; echo 2`} {
		if got := w.onTerminal("", "", "sh", "-c", line); !strings.HasSuffix(got, usage) {
			t.Errorf("%s: %q", line, got)
		}
	}
	if code, out, errOut := w.run("cd"); code != 2 || out != "" || !strings.HasSuffix(errOut+"2\n", usage) {
		t.Errorf("no terminal: %d %q %q", code, out, errOut)
	}

	// Both of switch's arguments, and the switch itself.
	w.fzf("head -n 1")
	if got := w.onTerminal("", "", "sh", "-c", `barn switch --no-open; echo "$?"`); !strings.HasSuffix(got, "\n0\n") {
		t.Errorf("switch: %q", got)
	}
	if on := w.ok("show", "fix-login")["task"].(map[string]any)["account"]; on != "fake:second" {
		t.Errorf("switched to %v", on)
	}

	// Ctrl-C reaches everyone on the terminal, and fzf decides: one that carries on is waited for.
	w.fzf("trap '' INT; echo READY >&2; sleep 1; head -n 1")
	if got := w.onTerminal("READY", "\x03", "sh", "-c", `trap : INT; barn cd; echo "GOT $?"`); !strings.Contains(got, ship+"\nGOT 0\n") {
		t.Errorf("Ctrl-C: %q", got)
	}
}

// previewing is a fake fzf's script that runs the preview for its only line, as fzf does: {}, {1} and {q} are filled
// in everywhere, quoted, and $SHELL runs it.
const previewing = `lines=$(cat); name=${lines%%"	"*}
for a in "$@"; do case $a in --preview=*) preview=${a#--preview=} ;; esac; done
"$SHELL" -c "$(printf %s "$preview" | sed "s/{}/'$lines'/g; s/{1}/'$name'/g; s/{q}/''/g")" >"$SHOWN" 2>&1
printf '%s\n' "$lines"`

// hostileWorld has one task, whose folder's name is a command, and a config whose path holds fzf's placeholders.
func hostileWorld(t *testing.T) (w *world, config string) {
	w = tabWorld(t)
	tasks := filepath.Join(w.root, "Hostile")
	w.write(filepath.Join(tasks, "x;touch PWNED;", "TASK.md"), "# Harmless\n")
	config = filepath.Join(w.root, "it's {} {1} {q}", "barn.toml")
	w.write(config, fmt.Sprintf("tasks_dir = %q\n[accounts.fake]\nwork = %q\n", tasks, filepath.Join(w.root, "acct-work")))
	return w, config
}

func (w *world) nothingRan() {
	w.t.Helper()
	if err := filepath.WalkDir(w.root, func(path string, _ os.DirEntry, err error) error {
		if filepath.Base(path) == "PWNED" {
			w.t.Errorf("the preview ran a command: %s", path)
		}
		return err
	}); err != nil {
		w.t.Fatal(err)
	}
}

func TestPickPreview(t *testing.T) {
	w, config := hostileWorld(t)
	shown := filepath.Join(w.root, "shown")
	w.fzf(previewing)
	got := w.onTerminal("", "", "sh", "-c", `SHOWN=$1 BARN_CONFIG=/nope barn --config "$2" cd; echo "GOT $?"`, "sh", shown, config)
	if !strings.HasSuffix(got, "/x;touch PWNED;\nGOT 0\n") {
		t.Errorf("got %q", got)
	}
	_, want, _ := w.run("--config", config, "show", "x;touch PWNED;")
	if text := w.read(shown); text != want || !strings.Contains(text, "# Harmless") {
		t.Errorf("preview %q, want %q", text, want)
	}
	w.nothingRan()
}

// The real fzf takes Barn's options, and the user's own don't make it pick alone.
func TestPickWithRealFzf(t *testing.T) {
	if _, err := exec.LookPath("fzf"); err != nil {
		t.Skip("needs fzf")
	}
	w := tabWorld(t)
	fix := filepath.Join(w.tasks, "fix-login")
	const line = `export TERM=xterm FZF_DEFAULT_OPTS="--select-1 --exit-0 --multi --print-query --preview=false"; x=$(barn cd); echo "GOT $? [$x]"`
	const finish = `export TERM=xterm FZF_DEFAULT_OPTS="--select-1 --exit-0 --multi --print-query"; barn finish; echo "GOT $?"`
	// Ctrl-P goes up to the second task: what is typed filters a moment later, so enter could come first.
	for _, c := range []struct{ line, wait, keys, want string }{
		{line, "Status", "\x10\r", "GOT 0 [" + fix + "]"},
		{line, "Status", "\x03", "GOT 130 []"},
		{line, "Status", "\x1b", "GOT 130 []"},
		{finish, "Status", "\x1b", "GOT 130"}, // the only one in progress, and still asked for
	} {
		if got := w.onTerminal(c.wait, c.keys, "sh", "-c", c.line); !strings.Contains(got, c.want) {
			t.Errorf("%q: got %q, want %q", c.keys, got, c.want)
		}
	}
}

func TestRealFzfPreview(t *testing.T) {
	if _, err := exec.LookPath("fzf"); err != nil {
		t.Skip("needs fzf")
	}
	w, config := hostileWorld(t)
	got := w.onTerminal("# Harmless", "\x1b", "sh", "-c", `export TERM=xterm; barn --config "$1" cd; echo "GOT $?"`, "sh", config)
	if !strings.Contains(got, "GOT 130") {
		t.Errorf("got %q", got)
	}
	w.nothingRan()
}

// Ctrl-C during a command that fzf runs ends the command, not fzf or Barn.
func TestRealFzfExecuteInterrupted(t *testing.T) {
	if _, err := exec.LookPath("fzf"); err != nil {
		t.Skip("needs fzf")
	}
	w := tabWorld(t)
	ship := filepath.Join(w.tasks, "ship-release")
	got := w.onTerminal("Status", "\x05\r", "sh", "-c",
		`trap : INT; export TERM=xterm FZF_DEFAULT_OPTS='--bind "ctrl-e:execute(kill -INT 0; sleep 1)"'; barn cd; echo "GOT $?"`)
	if !strings.Contains(got, ship+"\nGOT 0") {
		t.Errorf("got %q", got)
	}
}

func TestCdWrapper(t *testing.T) {
	w := tabWorld(t)
	w.fzf("head -n 1")
	fix := filepath.Join(w.tasks, "fix-login")
	ship := filepath.Join(w.tasks, "ship-release")
	work := filepath.Join(w.root, "work")
	version := "barn 0.1.0\n"
	for _, c := range []struct {
		shell []string
		start string
	}{
		{[]string{"fish", "--no-config", "-c"}, "function barn "},
		{[]string{"zsh", "-f", "-c"}, "barn() {"},
	} {
		t.Run(c.shell[0], func(t *testing.T) {
			w := *w
			w.t = t
			function := wrapper(t, c.start)
			status := "$?"
			if c.shell[0] == "fish" {
				status = "$status"
			}
			script := func(lines ...string) []string {
				return append(append([]string{}, c.shell...), function+strings.Join(lines, "\n"))
			}
			if got := w.shell(script("barn cd fix-l", "echo "+status, "pwd -P")...); got != "0\n"+real(t, fix)+"\n" {
				t.Errorf("a name: %q", got)
			}
			if got := w.onTerminal("", "", script("barn cd", "pwd -P")...); got != real(t, ship)+"\n" {
				t.Errorf("picked: %q", got)
			}
			got := w.shell(script("barn cd nope", "echo "+status, "pwd -P")...)
			if got != "barn: E001 no task named nope\n1\n"+real(t, work)+"\n" {
				t.Errorf("no such task: %q", got)
			}
			if got := w.shell(script("barn --version", `barn new "two words" >/dev/null`, "barn cd two-words", "pwd -P")...); got != version+real(t, filepath.Join(w.tasks, "two-words"))+"\n" {
				t.Errorf("other commands: %q", got)
			}
			w.ok("remove", "two-words")
			if c.shell[0] == "zsh" {
				if got := w.shell(script("setopt nounset", "barn")...); !strings.HasPrefix(got, "In progress") {
					t.Errorf("no argument under nounset: %q", got)
				}
			}
			_, help, _ := w.run("cd", "--help")
			_, object, _ := w.run("cd", "--json", "fix-login")
			if got := w.shell(script("barn cd --help", "barn cd --json fix-login", "pwd -P")...); got != help+object+real(t, work)+"\n" {
				t.Errorf("not a folder: %q", got)
			}
		})
	}
}

// real is path without symlinks, as pwd -P gives it.
func real(t *testing.T, path string) string {
	t.Helper()
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCompletionWithTheCdWrapper(t *testing.T) {
	w := tabWorld(t)
	t.Run("zsh", func(t *testing.T) {
		w := *w
		w.t = t
		file := filepath.Join(w.root, "wrapper.zsh")
		w.write(file, wrapper(t, "barn() {"))
		got, screen := w.zshTabs(compinit+"source <(barn completion zsh); source "+file, `barn cd f`, `barn switch fix-login fake:s`)
		if strings.Join(got, "|") != `barn cd fix-login |barn switch fix-login fake:second ` {
			t.Errorf("got %q\n%s", got, screen)
		}
	})
	t.Run("fish", func(t *testing.T) {
		w := *w
		w.t = t
		_, script, _ := w.run("completion", "fish")
		w.write(filepath.Join(w.home, ".config", "fish", "completions", "barn.fish"), script)
		w.write(filepath.Join(w.home, ".config", "fish", "functions", "barn.fish"), wrapper(t, "function barn "))
		if got := w.shell("fish", "-c", `complete -C "barn cd s"; barn cd ship-release; pwd -P`); got != "ship-release\tto do\n"+real(t, filepath.Join(w.tasks, "ship-release"))+"\n" {
			t.Errorf("got %q", got)
		}
	})
}
