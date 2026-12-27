package codex

import (
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
)

const marker = "SECRET-PROMPT-MARKER"

// stateFiles are the files left under the adapter's cache folder.
func stateFiles(t *testing.T, h *Codex) []string {
	t.Helper()
	var files []string
	filepath.WalkDir(h.CacheDir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && path != h.CacheDir && path != filepath.Join(h.CacheDir, "sessions") {
			files = append(files, path)
		}
		return nil
	})
	return files
}

func quickSleep(t *testing.T) {
	sleep = func(time.Duration) {}
	t.Cleanup(func() { sleep = time.Sleep })
}

// The prompt reaches Codex on stdin from a 0600 file, and after Launch or Resume, ended
// well or not, no prompt, log or run folder is left in the cache folder.
func TestNoPromptOrTranscriptIsKept(t *testing.T) {
	quickSleep(t)
	cases := map[string]func(r *recorder){
		"thread started": func(r *recorder) { r.outputs = []output{{stdout: lines(t, "exec_json_stdout")}} },
		"ended at once":  func(r *recorder) { r.outputs = []output{{stderr: "Error: " + marker + "\n"}} },
		"timed out": func(r *recorder) {
			r.outputs = []output{{stderr: marker + "\n"}}
			r.Running[pid] = []bool{true}
		},
		"detach failed": func(r *recorder) { r.Detaches = nil },
	}
	for name, arrange := range cases {
		e := setup(t)
		r := newRecorder(nil)
		arrange(r)
		h := e.adapter(r, nil)
		ref, err := h.Launch(launchSpec(e, marker))
		if (err == nil) != (name == "thread started") {
			t.Fatalf("%s: %v", name, err)
		}
		if err == nil {
			if err := h.Stop(ref); err != nil {
				t.Fatalf("%s: stop: %v", name, err)
			}
			if _, err := h.Resume(ref, launchSpec(e, marker)); err != nil {
				t.Fatalf("%s: resume: %v", name, err)
			}
			if ref.Extra.Has("log") {
				t.Errorf("%s: extra %s", name, model.Dumps(ref.Extra))
			}
		}
		if files := stateFiles(t, h); len(files) != 0 {
			t.Errorf("%s: left %q", name, files)
		}
		for path, mode := range r.stdinModes {
			if mode != 0o600 || r.stdins[path] != marker {
				t.Errorf("%s: stdin %s mode %v", name, path, mode)
			}
		}
		if name != "detach failed" && len(r.stdins) == 0 {
			t.Errorf("%s: no stdin file", name)
		}
	}
}

// A thread id that isn't a UUID isn't taken; the process is stopped and the launch fails.
func TestLaunchRefusesAThreadIdThatIsntAUUID(t *testing.T) {
	quickSleep(t)
	for _, bad := range []string{"x'$(:>PWNED)'y", "--help", "../../x", threadID1 + "\n"} {
		e := setup(t)
		r := newRecorder(nil)
		r.outputs = []output{{stdout: model.Dumps(model.NewDict("type", "thread.started", "thread_id", bad)) + "\n"}}
		r.Running[pid] = []bool{true, false}
		_, err := e.adapter(r, nil).Launch(launchSpec(e, "ok"))
		checkErr(t, err, "E014", "launch on codex:work failed: Codex gave a thread id that isn't a UUID")
		if !slices.Contains(r.signals(), "-4242 TERM") {
			t.Errorf("%q: signals %v", bad, r.signals())
		}
	}
}

// A sidecar id that isn't a UUID reaches no argv: Resume warns and can't (a fresh launch follows),
// and attach leaves it out.
func TestASidecarIdThatIsntAUUIDIsNotUsed(t *testing.T) {
	var stderr strings.Builder
	saved := errs.Stderr
	errs.Stderr = &stderr
	t.Cleanup(func() { errs.Stderr = saved })
	e := setup(t)
	r := newRecorder(nil)
	h := e.adapter(r, nil)
	for _, bad := range []string{"x'$(:>PWNED)'y", "--help", "../x"} {
		ref := storedRef(t)
		ref.ID = bad
		_, err := h.Resume(ref, launchSpec(e, "again"))
		checkErr(t, err, "E010", "codex can't resume this session")
		want := []string{"env", "CODEX_HOME=/x", "codex", "resume"}
		if got := h.AttachArgv(ref); !slices.Equal(got, want) {
			t.Errorf("attach %q", got)
		}
	}
	if len(r.Calls) != 0 {
		t.Errorf("calls %v", r.Calls)
	}
	if !strings.Contains(stderr.String(), "isn't a Codex thread id") {
		t.Errorf("stderr %q", stderr.String())
	}
}
