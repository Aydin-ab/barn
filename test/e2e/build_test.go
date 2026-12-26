package e2e

import (
	"os/exec"
	"strings"
	"testing"
)

// The fake harness is for tests and the try script, so a build without the fake tag doesn't link it.
func TestOnlyABuildTaggedFakeHasTheFakeHarness(t *testing.T) {
	for _, c := range []struct {
		tags string
		want bool
	}{{"", false}, {"fake", true}} {
		cmd := exec.Command("go", "list", "-deps", "-tags", c.tags, "./cmd/barn")
		cmd.Dir = repo
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(out), "/internal/harness/fake\n"); got != c.want {
			t.Errorf("tags %q: links the fake harness: %v", c.tags, got)
		}
	}
}
