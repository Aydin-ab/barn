package testutil

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain(m *testing.M) { os.Exit(Main(m)) }

type fakeM func() int

func (f fakeM) Run() int { return f() }

func appendTo(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

// A pretend real home: a state folder holding an old event log that already names temp folders, as a real one does.
func pretendState(t *testing.T) (string, string) {
	t.Helper()
	state := filepath.Join(t.TempDir(), "state", "barn")
	if err := os.MkdirAll(state, 0o700); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(state, "events.jsonl")
	appendTo(t, log, `{"kind": "task.created", "data": {"path": "/var/folders/x/T/barn-test-old/Tasks/todo/a"}}`+"\n")
	return state, log
}

func TestGuardFailsWhenARunWritesItsScratchFolderIntoTheRealState(t *testing.T) {
	state, log := pretendState(t)
	var out bytes.Buffer
	code := guard([]string{state}, "barn-test-123", fakeM(func() int {
		appendTo(t, log, `{"kind": "task.created", "data": {"path": "/var/folders/x/T/barn-test-123/T/todo/x"}}`+"\n")
		return 0
	}), &out)
	if code == 0 || !strings.Contains(out.String(), log) || !strings.Contains(out.String(), "real home") {
		t.Fatalf("got %d %q", code, out.String())
	}
}

func TestGuardFailsWhenARunMakesARealBarnFolder(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state", "barn")
	var out bytes.Buffer
	code := guard([]string{state}, "barn-test-123", fakeM(func() int {
		if err := os.MkdirAll(filepath.Join(state, "accounts"), 0o700); err != nil {
			t.Fatal(err)
		}
		return 0
	}), &out)
	if code == 0 || !strings.Contains(out.String(), state) {
		t.Fatalf("got %d %q", code, out.String())
	}
}

func TestGuardIgnoresARealBarnRunningAlongside(t *testing.T) {
	state, log := pretendState(t)
	var out bytes.Buffer
	code := guard([]string{state}, "barn-test-123", fakeM(func() int {
		appendTo(t, log, `{"kind": "task.started", "data": {"folder": "/Users/someone/Tasks/in-progress/b"}}`+"\n")
		appendTo(t, filepath.Join(state, "watch.json"), "{}\n")
		return 0
	}), &out)
	if code != 0 || out.Len() != 0 {
		t.Fatalf("got %d %q", code, out.String())
	}
}

func TestGuardKeepsTheRunsFailure(t *testing.T) {
	state, _ := pretendState(t)
	if code := guard([]string{state}, "barn-test-123", fakeM(func() int { return 3 }), &bytes.Buffer{}); code != 3 {
		t.Fatalf("got %d", code)
	}
}

func TestMainPointsHomeAndTempIntoAScratchFolder(t *testing.T) {
	scratch := filepath.Dir(os.Getenv("TMPDIR"))
	if !strings.HasPrefix(filepath.Base(scratch), "barn-test-") {
		t.Fatalf("TMPDIR is %q", os.Getenv("TMPDIR"))
	}
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME"} {
		if !strings.HasPrefix(os.Getenv(name), scratch+string(filepath.Separator)) {
			t.Errorf("%s is %q", name, os.Getenv(name))
		}
	}
	for _, name := range append(Unset, "CODEX_HOME", "GROK_HOME") {
		if _, set := os.LookupEnv(name); set {
			t.Errorf("%s is set", name)
		}
	}
	if dir, _ := os.UserHomeDir(); !strings.HasPrefix(dir, scratch) {
		t.Errorf("UserHomeDir is %q", dir)
	}
	if !strings.HasPrefix(t.TempDir(), scratch) {
		t.Error("t.TempDir is outside the scratch folder")
	}
}

func TestRealBarnFoldersCoverTheAccountsHome(t *testing.T) {
	got := realBarnFolders(map[string]string{"HOME": "/h", "XDG_STATE_HOME": "/x/state", "XDG_CACHE_HOME": "/x/cache"}, "/u")
	for _, want := range []string{"/h/.config/barn", "/h/.local/state/barn", "/h/.cache/barn", "/x/state/barn", "/x/cache/barn",
		"/u/.config/barn", "/u/.local/state/barn", "/u/.cache/barn"} {
		found := false
		for _, g := range got {
			found = found || g == want
		}
		if !found {
			t.Errorf("no %s in %v", want, got)
		}
	}
}

// Every test binary in the module runs under the guard: each package with tests has a TestMain that calls Main.
func TestEveryTestPackageRunsUnderTheGuard(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	guarded := map[string]bool{}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "bin" || d.Name() == "docs") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		dir := filepath.Dir(path)
		if _, seen := guarded[dir]; !seen {
			guarded[dir] = false
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.Contains(data, []byte("func TestMain(m *testing.M)")) && (bytes.Contains(data, []byte("testutil.Main(")) || bytes.Contains(data, []byte("os.Exit(Main(m))"))) {
			guarded[dir] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(guarded) < 20 {
		t.Fatalf("found only %d test packages", len(guarded))
	}
	for dir, ok := range guarded {
		if !ok {
			rel, _ := filepath.Rel(root, dir)
			t.Errorf("%s has tests but no TestMain calling testutil.Main", rel)
		}
	}
}
