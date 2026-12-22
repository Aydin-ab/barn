package codex

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

// The contract every adapter passes: Codex on its recorded runner, and a real account only when
// BARN_CONTRACT_REAL=codex:<account> is set (never in CI). Isolated clears it, so it's read at load.
var real = os.Getenv("BARN_CONTRACT_REAL")

type subject struct {
	harness  harness.Harness
	account  model.Account
	folder   string
	sessions *[]model.SessionRef
}

func recorded(t *testing.T) subject {
	tmp := filepath.Dir(testutil.Isolated(t))
	f := fixtures(t)
	signedIn := f.Get("login_status_signed_in").(*model.Dict)
	r := newRecorder(map[string][]run.Completed{
		"codex --version":       ok(f.Get("version_stdout").(string)),
		"codex login status":    fail("", signedIn.Get("stderr").(string), 0),
		"codex app-server":      ok(lines(t, "app_server_lines")),
		"codex delete":          ok(""),
		"ps -o lstart= -p 4242": ok(started + "\n"),
	})
	byCommand := map[string]string{"--json": lines(t, "exec_json_stdout"), "resume": lines(t, "exec_resume_json_stdout"), "fork": forkLines(t)}
	r.outputFor = func(argv []string) output { return output{stdout: byCommand[argv[2]]} }
	account := model.Account{Harness: "codex", Name: "work", ConfigDir: filepath.Join(tmp, "codex-home")}
	return subject{New(map[string]any{}, r, filepath.Join(tmp, "state")), account, tmp, nil}
}

// RealHarness builds the real subject's adapter for the account on, in its state folder. The registry
// imports this package, so contract_real_test.go sets it from package codex_test.
var RealHarness func(t *testing.T, on, stateDir string) (harness.Harness, model.Account)

func realSubject(t *testing.T) subject {
	if !strings.HasPrefix(real, "codex:") {
		t.Skip("BARN_CONTRACT_REAL isn't set to a codex account")
	}
	tmp := filepath.Dir(testutil.Isolated(t))
	h, account := RealHarness(t, real, filepath.Join(tmp, "state"))
	return subject{h, account, tmp, nil}
}

var subjects = map[string]func(*testing.T) subject{"codex": recorded, "real": realSubject}

func eachSubject(t *testing.T, check func(*testing.T, subject)) {
	for _, name := range []string{"codex", "real"} {
		t.Run(name, func(t *testing.T) {
			s := subjects[name](t)
			s.sessions = &[]model.SessionRef{}
			t.Cleanup(func() { cleanUp(t, s) })
			check(t, s)
		})
	}
}

func spec(s subject, prompt string) model.LaunchSpec {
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
	ref, err := s.harness.Launch(spec(s, prompt))
	if err != nil {
		t.Fatal(err)
	}
	keep(s, ref)
	return ref
}

// keep records a session the case created: a launch, a resume or a copy.
func keep(s subject, ref model.SessionRef) {
	*s.sessions = append(*s.sessions, ref)
}

var retryDeleteAfter = 3 * time.Second

// cleanUp ends a case: each session it created is stopped where the adapter declares stop,
// then deleted with codex delete --force, so a real run leaves no session behind.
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
	c, ok := s.harness.(*Codex)
	if !ok {
		return
	}
	// A session that is still closing refuses the delete ("failed to delete session"); one retry after
	// 3 s was enough in every real run.
	for _, id := range ids {
		argv := []string{"codex", "delete", "--force", id}
		opts := run.Options{Env: c.EnvFor(s.account), Timeout: 30 * time.Second}
		done := c.Runner.Run(argv, opts)
		if done.Returncode != 0 {
			time.Sleep(retryDeleteAfter)
			done = c.Runner.Run(argv, opts)
		}
		if done.Returncode != 0 {
			t.Logf("codex delete --force %s: exit %d: %s", id, done.Returncode, strings.TrimSpace(done.Stderr+done.Stdout))
		}
	}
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
		ref := launch(t, s, "Reply ok.")
		checkContractRef(t, s, ref)
	})
}

func TestContractAttachArgv(t *testing.T) {
	eachSubject(t, func(t *testing.T, s subject) {
		ref := launch(t, s, "Reply ok.")
		if argv := s.harness.AttachArgv(ref); len(argv) == 0 {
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
		resumed, err := s.harness.(harness.Resumer).Resume(ref, spec(s, "Reply ok again."))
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

// TestContractResumeRunning resumes a session that still runs: the harness may continue it or start a
// copy under a new id, which Barn records.
func TestContractResumeRunning(t *testing.T) {
	eachSubject(t, func(t *testing.T, s subject) {
		p := probe(t, s)
		if !harness.Can(s.harness, "resume", &p) {
			t.Skip("no resume")
		}
		ref := launch(t, s, "Count slowly to twenty, one number per line.")
		resumed, err := s.harness.(harness.Resumer).Resume(ref, spec(s, "Reply ok."))
		if err != nil {
			t.Fatal(err)
		}
		keep(s, resumed)
		checkContractRef(t, s, resumed)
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

// TestContractCleansUp: a case's launch and the session its resume continued are stopped, then the one id
// deleted once.
func TestContractCleansUp(t *testing.T) {
	var s subject
	t.Run("recorded", func(t *testing.T) {
		s = recorded(t)
		s.sessions = &[]model.SessionRef{}
		t.Cleanup(func() { cleanUp(t, s) })
		ref := launch(t, s, "Reply ok.")
		if err := s.harness.(harness.Stopper).Stop(ref); err != nil {
			t.Fatal(err)
		}
		resumed, err := s.harness.(harness.Resumer).Resume(ref, spec(s, "Reply ok again."))
		if err != nil {
			t.Fatal(err)
		}
		keep(s, resumed)
	})
	got := []string{}
	for _, c := range s.harness.(*Codex).Runner.(*recorder).Calls {
		if len(c.Argv) > 1 && c.Argv[0] == "codex" && c.Argv[1] == "delete" {
			got = append(got, strings.Join(c.Argv, " "))
		}
	}
	if want := []string{"codex delete --force " + (*s.sessions)[0].ID}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestContractCleanupRetriesADeleteOnce(t *testing.T) {
	defer func(d time.Duration) { retryDeleteAfter = d }(retryDeleteAfter)
	retryDeleteAfter = 0
	var s subject
	t.Run("recorded", func(t *testing.T) {
		s = recorded(t)
		s.harness.(*Codex).Runner.(*recorder).Script["codex delete"] = []run.Completed{
			{Returncode: 1, Stderr: "Error: failed to delete session"}, {}}
		s.sessions = &[]model.SessionRef{}
		t.Cleanup(func() { cleanUp(t, s) })
		launch(t, s, "Reply ok.")
	})
	deletes := 0
	for _, c := range s.harness.(*Codex).Runner.(*recorder).Calls {
		if len(c.Argv) > 1 && c.Argv[0] == "codex" && c.Argv[1] == "delete" {
			deletes++
		}
	}
	if deletes != 2 {
		t.Errorf("%d deletes, want 2", deletes)
	}
}
