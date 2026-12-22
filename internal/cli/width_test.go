package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Aydin-ab/barn/internal/commands"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/testutil"
)

func terminal(t *testing.T, yes bool) {
	t.Helper()
	old := isTerminal
	isTerminal = func(io.Writer) bool { return yes }
	t.Cleanup(func() { isTerminal = old })
}

func TestWidth(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if n := ioctlWidth(f.Fd()); n != 0 {
		t.Fatalf("ioctl on a file gave %d", n)
	}
	t.Setenv("COLUMNS", "100")
	if n := width(f); n != 0 {
		t.Fatalf("a file gave %d", n)
	}
	terminal(t, true)
	if n := width(&bytes.Buffer{}); n != 100 {
		t.Fatalf("COLUMNS=100 gave %d", n)
	}
	for _, columns := range []string{"", "0", "-5", "wide"} {
		t.Setenv("COLUMNS", columns)
		if n := width(f); n != 80 {
			t.Fatalf("COLUMNS=%q gave %d, want the fallback 80", columns, n)
		}
	}
}

// Main hands the renderer the width of the stdout it was given: the terminal's, 0 when piped or with --json.
func TestMainPassesTheWidth(t *testing.T) {
	testutil.Isolated(t)
	emptyTasks(t)
	var got []int
	replace(t, "status", func(args *commands.Args) (int, error) {
		got = append(got, args.Width)
		return commands.Reply(args, model.NewDict(), ""), nil
	})
	t.Setenv("COLUMNS", "42")
	call()
	terminal(t, true)
	call()
	call("--json")
	call("status", "--json")
	if !slices.Equal(got, []int{0, 42, 0, 0}) {
		t.Fatalf("widths %v", got)
	}
}
