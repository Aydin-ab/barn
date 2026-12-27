package grok

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

// The contract every adapter passes: Grok Build on its recorded runner, and a real account only when
// BARN_CONTRACT_REAL=grok:<account> is set (never in CI). Isolated clears it, so it's read at load.
var real = os.Getenv("BARN_CONTRACT_REAL")

type subject struct {
	harness  harness.Harness
	account  model.Account
	folder   string
	sessions *[]model.SessionRef
}

func recorded(t *testing.T) subject {
	tmp := filepath.Dir(testutil.Isolated(t))
	quick(t)
	runner := stopping{&run.ScriptedRunner{
		Script: map[string][]run.Completed{
			"grok --version": ok(fixture(t, "version_stdout")),
			"grok whoami":    ok(fixture(t, "whoami_signed_in")),
			"ps":             ok(started + "\n"),
			"ps -o pid= -g":  {{Returncode: 1}},
		},
		Detaches: []run.Detached{{Pid: pid, StartedAt: started}, {Pid: pid + 1, StartedAt: started}},
		Running:  map[int][]bool{pid: {true, true, false}, pid + 1: {true}},
	}}
	account := model.Account{Harness: "grok", Name: "work", ConfigDir: filepath.Join(tmp, "grok-home")}
	return subject{New(map[string]any{}, runner, filepath.Join(tmp, "state")), account, tmp, nil}
}

// stopping is a scripted runner whose process ends when Barn signals its group, as a real stop does.
type stopping struct{ *run.ScriptedRunner }

func (r stopping) Signal(pid int, sig syscall.Signal) error {
	r.Running[-pid] = []bool{false}
	return r.ScriptedRunner.Signal(pid, sig)
}

// keep records a session the case created: a launch, a resume or a copy.
func keep(s subject, ref model.SessionRef) {
	*s.sessions = append(*s.sessions, ref)
}

// cleanUp ends a case: each session it created is stopped where the adapter declares stop, and
// its id logged, since Grok Build has no command to delete one.
func cleanUp(t *testing.T, s subject) {
	sessions := *s.sessions
	if len(sessions) == 0 {
		return
	}
	if p, err := s.harness.Probe(s.account); err == nil && harness.Can(s.harness, "stop", &p) {
		for i := len(sessions) - 1; i >= 0; i-- {
			if err := s.harness.(harness.Stopper).Stop(sessions[i]); err != nil {
				t.Logf("stop %s: %v", sessions[i].ID, err)
			}
		}
	}
	ids := []string{}
	for _, ref := range sessions {
		if !slices.Contains(ids, ref.ID) {
			ids = append(ids, ref.ID)
		}
	}
	for _, id := range ids {
		t.Logf("grok session %s is left on %s: Grok Build has no command to delete it", id, s.account.On())
	}
}

// RealHarness builds the real subject's adapter for the account on, in its cache folder. The registry
// imports this package, so contract_real_test.go sets it from package grok_test.
var RealHarness func(t *testing.T, on, cacheDir string) (harness.Harness, model.Account)

func realSubject(t *testing.T) subject {
	if !strings.HasPrefix(real, "grok:") {
		t.Skip("BARN_CONTRACT_REAL isn't grok:<account>")
	}
	tmp := filepath.Dir(testutil.Isolated(t))
	h, account := RealHarness(t, real, filepath.Join(tmp, "state"))
	return subject{h, account, tmp, nil}
}

var subjects = map[string]func(*testing.T) subject{"grok": recorded, "real": realSubject}

func eachSubject(t *testing.T, check func(*testing.T, subject)) {
	for _, name := range []string{"grok", "real"} {
		t.Run(name, func(t *testing.T) {
			s := subjects[name](t)
			s.sessions = &[]model.SessionRef{}
			t.Cleanup(func() { cleanUp(t, s) })
			check(t, s)
		})
	}
}

func contractSpec(s subject, prompt string) model.LaunchSpec {
	return model.LaunchSpec{Account: s.account, Folder: s.folder, Prompt: prompt, Name: "barn-contract"}
}

func checkContractRef(t *testing.T, s subject, ref model.SessionRef) {
	t.Helper()
	if ref.Harness != s.harness.Name() || ref.Account != s.account.Name || ref.ID == "" || ref.StartedAt.IsZero() {
		t.Errorf("bad ref %s", model.Dumps(ref.ToDict()))
	}
}

