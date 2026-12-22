//go:build e2e

package clock

import (
	"os"
	"time"
)

// The end-to-end tests build barn with -tags e2e and fix its clock through BARN_E2E_NOW (RFC 3339).
// A release build has no such variable.
func init() {
	if at, err := time.Parse(time.RFC3339Nano, os.Getenv("BARN_E2E_NOW")); err == nil {
		Set(at)
	}
}
