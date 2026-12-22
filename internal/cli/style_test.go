package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/testutil"
)

// Titles are bold and headers dim on a terminal only, and not with --json, NO_COLOR or TERM=dumb.
func TestStyledOnlyOnATerminal(t *testing.T) {
	for _, c := range []struct {
		name          string
		terminal      bool
		noColor, term string
		args          []string
		want          bool
	}{
		{"a terminal", true, "", "xterm", nil, true},
		{"piped", false, "", "xterm", nil, false},
		{"NO_COLOR", true, "1", "xterm", nil, false},
		{"TERM=dumb", true, "", "dumb", nil, false},
		{"--json", true, "", "xterm", []string{"--json"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			testutil.Isolated(t)
			emptyTasks(t)
			if code, _, errOut := call("new", "fix-auth"); code != 0 {
				t.Fatal(errOut)
			}
			terminal(t, c.terminal)
			t.Setenv("NO_COLOR", c.noColor)
			t.Setenv("TERM", c.term)
			for command, styled := range map[string]string{"status": "\x1b[1mTo do\x1b[0m\n  \x1b[2mTask", "list": "\x1b[2mTask"} {
				code, out, errOut := call(append([]string{command}, c.args...)...)
				if code != 0 || !strings.Contains(out, "fix-auth") {
					t.Fatalf("%s: %d %q %q", command, code, out, errOut)
				}
				if strings.Contains(out, styled) != c.want || strings.Contains(out, "\x1b") != c.want || strings.Contains(out, "?[") {
					t.Errorf("%s: %q", command, out)
				}
			}
		})
	}
}

// Styling lets only render's own codes through: a task folder's name still can't drive the terminal.
func TestStyledOutputStillCleansNames(t *testing.T) {
	testutil.Isolated(t)
	emptyTasks(t)
	if code, _, errOut := call("new", "fix-auth"); code != 0 {
		t.Fatal(errOut)
	}
	todo := filepath.Join(filepath.Dir(os.Getenv("BARN_CONFIG")), "T", "todo")
	if err := os.Rename(filepath.Join(todo, "fix-auth"), filepath.Join(todo, "evil\x1b[2Jx")); err != nil {
		t.Fatal(err)
	}
	terminal(t, true)
	t.Setenv("TERM", "xterm")
	for _, command := range []string{"status", "list"} {
		if _, out, _ := call(command); !strings.Contains(out, "evil?[2Jx") || strings.Contains(out, "\x1b[2J") || !strings.Contains(out, "\x1b[2mTask") {
			t.Errorf("%s: %q", command, out)
		}
	}
}