func probe(t *testing.T, s subject) model.Probe {
	t.Helper()
	p, err := s.harness.Probe(s.account)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func launch(t *testing.T, s subject, prompt string) model.SessionRef {
	t.Helper()
	ref, err := s.harness.Launch(contractSpec(s, prompt))
	if err != nil {
		t.Fatal(err)
	}
	keep(s, ref)
	return ref
}

func TestContractProbe(t *testing.T) {
	eachSubject(t, func(t *testing.T, s subject) {
		p := probe(t, s)
		for c, in := range p.Capabilities {
			if in && !slices.Contains(model.Capabilities, c) {
				t.Errorf("unknown capability %s", c)
			}
		}
		for kind, in := range p.EventKinds {
			if in && !strings.HasPrefix(kind, "harness.") {
				t.Errorf("event kind %s", kind)
			}
		}
	})
}

func TestContractLaunch(t *testing.T) {
	eachSubject(t, func(t *testing.T, s subject) {
		checkContractRef(t, s, launch(t, s, "Reply ok."))
	})
}

func TestContractAttachArgv(t *testing.T) {
	eachSubject(t, func(t *testing.T, s subject) {
		argv := s.harness.AttachArgv(launch(t, s, "Reply ok."))
		if len(argv) == 0 {
			t.Error("empty attach argv")
		}
	})
}

func TestContractDeclaredCapabilitiesExist(t *testing.T) {
	eachSubject(t, func(t *testing.T, s subject) {
		p := probe(t, s)
		for c, in := range p.Capabilities {
			if in && !harness.Can(s.harness, c, &p) {
				t.Errorf("declares %s but can't", c)
			}
		}
	})
}

func TestContractStop(t *testing.T) {
	eachSubject(t, func(t *testing.T, s subject) {
		p := probe(t, s)
		if !harness.Can(s.harness, "stop", &p) {
			t.Skip("no stop")
		}
		if err := s.harness.(harness.Stopper).Stop(launch(t, s, "Reply ok.")); err != nil {
			t.Fatal(err)
		}
	})
}

func TestContractResume(t *testing.T) {
	eachSubject(t, func(t *testing.T, s subject) {
		p := probe(t, s)
		if !harness.Can(s.harness, "resume", &p) {
			t.Skip("no resume")
		}
		ref := launch(t, s, "Reply ok.")
		if harness.Can(s.harness, "stop", &p) {
			if err := s.harness.(harness.Stopper).Stop(ref); err != nil {
				t.Fatal(err)
			}
		}
		resumed, err := s.harness.(harness.Resumer).Resume(ref, contractSpec(s, "Reply ok again."))
		if err != nil {
			t.Fatal(err)
		}
		keep(s, resumed)
		checkContractRef(t, s, resumed)
		if resumed.ID != ref.ID {
			t.Errorf("resumed %s, launched %s", resumed.ID, ref.ID)
		}
	})
}

// TestContractResumeRunning resumes a session that still runs: the adapter refuses it rather than copy it.
func TestContractResumeRunning(t *testing.T) {
	eachSubject(t, func(t *testing.T, s subject) {
		p := probe(t, s)
		if !harness.Can(s.harness, "resume", &p) {
			t.Skip("no resume")
		}
		ref := launch(t, s, "Count slowly to twenty, one number per line.")
		if _, err := s.harness.(harness.Resumer).Resume(ref, contractSpec(s, "Reply ok.")); !errors.Is(err, harness.ErrRunning) {
			t.Fatal(err)
		}
	})
}

func TestContractUsage(t *testing.T) {
	eachSubject(t, func(t *testing.T, s subject) {
		p := probe(t, s)
		if !harness.Can(s.harness, "usage", &p) {
			t.Skip("no usage")
		}
		if _, err := s.harness.(harness.UsageReader).Usage(s.account); err != nil {
			t.Fatal(err)
		}
	})
}

func TestContractEvents(t *testing.T) {
	eachSubject(t, func(t *testing.T, s subject) {
		p := probe(t, s)
		if !harness.Can(s.harness, "events", &p) {
			t.Skip("no events")
		}
		events, err := s.harness.(harness.EventReader).Events(s.account, clock.Now().Add(-24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range events {
			if !strings.HasPrefix(e.Kind, "harness.") || e.Account != s.account.On() {
				t.Errorf("bad event %s", model.Dumps(e.ToDict()))
			}
		}
	})
}
