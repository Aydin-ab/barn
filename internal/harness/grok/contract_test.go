package grok

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/harness/contract"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

// The contract every adapter passes: Grok Build on its recorded runner, and a real account only when
// BARN_CONTRACT_REAL=grok:<account> is set (never in CI). Isolated clears it, so it's read at load.
var real = os.Getenv("BARN_CONTRACT_REAL")

type subject = contract.Subject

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
	return subject{Harness: New(map[string]any{}, runner, filepath.Join(tmp, "state")), Account: account, Folder: tmp}
}

// stopping is a scripted runner whose process ends when Barn signals its group, as a real stop does.
type stopping struct{ *run.ScriptedRunner }

func (r stopping) Signal(pid int, sig syscall.Signal) error {
	r.Running[-pid] = []bool{false}
	return r.ScriptedRunner.Signal(pid, sig)
}

// cleanUp ends a case: each session it created is stopped where the adapter declares stop, and
// its id logged, since Grok Build has no command to delete one.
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
	for _, id := range ids {
		t.Logf("grok session %s is left on %s: Grok Build has no command to delete it", id, s.Account.On())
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
	return subject{Harness: h, Account: account, Folder: tmp}
}

var subjects = map[string]func(*testing.T) subject{"grok": recorded, "real": realSubject}

var suite = contract.Suite{Names: []string{"grok", "real"}, Subjects: subjects, CleanUp: cleanUp}

func TestContract(t *testing.T) { contract.Run(t, suite) }
