package lifecycle

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// The open handler runs a real shell: a hostile session id and a config folder with a space, a quote and
// $(...) reach tmux as one argument through BARN_ATTACH, and nothing in them runs.
func TestOpenHandlerPassesTheAttachLineAsOneWord(t *testing.T) {
	const id = "x'$(touch PWNED1)'`touch PWNED2`y"
	for _, template := range []string{`tmux new-window "$BARN_ATTACH"`} {
		t.Run(template, func(t *testing.T) {
			f := newFixture(t)
			bin := filepath.Join(f.tmp, "bin")
			out := filepath.Join(f.tmp, "tmux.out")
			if err := os.Mkdir(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			tmux := "#!/bin/sh\nfor a in \"$@\"; do printf '[%s]\\n' \"$a\"; done > \"$TMUX_OUT\"\n"
			if err := os.WriteFile(filepath.Join(bin, "tmux"), []byte(tmux), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
			t.Setenv("TMUX_OUT", out)
			configDir := filepath.Join(f.tmp, "My Claude's $(touch PWNED3)")
			argv := []string{"env", "CLAUDE_CONFIG_DIR=" + configDir, "claude", "attach", id}
			f.patch.attach = func(model.SessionRef) []string { return argv }
			toml := "[steps]\nopen_session = { shell = " + model.Dumps(template) + " }\n"
			scripted := f.make(toml, nil)
			b := app.FromConfig(scripted.Config, run.SubprocessRunner{})
			task := find(t, b, "fix-auth")
			h, err := b.Harness("fake")
			if err != nil {
				t.Fatal(err)
			}
			if err := openStep(b, task, h, model.SessionRef{Harness: "fake", Account: "work", ID: id}); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("tmux didn't run: %v; stderr %s", err, f.stderr)
			}
			eq(t, string(got), "[new-window]\n["+shlexJoin(argv)+"]\n")
			for _, dir := range []string{task.Path, f.tmp, mustGetwd(t)} {
				for _, name := range []string{"PWNED1", "PWNED2", "PWNED3"} {
					if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
						t.Fatalf("%s ran in %s", name, dir)
					}
				}
			}
			if strings.Contains(f.stderr.String(), "warning") {
				t.Fatalf("stderr: %s", f.stderr)
			}
		})
	}
}

func mustGetwd(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return wd
}
