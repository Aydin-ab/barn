// Package testutil is what tests/conftest.py was: every test that calls Isolated runs with HOME, the XDG
// folders and Barn's config pointed into a temp folder, and a fixed clock.
package testutil

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
)

// FixedNow is the time clock.Now() gives in an isolated test: 2026-12-18T23:00:00+01:00.
var FixedNow = time.Date(2026, 12, 18, 23, 0, 0, 0, time.FixedZone("", 3600))

// Unset are the variables an isolated test runs without.
var Unset = []string{"BARN_CONFIG", "BARN_FAKE_DIR", "CLAUDE_CONFIG_DIR", "BARN_CONTRACT_REAL", "NO_COLOR"}

// Isolated points HOME and XDG_CONFIG_HOME and XDG_STATE_HOME into a new temp folder, unsets the variables in unset, and
// fixes the clock at FixedNow, all undone when the test ends. It returns the home folder.
// Tests that call it can't run in parallel.
func Isolated(t testing.TB) string {
	t.Helper()
	home := filepath.Join(t.TempDir(), "home")
	if err := os.Mkdir(home, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	for _, name := range Unset {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	clock.Set(FixedNow)
	t.Cleanup(func() { clock.Set(time.Time{}) })
	return home
}
