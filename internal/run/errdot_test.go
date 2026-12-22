package run

import (
	"os"
	"path/filepath"
	"testing"
)

// planted writes an executable named barn-planted in dir that touches ran in dir when it runs.
func planted(t *testing.T, dir string) string {
	t.Helper()
	ran := filepath.Join(dir, "ran")
	script := "#!/bin/sh\ntouch '" + ran + "'\necho planted-" + filepath.Base(dir) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "barn-planted"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return ran
}

// A program found through a relative or empty PATH entry is not run: Go's ErrDot protection holds.
func TestAProgramInTheCurrentFolderIsNotRunThroughPath(t *testing.T) {
	here := t.TempDir()
	ran := planted(t, here)
	t.Chdir(here)
	for _, path := range []string{".:/usr/bin:/bin", "/usr/bin:/bin:", ":/usr/bin:/bin", "/usr/bin::/bin", "./:/bin"} {
		t.Setenv("PATH", path)
		r := SubprocessRunner{}
		done := r.Run([]string{"barn-planted"}, Options{})
		if done.Returncode != 127 {
			t.Errorf("PATH=%s: Run %+v", path, done)
		}
		if code := r.Exec([]string{"barn-planted"}, Options{}); code != 127 {
			t.Errorf("PATH=%s: Exec %d", path, code)
		}
		if _, err := r.Detach([]string{"barn-planted"}, DetachOptions{}); err == nil {
			t.Errorf("PATH=%s: Detach started it", path)
		}
		if done := r.Converse([]string{"barn-planted"}, Options{}, nil); done.Returncode != 127 {
			t.Errorf("PATH=%s: Converse %+v", path, done)
		}
		if _, err := os.Stat(ran); err == nil {
			t.Fatalf("PATH=%s: the planted program ran", path)
		}
	}
}

// A relative entry is skipped, not the end of the search: the program in a later absolute entry runs.
func TestARelativePathEntryIsSkipped(t *testing.T) {
	here, there := t.TempDir(), t.TempDir()
	ran := planted(t, here)
	planted(t, there)
	t.Chdir(here)
	t.Setenv("PATH", ".:"+there+":/usr/bin:/bin")
	done := SubprocessRunner{}.Run([]string{"barn-planted"}, Options{})
	if done.Returncode != 0 || done.Stdout != "planted-"+filepath.Base(there)+"\n" {
		t.Fatalf("got %+v", done)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Fatal("the planted program in . ran")
	}
}
