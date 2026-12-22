package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/model"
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

// A usage header is a window's name, read back from the account cache: a code in it reaches the terminal as ?.
func TestStyledOutputCleansWindowNamesFromTheCache(t *testing.T) {
	home := testutil.Isolated(t)
	emptyTasks(t)
	fake := t.TempDir()
	t.Setenv("BARN_FAKE_DIR", fake)
	config, err := os.OpenFile(os.Getenv("BARN_CONFIG"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer config.Close()
	if _, err := config.WriteString("[accounts.fake]\nwork = \"" + fake + "\"\n"); err != nil {
		t.Fatal(err)
	}
	usage := model.Usage{Windows: []model.UsageWindow{{Name: "5-hour", UsedPct: 12, Status: "allowed", Minutes: 300}}, ReadAt: testutil.FixedNow}
	if err := os.WriteFile(filepath.Join(fake, "usage-work.json"), []byte(model.Dumps(usage.CacheJSON())), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := call("accounts"); code != 0 {
		t.Fatal(errOut)
	}
	cache := filepath.Join(home, ".cache", "barn", "accounts", "fake-work.json")
	text, err := os.ReadFile(cache)
	if err != nil || !strings.Contains(string(text), `"5-hour"`) {
		t.Fatalf("cache: %v %s", err, text)
	}
	evil := strings.ReplaceAll(string(text), `"5-hour"`, `"5-hour\u001b[2J"`)
	if err := os.WriteFile(cache, []byte(evil), 0o600); err != nil {
		t.Fatal(err)
	}
	terminal(t, true)
	t.Setenv("TERM", "xterm")
	for _, command := range []string{"status", "accounts"} {
		_, out, _ := call(command)
		if !strings.Contains(out, "\x1b[2mAccount") || !strings.Contains(out, "5-hour?[2J") || strings.Contains(out, "\x1b[2J") {
			t.Errorf("%s: %q", command, out)
		}
	}
}
