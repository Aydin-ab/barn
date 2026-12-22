package errs

import (
	"strings"
	"testing"
)

func TestWarnPrintsOnStderr(t *testing.T) {
	var b strings.Builder
	old := Stderr
	Stderr = &b
	t.Cleanup(func() { Stderr = old })
	Warn("careful")
	if b.String() != "barn: warning: careful\n" {
		t.Fatalf("got %q", b.String())
	}
}
