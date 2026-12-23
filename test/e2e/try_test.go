package e2e

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/testutil"
)

type tried struct {
	code           int
	stdout, stderr string
}

// goEnv is GOCACHE and GOMODCACHE from the real home, so try.sh's go build in a scratch home reuses them.
var goEnv = sync.OnceValue(func() []string {
	out, err := exec.Command("go", "env", "GOCACHE", "GOMODCACHE").Output()
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 2 {
		return nil
	}
	return []string{"GOCACHE=" + lines[0], "GOMODCACHE=" + lines[1]}
})

func runTry(t *testing.T, tmp string, args ...string) tried {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("needs sh")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", append([]string{filepath.Join(repo, "scripts", "try.sh")}, args...)...)
	cmd.Env = append(append(os.Environ(), goEnv()...), "TMPDIR="+tmp)
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	_ = cmd.Run()
	return tried{cmd.ProcessState.ExitCode(), out.String(), errOut.String()}
}

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func ended(sidecar map[string]any) []any {
	out := []any{}
	for _, s := range sidecar["sessions"].([]any) {
		out = append(out, s.(map[string]any)["ended"])
	}
	return out
}

func TestTryCheckPasses(t *testing.T) {
	isolated := testutil.Isolated(t)
	tmp := t.TempDir()
	folder := filepath.Join(tmp, "try")
	done := runTry(t, tmp, "--check", folder)
	if done.code != 0 {
		t.Fatal(done.stdout + done.stderr)
	}
	if !strings.Contains(done.stdout, "All steps passed.") {
		t.Fatal(done.stdout)
	}
	if !exists(filepath.Join(folder, "config.toml")) || !exists(filepath.Join(folder, "Tasks", "fix-login", "TASK.md")) {
		t.Fatal("no config or no finished task")
	}
	finished := readJSON(t, filepath.Join(folder, "Tasks", "fix-login", ".barn.json"))
	if got := ended(finished); !reflect.DeepEqual(got, []any{"switched", "stopped"}) || finished["status"] != "done" {
		t.Fatal(got, finished["status"])
	}
	shipping, err := os.ReadFile(filepath.Join(folder, "Tasks", "ship-release", "TASK.md"))
	if err != nil || !strings.Contains(string(shipping), "depends_on:\n- fix-login") {
		t.Fatal(err, string(shipping))
	}
	sidecar := readJSON(t, filepath.Join(folder, "Tasks", "write-notes", ".barn.json"))
	if sidecar["on"] != "fake:second" {
		t.Fatal(sidecar["on"])
	}
	if got := ended(sidecar); !reflect.DeepEqual(got, []any{"switched", nil}) {
		t.Fatal(got)
	}
	if !exists(filepath.Join(folder, "state", "events.jsonl")) {
		t.Fatal("no events.jsonl")
	}
	if !exists(filepath.Join(folder, "cache", "accounts", "fake-demo.json")) {
		t.Fatal("no account cache in the try folder")
	}
	for _, p := range []string{"Tasks", ".config/barn", ".local/state/barn", ".cache/barn"} {
		if exists(filepath.Join(isolated, p)) {
			t.Fatalf("try.sh wrote %s in the home", p)
		}
	}
}

func TestTryRunsAgainOverItsOwnFolder(t *testing.T) {
	testutil.Isolated(t)
	tmp := t.TempDir()
	folder := filepath.Join(tmp, "try")
	if first := runTry(t, tmp, folder); first.code != 0 {
		t.Fatal(first.stderr)
	}
	again := runTry(t, tmp, folder)
	if again.code != 0 {
		t.Fatal(again.stderr)
	}
	if !strings.Contains(again.stdout, "1. barn") {
		t.Fatal(again.stdout)
	}
}

func TestTryRefusesAFolderItDidNotMake(t *testing.T) {
	testutil.Isolated(t)
	tmp := t.TempDir()
	folder := filepath.Join(tmp, "mine")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(folder, "keep.txt")
	if err := os.WriteFile(keep, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if done := runTry(t, tmp, folder); done.code != 1 {
		t.Fatal(done.code, done.stderr)
	}
	if data, err := os.ReadFile(keep); err != nil || string(data) != "keep" {
		t.Fatal(err, string(data))
	}
}
