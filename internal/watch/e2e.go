//go:build e2e

package watch

import (
	"os"

	"github.com/Aydin-ab/barn/internal/config"
)

// The end-to-end tests build barn with -tags e2e and shorten the watcher's pause through BARN_E2E_POLL, a duration.
// A release build has no such variable.
func init() {
	if every, err := config.ParseDuration(os.Getenv("BARN_E2E_POLL")); err == nil {
		pollEvery = every
	}
}
