package run

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// barnTemps is every barn-in-*, barn-out-* and barn-err-* file in dir.
func barnTemps(t *testing.T, dir string) []string {
	t.Helper()
	var found []string
	for _, p := range []string{"barn-in-*", "barn-out-*", "barn-err-*"} {
		m, err := filepath.Glob(filepath.Join(dir, p))
		if err != nil {
			t.Fatal(err)
		}
		found = append(found, m...)
	}
	return found
}

func TestAKilledChildLeavesNothingOfThePrompt(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	pidFile := filepath.Join(t.TempDir(), "pid")
	prompt := "the secret prompt " + strconv.Itoa(os.Getpid())
	script := `echo $$ > "$1"; cat; sleep 0.3; ls "$TMPDIR"; sleep 30`

	go func() {
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			if b, err := os.ReadFile(pidFile); err == nil && strings.HasSuffix(string(b), "\n") {
				pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
				time.Sleep(time.Second)
				_ = syscall.Kill(pid, syscall.SIGKILL)
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	done := SubprocessRunner{}.Run([]string{"sh", "-c", script, "sh", pidFile}, Options{Stdin: &prompt, Timeout: 20 * time.Second})

	if done.Returncode != -int(syscall.SIGKILL) || !strings.HasPrefix(done.Stdout, prompt) {
		t.Fatalf("got %+v", done)
	}
	if listed := strings.TrimPrefix(done.Stdout, prompt); strings.Contains(listed, "barn-") {
		t.Errorf("the child saw %q while it ran", listed)
	}
	if left := barnTemps(t, tmp); len(left) != 0 {
		t.Errorf("left %v", left)
	}
	entries, _ := os.ReadDir(tmp)
	for _, e := range entries {
		if b, err := os.ReadFile(filepath.Join(tmp, e.Name())); err == nil && strings.Contains(string(b), prompt) {
			t.Errorf("%s holds the prompt", e.Name())
		}
	}
}

func TestConverseLeavesNoTempFile(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	done := SubprocessRunner{}.Converse([]string{"sh", "-c", `sleep 0.3; ls "$TMPDIR"; echo ready; sleep 30`}, Options{Timeout: 10 * time.Second},
		func(line string) bool { return line == "ready" })
	if done.Returncode != 0 || done.Stdout != "ready\n" {
		t.Fatalf("got %+v", done)
	}
	if left := barnTemps(t, tmp); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}

func TestSweepRemovesOldTempFilesAndKeepsFreshOnes(t *testing.T) {
	tmp := t.TempDir()
	now := time.Date(2026, 12, 18, 23, 0, 0, 0, time.UTC)
	write := func(name string, age time.Duration) string {
		path := filepath.Join(tmp, name)
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		at := now.Add(-age)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
		return path
	}
	oldIn := write("barn-in-111", 2*time.Hour)
	oldOut := write("barn-out-222", 61*time.Minute)
	oldErr := write("barn-err-333", 3*time.Hour)
	fresh := write("barn-in-444", 10*time.Minute)
	other := write("not-barn-555", 5*time.Hour)
	if err := os.Mkdir(filepath.Join(tmp, "barn-in-dir"), 0o700); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(tmp, "barn-in-dir")
	if err := os.Chtimes(dir, now.Add(-5*time.Hour), now.Add(-5*time.Hour)); err != nil {
		t.Fatal(err)
	}

	sweepTemps(tmp, now)

	for _, gone := range []string{oldIn, oldOut, oldErr} {
		if _, err := os.Lstat(gone); !os.IsNotExist(err) {
			t.Errorf("%s is still there", filepath.Base(gone))
		}
	}
	for _, kept := range []string{fresh, other, dir} {
		if _, err := os.Lstat(kept); err != nil {
			t.Errorf("%s went: %v", filepath.Base(kept), err)
		}
	}
}
