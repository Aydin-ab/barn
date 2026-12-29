package codex

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/harness/contract"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

// The contract every adapter passes: Codex on its recorded runner, and a real account only when
// BARN_CONTRACT_REAL=codex:<account> is set (never in CI). Isolated clears it, so it's read at load.
var real = os.Getenv("BARN_CONTRACT_REAL")

type subject = contract.Subject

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
	byCommand := map[string]string{"--json": lines(t, "exec_json_stdout"), "resume": lines(t, "exec_resume_json_stdout")}
	r.outputFor = func(argv []string) output { return output{stdout: byCommand[argv[2]]} }
	account := model.Account{Harness: "codex", Name: "work", ConfigDir: filepath.Join(tmp, "codex-home")}
	return subject{Harness: New(map[string]any{}, r, filepath.Join(tmp, "state")), Account: account, Folder: tmp}
}

// RealHarness builds the real subject's adapter for the account on, in its cache folder. The registry
// imports this package, so contract_real_test.go sets it from package codex_test.
var RealHarness func(t *testing.T, on, cacheDir string) (harness.Harness, model.Account)

func realSubject(t *testing.T) subject {
	if !strings.HasPrefix(real, "codex:") {
		t.Skip("BARN_CONTRACT_REAL isn't set to a codex account")
	}
	tmp := filepath.Dir(testutil.Isolated(t))
	h, account := RealHarness(t, real, filepath.Join(tmp, "state"))
	return subject{Harness: h, Account: account, Folder: tmp}
}

var subjects = map[string]func(*testing.T) subject{"codex": recorded, "real": realSubject}

var suite = contract.Suite{Names: []string{"codex", "real"}, Subjects: subjects, CleanUp: cleanUp}

func TestContract(t *testing.T) { contract.Run(t, suite) }

var retryDeleteAfter = 3 * time.Second

// cleanUp ends a case: each session it created is stopped where the adapter declares stop,
// then deleted with codex delete --force, so a real run leaves no session behind.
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
	c, ok := s.Harness.(*Codex)
	if !ok {
		return
	}
	// A session still closing refuses the delete ("failed to delete session"). One retry after 3 s was
	// enough in every real run.
	for _, id := range ids {
		argv := []string{"codex", "delete", "--force", id}
		opts := run.Options{Env: c.EnvFor(s.Account), Timeout: 30 * time.Second}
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

// TestContractCleansUp: a case's launch and the session its resume continued are stopped, then the one id
// deleted once.
func TestContractCleansUp(t *testing.T) {
	var s subject
	t.Run("recorded", func(t *testing.T) {
		s = recorded(t)
		s.Sessions = &[]model.SessionRef{}
		t.Cleanup(func() { cleanUp(t, s) })
		ref := contract.Launch(t, s, "Reply ok.")
		if err := s.Harness.(harness.Stopper).Stop(ref); err != nil {
			t.Fatal(err)
		}
		resumed, err := s.Harness.(harness.Resumer).Resume(ref, contract.Spec(s, "Reply ok again."))
		if err != nil {
			t.Fatal(err)
		}
		contract.Keep(s, resumed)
	})
	got := []string{}
	for _, c := range s.Harness.(*Codex).Runner.(*recorder).Calls {
		if len(c.Argv) > 1 && c.Argv[0] == "codex" && c.Argv[1] == "delete" {
			got = append(got, strings.Join(c.Argv, " "))
		}
	}
	if want := []string{"codex delete --force " + (*s.Sessions)[0].ID}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestContractCleanupRetriesADeleteOnce(t *testing.T) {
	defer func(d time.Duration) { retryDeleteAfter = d }(retryDeleteAfter)
	retryDeleteAfter = 0
	var s subject
	t.Run("recorded", func(t *testing.T) {
		s = recorded(t)
		s.Harness.(*Codex).Runner.(*recorder).Script["codex delete"] = []run.Completed{
			{Returncode: 1, Stderr: "Error: failed to delete session"}, {}}
		s.Sessions = &[]model.SessionRef{}
		t.Cleanup(func() { cleanUp(t, s) })
		contract.Launch(t, s, "Reply ok.")
	})
	deletes := 0
	for _, c := range s.Harness.(*Codex).Runner.(*recorder).Calls {
		if len(c.Argv) > 1 && c.Argv[0] == "codex" && c.Argv[1] == "delete" {
			deletes++
		}
	}
	if deletes != 2 {
		t.Errorf("%d deletes, want 2", deletes)
	}
}
