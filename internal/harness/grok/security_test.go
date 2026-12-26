package grok

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

const marker = "SECRET-PROMPT-MARKER"

// The prompt reaches grok on stdin from a 0600 file, and after Launch or Resume, ended
// well or not, no prompt, log or run folder is left in the cache folder.
func TestNoPromptOrTranscriptIsKept(t *testing.T) {
	for name, r := range map[string]*logRunner{
		"running":       logged(launchRunner(true), marker, marker),
		"ended at once": logged(launchRunner(false), marker, "Error: "+marker+"\n"),
		"detach failed": logged(&run.ScriptedRunner{}, "", ""),
	} {
		e := setup(t)
		g := adapter(e, r)
		ref, err := g.Launch(spec(e, marker))
		if (err == nil) != (name == "running") {
			t.Fatalf("%s: %v", name, err)
		}
		if err == nil {
			ended(r.ScriptedRunner)
			if _, err := g.Resume(roundTrip(t, ref), spec(e, marker)); err != nil {
				t.Fatalf("%s: resume: %v", name, err)
			}
			if ref.Extra.Has("log") {
				t.Errorf("%s: %s", name, model.Dumps(ref.Extra))
			}
		}
		if files := stateFiles(e); len(files) != 0 {
			t.Errorf("%s: left %q", name, files)
		}
		for i, text := range r.stdins {
			if text != marker || r.stdinModes[i] != 0o600 {
				t.Errorf("%s: stdin %q mode %v", name, text, r.stdinModes[i])
			}
		}
	}
}

// A sidecar id that isn't a UUID builds no path and reaches no argv: Resume warns and can't (a
// fresh launch follows), and attach leaves it out.
func TestASidecarIdThatIsntAUUIDIsNotUsed(t *testing.T) {
	var stderr strings.Builder
	saved := errs.Stderr
	errs.Stderr = &stderr
	t.Cleanup(func() { errs.Stderr = saved })
	e := setup(t)
	r := logged(launchRunner(true), "", "")
	g := adapter(e, r)
	outside := filepath.Join(filepath.Dir(e.state), "outside", "planted")
	for _, bad := range []string{"../outside/planted", "../../../../outside/planted", "x'$(:>PWNED)'y", "--help", sessionID + "/.."} {
		ref := model.SessionRef{Harness: "grok", Account: "work", ID: bad,
			Extra: model.NewDict("config_dir", "~/.grok", "pid", pid, "started", started, "log", "/x/stdout.log")}
		_, err := g.Resume(ref, spec(e, marker))
		if code(t, err) != "E010" || err.(*errs.Error).Message != "grok can't resume this session" {
			t.Fatal(err)
		}
		want := []string{"env", "GROK_HOME=" + filepath.Join(e.home, ".grok"), "grok", "-r"}
		if got := g.AttachArgv(ref); !slices.Equal(got, want) {
			t.Errorf("attach %q", got)
		}
	}
	if len(r.Calls) != 0 {
		t.Errorf("calls %v", r.Calls)
	}
	if _, err := os.Stat(outside); !os.IsNotExist(err) {
		t.Errorf("made %s", outside)
	}
	if !strings.Contains(stderr.String(), "isn't a Grok Build session id") {
		t.Errorf("stderr %q", stderr.String())
	}
}

// A ref recorded before the logs went, with "log" in its extra, still resumes.
func TestAnOldRefWithALogStillResumes(t *testing.T) {
	e := setup(t)
	r := launchRunner(true)
	ended(r)
	g := adapter(e, logged(r, "", ""))
	ref := model.SessionRef{Harness: "grok", Account: "work", ID: sessionID,
		Extra: model.NewDict("config_dir", "~/.grok-work", "pid", pid, "started", started, "log", "/x/stdout.log")}
	resumed, err := g.Resume(ref, spec(e, "again"))
	if err != nil || resumed.ID != sessionID || resumed.Extra.Has("log") {
		t.Fatal(err, model.Dumps(resumed.ToDict()))
	}
}
