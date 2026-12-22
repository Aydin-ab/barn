package claudecode_test

import (
	"os"
	"testing"

	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/harness/claudecode"
	"github.com/Aydin-ab/barn/internal/harness/registry"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// Isolated clears these for each test, so they're read at load.
var (
	realHome   = os.Getenv("HOME")
	realConfig = os.Getenv("BARN_CONFIG")
)

func init() { claudecode.RealHarness = realHarness }

func realHarness(t *testing.T, on, stateDir string) (harness.Harness, model.Account) {
	if realHome != "" {
		t.Setenv("HOME", realHome)
	}
	cfg, err := config.LoadConfig(realConfig, nil)
	if err != nil {
		t.Fatal(err)
	}
	account, err := cfg.Account(on)
	if err != nil {
		t.Fatal(err)
	}
	h, err := registry.GetHarness(account.Harness, cfg.HarnessSettings(account.Harness), run.SubprocessRunner{}, stateDir)
	if err != nil {
		t.Fatal(err)
	}
	return h, account
}
