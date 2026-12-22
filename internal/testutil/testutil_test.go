package testutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/clock"
)

func TestIsolated(t *testing.T) {
	realHome := os.Getenv("HOME")
	t.Run("inside", func(t *testing.T) {
		t.Setenv("BARN_CONFIG", "/somewhere/config.toml")
		home := Isolated(t)
		if os.Getenv("HOME") != home || home == realHome || filepath.Base(home) != "home" {
			t.Fatalf("HOME is %q", os.Getenv("HOME"))
		}
		if fi, err := os.Stat(home); err != nil || !fi.IsDir() {
			t.Fatal("no home folder")
		}
		if !strings.HasPrefix(os.Getenv("XDG_CONFIG_HOME"), home) || os.Getenv("XDG_STATE_HOME") != filepath.Join(home, ".local", "state") ||
			os.Getenv("XDG_CACHE_HOME") != filepath.Join(home, ".cache") {
			t.Fatal("XDG not isolated")
		}
		for _, name := range Unset {
			if _, set := os.LookupEnv(name); set {
				t.Errorf("%s is set", name)
			}
		}
		if !clock.Now().Equal(FixedNow) {
			t.Fatal("clock not fixed")
		}
	})
	if os.Getenv("HOME") != realHome || clock.Now().Equal(FixedNow) {
		t.Fatal("not undone")
	}
	if FixedNow.Format("2006-01-02T15:04:05-07:00") != "2026-12-18T23:00:00+01:00" {
		t.Fatal("FixedNow is wrong")
	}
}
