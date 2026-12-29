package claudecode

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/harness/contract"
	"github.com/Aydin-ab/barn/internal/harness/fake"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

// The contract every adapter passes: fake on a temp folder, Claude Code on its recorded runner, and a real account only when
// BARN_CONTRACT_REAL=<harness>:<account> is set (never in CI). Isolated clears it, so it's read at load.
var real = os.Getenv("BARN_CONTRACT_REAL")

type subject = contract.Subject

func fakeSubject(t *testing.T) subject {
	tmp := filepath.Dir(testutil.Isolated(t))
	account := model.Account{Harness: "fake", Name: "work", ConfigDir: filepath.Join(tmp, "fake-config")}
	h := fake.New(map[string]any{}, &run.ScriptedRunner{}, filepath.Join(tmp, "state"))
	folder := h.(*fake.FakeHarness).Folder()
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	usage := model.Usage{Windows: []model.UsageWindow{{Name: "weekly", UsedPct: 81, ResetsAt: clock.Now(), Status: "allowed_warning"}}, ReadAt: clock.Now()}
	if err := os.WriteFile(filepath.Join(folder, "usage-work.json"), []byte(model.Dumps(usage.CacheJSON())), 0o644); err != nil {
		t.Fatal(err)
	}
	return subject{Harness: h, Account: account, Folder: tmp}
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
		"ps":                   ok(""), // sessionRunner answers ps
	}}, resumed: f.Get("bg_launch_stdout").(string)}
	account := model.Account{Harness: "claude-code", Name: "work", ConfigDir: filepath.Join(tmp, "claude-config")}
	return subject{Harness: New(map[string]any{}, runner, filepath.Join(tmp, "state")), Account: account, Folder: tmp}
}

// sessionRunner answers as Claude Code does: `claude --bg --resume` of a session that still runs starts a
// copy, and of a stopped one continues it under its own id. `claude agents --json` doesn't list a stopped one,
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

// cleanUp ends a case: each session it created is stopped where the adapter declares stop,
// then removed with claude rm, so a real run leaves no session behind.
func cleanUp(t *testing.T, s subject) {
	sessions := *s.Sessions
	if len(sessions) == 0 {
		return
	}
	if p, err := s.Harness.Probe(s.Account); err == nil && harness.Can(s.Harness, "stop", &p) {
		for i := len(sessions) - 1; i >= 0; i-- {
			if err := s.Harness.(harness.Stopper).Stop(sessions[i]); err != nil {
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
	c, ok := s.Harness.(*ClaudeCode)
	if !ok {
		return
	}
	for _, id := range ids {
		done := c.Runner.Run([]string{"claude", "rm", id}, run.Options{Env: c.EnvFor(s.Account), Timeout: 30 * time.Second})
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
	return subject{Harness: h, Account: account, Folder: tmp}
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

var suite = contract.Suite{Names: []string{"fake", "claude-code", "real"}, Subjects: subjects, CleanUp: cleanUp}

func TestContract(t *testing.T) { contract.Run(t, suite) }

// TestContractCleansUp: a case's launch is stopped, then removed, and refusing to resume it while it runs leaves no
// copy to clean up.
func TestContractCleansUp(t *testing.T) {
	var s subject
	t.Run("recorded", func(t *testing.T) {
		s = recorded(t)
		s.Sessions = &[]model.SessionRef{}
		t.Cleanup(func() { cleanUp(t, s) })
		ref := contract.Launch(t, s, "Count slowly to twenty, one number per line.")
		if _, err := s.Harness.(harness.Resumer).Resume(ref, contract.Spec(s, "Reply ok.")); !errors.Is(err, harness.ErrRunning) {
			t.Fatal(err)
		}
	})
	got := []string{}
	for _, c := range s.Harness.(*ClaudeCode).Runner.(*sessionRunner).Calls {
		if len(c.Argv) > 1 && c.Argv[0] == "claude" && (c.Argv[1] == "stop" || c.Argv[1] == "rm") {
			got = append(got, strings.Join(c.Argv, " "))
		}
	}
	refs := *s.Sessions
	want := []string{"claude stop " + refs[0].ID, "claude rm " + refs[0].ID}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
