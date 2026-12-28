package commands_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// An agent session drives Barn through --json, so start, switch and reopen with --json
// skip the open step, as --no-open does; without either they run it.
func TestJSONSkipsTheOpenStep(t *testing.T) {
	for _, mode := range []struct {
		name  string
		flags []string
		opens bool
	}{
		{"json", []string{"--json"}, false},
		{"no-open", []string{"--no-open"}, false},
		{"neither", nil, true},
	} {
		t.Run(mode.name, func(t *testing.T) {
			tmp := t.TempDir()
			t.Setenv("BARN_FAKE_DIR", filepath.Join(tmp, "fake"))
			acct := filepath.Join(tmp, "acct")
			if err := os.Mkdir(acct, 0o755); err != nil {
				t.Fatal(err)
			}
			marker := filepath.Join(tmp, "opened")
			b := tasksBarn(t, run.SubprocessRunner{}, "default_account = \"fake:work\"\n[accounts.fake]\nwork = \""+acct+
				"\"\nother = \""+acct+"\"\n[steps]\nopen_session = { shell = "+model.Dumps("touch '"+marker+"'")+" }\n")
			meta := model.NewDict("type", "coding", "created", model.Date{Year: 2026, Month: 12, Day: 18})
			if _, err := b.Store.Create("fix-auth", meta, "# fix-auth\n"); err != nil {
				t.Fatal(err)
			}
			for _, step := range []struct {
				argv  []string
				opens bool
			}{
				{[]string{"start", "fix-auth"}, true},
				{[]string{"switch", "fix-auth", "fake:other"}, true},
				{[]string{"finish", "fix-auth"}, false},
				{[]string{"reopen", "fix-auth"}, true},
			} {
				argv := step.argv
				if step.opens {
					argv = append(append([]string{}, argv...), mode.flags...)
				}
				if code, out, errOut := barn(t, argv...); code != 0 {
					t.Fatalf("%v: %d %q %q", argv, code, out, errOut)
				}
				if !step.opens {
					continue
				}
				if got := exists(marker); got != mode.opens {
					t.Errorf("%v: marker written %v, want %v", argv, got, mode.opens)
				}
				if err := os.RemoveAll(marker); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
