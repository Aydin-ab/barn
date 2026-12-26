package claudecode

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/harness/fake"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

// The contract every adapter passes: fake on a temp folder, Claude Code on its recorded runner, and a real account only when
// BARN_CONTRACT_REAL=<harness>:<account> is set (never in CI). Isolated clears it, so it's read at load.
var real = os.Getenv("BARN_CONTRACT_REAL")

type subject struct {
	harness  harness.Harness
	account  model.Account
	folder   string
	sessions *[]model.SessionRef
}

func fakeSubject(t *testing.T) subject {
	tmp := filepath.Dir(testutil.Isolated(t))
	account := model.Account{Harness: "fake", Name: "work", ConfigDir: filepath.Join(tmp, "fake-config")}
	h := fake.New(map[string]any{}, &run.ScriptedRunner{}, filepath.Join(tmp, "state"))
	folder := h.(*fake.FakeHarness).Folder()
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	usage := model.Usage{Windows: []model.UsageWindow{{Name: "weekly", UsedPct: 81, ResetsAt: clock.Now(), Status: "allowed_warning"}}, ReadAt: clock.Now()}
	event := model.Event{Kind: "harness.limit", Source: "fake", At: clock.Now().Add(time.Minute), Account: account.On()}
	for name, text := range map[string]string{
		"usage-work.json":   model.Dumps(usage.CacheJSON()),
		"events-work.jsonl": model.Dumps(event.ToDict()) + "\n",
	} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return subject{h, account, tmp, nil}
}

func recorded(t *testing.T) subject {
	tmp := filepath.Dir(testutil.Isolated(t))
	f := fixtures(t)
	runner := &sessionRunner{ScriptedRunner: &run.ScriptedRunner{Script: map[string][]run.Completed{
		"claude --version":     ok("2.1.352 (Claude Code)\n"),
		"claude auth status":   ok(model.Dumps(f.Get("auth_status_json"))),
		"claude --bg":          ok(f.Get("bg_launch_stdout").(string)),
		"claude --bg --resume": ok(f.Get("bg_resume_running_stdout").(string)),
		"claude agents --json": ok(model.Dumps(f.Get("agents_json"))),
		"claude stop":          ok(f.Get("stop_stdout").(string)),
		"claude rm":            ok(f.Get("rm_stdout").(string)),
		"claude -p":            ok(model.Dumps(f.Get("rate_limit_event")) + "\n"),
	}}, resumed: f.Get("bg_launch_stdout").(string)}
	account := model.Account{Harness: "claude-code", Name: "work", ConfigDir: filepath.Join(tmp, "claude-config")}
	return subject{New(map[string]any{}, runner, filepath.Join(tmp, "state")), account, tmp, nil}
}

// sessionRunner answers as Claude Code does: `claude --bg --resume` of a session that still runs starts a
// copy, and of a stopped one continues it under its own id; `claude agents --json` doesn't list a stopped one,
// and ps finds its process until the stop.
type sessionRunner struct {
	*run.ScriptedRunner
	resumed string
	stopped bool
}

func (r *sessionRunner) Run(argv []string, opts run.Options) run.Completed {
	done := r.ScriptedRunner.Run(argv, opts)
	switch {
	case len(argv) > 1 && argv[1] == "stop":
		r.stopped = true
	case len(argv) > 1 && argv[1] == "agents" && r.stopped:
		return run.Completed{Argv: argv, Stdout: "[]"}
	case argv[0] == "ps" && r.stopped:
		return run.Completed{Argv: argv, Returncode: 1}
	case argv[0] == "ps":
		return run.Completed{Argv: argv, Stdout: "Sat Dec 19 11:30:00 2026\n"}
	case len(argv) > 2 && argv[1] == "--bg" && argv[2] == "--resume" && r.stopped:
		r.stopped = false
		return run.Completed{Argv: argv, Stdout: r.resumed}
	case len(argv) > 1 && argv[1] == "--bg":
		r.stopped = false
	}
	return done
}

// keep records a session the case created: a launch, a resume or a copy.
func keep(s subject, ref model.SessionRef) {
	*s.sessions = append(*s.sessions, ref)
}

// cleanUp ends a case: each session it created is stopped where the adapter declares stop,
// then removed with claude rm, so a real run leaves no session behind.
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
	c, ok := s.harness.(*ClaudeCode)
	if !ok {
		return
	}
	for _, id := range ids {
		done := c.Runner.Run([]string{"claude", "rm", id}, run.Options{Env: c.EnvFor(s.account), Timeout: 30 * time.Second})
		if done.Returncode != 0 {
			t.Logf("claude rm %s: exit %d: %s", id, done.Returncode, strings.TrimSpace(done.Stderr+done.Stdout))
		}
	}
}

// RealHarness builds the real subject's adapter for the account on, in its cache folder. The registry
// imports this package, so contract_real_test.go sets it from package claudecode_test.
var RealHarness func(t *testing.T, on, cacheDir string) (harness.Harness, model.Account)

func realSubject(t *testing.T) subject {
	if !strings.HasPrefix(real, "claude-code:") {
		t.Skip("BARN_CONTRACT_REAL isn't set to a claude-code account")
	}
	tmp := filepath.Dir(testutil.Isolated(t))
	h, account := RealHarness(t, real, filepath.Join(tmp, "state"))
	return subject{h, account, tmp, nil}
}

// TestRealSubjectOnlyForAClaudeCodeAccount swaps in a RealHarness that only fails, so another harness's
// account never reaches the real config.
func TestRealSubjectOnlyForAClaudeCodeAccount(t *testing.T) {
	saved, savedHarness := real, RealHarness
	t.Cleanup(func() { real, RealHarness = saved, savedHarness })
	RealHarness = func(t *testing.T, on, cacheDir string) (harness.Harness, model.Account) {
		t.Errorf("built the real subject for %q", on)
		t.SkipNow()
		return nil, model.Account{}
	}
	for _, on := range []string{"codex:work", "grok-build:work", "fake:work"} {
		real = on
		t.Run(on, func(t *testing.T) {
			realSubject(t)
			t.Error("not skipped")
		})
	}
}

var subjects = map[string]func(*testing.T) subject{"fake": fakeSubject, "claude-code": recorded, "real": realSubject}

func eachSubject(t *testing.T, check func(*testing.T, subject)) {
	for _, name := range []string{"fake", "claude-code", "real"} {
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

// TestContractCleansUp: a case's launch and the copy its resume started are both stopped, then removed.
func TestContractCleansUp(t *testing.T) {
	var s subject
	t.Run("recorded", func(t *testing.T) {
		s = recorded(t)
		s.sessions = &[]model.SessionRef{}
		t.Cleanup(func() { cleanUp(t, s) })
		ref := launch(t, s, "Count slowly to twenty, one number per line.")
		resumed, err := s.harness.(harness.Resumer).Resume(ref, spec(s, "Reply ok."))
		if err != nil {
			t.Fatal(err)
		}
		keep(s, resumed)
		if resumed.ID == ref.ID {
			t.Fatalf("resumed a running session as %s, want a copy", resumed.ID)
		}
	})
	got := []string{}
	for _, c := range s.harness.(*ClaudeCode).Runner.(*sessionRunner).Calls {
		if len(c.Argv) > 1 && c.Argv[0] == "claude" && (c.Argv[1] == "stop" || c.Argv[1] == "rm") {
			got = append(got, strings.Join(c.Argv, " "))
		}
	}
	refs := *s.sessions
	want := []string{"claude stop " + refs[1].ID, "claude stop " + refs[0].ID, "claude rm " + refs[0].ID, "claude rm " + refs[1].ID}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
