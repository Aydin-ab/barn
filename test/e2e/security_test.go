package e2e

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// What Barn writes in its state and cache folders is the user's alone, whatever the umask or an older
// folder's mode, and holds no handler text or handler stderr.
func TestTheStateAndCacheFoldersAreOnlyTheUsers(t *testing.T) {
	w := readyWorld(t)
	state := filepath.Join(w.home, ".local", "state", "barn")
	cache := filepath.Join(w.home, ".cache", "barn")
	for _, dir := range []string{state, cache, filepath.Join(cache, "accounts")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w.writeUsage("work", 42, 10, "allowed")
	w.writeConfig("[events]\n\"task.created\" = [{ shell = \": 'Authorization: Bearer SECRET'; echo api_key=SECRET >&2; exit 5\" }]\n")
	code, _, errOut := w.run("new", "fix-auth")
	if code != 0 || !strings.Contains(errOut, "barn: warning: events.\"task.created\"[0] (shell) failed: api_key=SECRET\n") {
		t.Fatal(code, errOut)
	}
	w.ok("start", "fix-auth", "--no-open")
	w.ok("accounts")
	w.ok("watch", "--once")
	for root, least := range map[string]int{state: 2, cache: 3} {
		onlyTheUsers(t, root, least)
	}
	failed := w.events("kind", "barn.handler_failed")
	equal(t, len(failed), 1)
	equal(t, failed[0]["data"], map[string]any{"handler": `events."task.created"[0] (shell)`, "event": "task.created", "exit": 5.0})
}

// onlyTheUsers fails for anything under root that others can read or that holds SECRET, and when root has
// fewer than least entries, itself included.
func onlyTheUsers(t *testing.T, root string, least int) {
	t.Helper()
	seen := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		want := fs.FileMode(0o600)
		if d.IsDir() {
			want = 0o700
		}
		if info.Mode().Perm() != want {
			t.Errorf("%s: mode %04o, want %04o", path, info.Mode().Perm(), want)
		}
		if !d.IsDir() {
			if data, err := os.ReadFile(path); err != nil || strings.Contains(string(data), "SECRET") {
				t.Errorf("%s holds the secret (%v): %s", path, err, data)
			}
		}
		seen++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen < least {
		t.Fatalf("only %d entries under %s", seen, root)
	}
}

// A folder made by hand with an escape sequence in its name can't drive the terminal; --json keeps it.
func TestAFolderNameCantDriveTheTerminal(t *testing.T) {
	w := readyWorld(t)
	name := "evil\x1b]0;PWNED\x07\u009b"
	w.write(filepath.Join(w.tasks, "todo", name, "TASK.md"), "---\ntype: other\ncreated: 2026-12-19\n---\n")
	code, out, errOut := w.run("list")
	if code != 0 || !strings.Contains(out, "evil?]0;PWNED??") || strings.ContainsAny(out+errOut, "\x1b\x07\u009b") {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	code, out, _ = w.run("list", "--json")
	if code != 0 || !strings.Contains(out, `evil\u001b]0;PWNED\u0007\u009b`) {
		t.Fatalf("%d %q", code, out)
	}
}

// Related cases: a CRLF TASK.md shows without "?", and barn cd gives a shell function the path as it is.
func TestCRLFAndCdReadCleanly(t *testing.T) {
	w := readyWorld(t)
	w.write(filepath.Join(w.tasks, "todo", "crlf", "TASK.md"), "---\r\ntype: other\r\ncreated: 2026-12-19\r\n---\r\nFirst line\r\nSecond\r\n")
	code, out, errOut := w.run("show", "crlf")
	if code != 0 || !strings.Contains(out, "First line") || strings.Contains(out, "?") {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	name := "odd\x1bname"
	w.write(filepath.Join(w.tasks, "todo", name, "TASK.md"), "---\ntype: other\ncreated: 2026-12-19\n---\n")
	code, out, errOut = w.run("cd", name)
	if code != 0 || out != filepath.Join(w.tasks, "todo", name)+"\n" {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
}
