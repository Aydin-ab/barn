package e2e

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The binary builds from the standard library, go.yaml.in/yaml/v3 and github.com/BurntSushi/toml only. The tests
// also use github.com/santhosh-tekuri/jsonschema/v6.
func TestOnlyTheSettledDependencies(t *testing.T) {
	out := goList(t, "-m", "-f", "{{if not (or .Main .Indirect)}}{{.Path}}{{end}}", "all")
	equal(t, out, []string{"github.com/BurntSushi/toml", "github.com/santhosh-tekuri/jsonschema/v6", "go.yaml.in/yaml/v3"})

	allowed := []string{"github.com/Aydin-ab/barn/", "github.com/BurntSushi/toml", "go.yaml.in/yaml/v3"}
	for _, pkg := range goList(t, "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", "./cmd/barn") {
		if !slices.ContainsFunc(allowed, func(prefix string) bool { return strings.HasPrefix(pkg, prefix) }) {
			t.Errorf("barn depends on %s", pkg)
		}
	}
}

// No package in the binary can open a socket: no net package, and no raw socket call.
func TestNoNetworkPackageOrSocketCall(t *testing.T) {
	for _, pkg := range goList(t, "-deps", "./cmd/barn") {
		if pkg == "net" || strings.HasPrefix(pkg, "net/") {
			t.Errorf("barn depends on %s", pkg)
		}
	}
	for _, dir := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(repo, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, call := range []string{"syscall.Socket", "syscall.Listen", "syscall.Bind", "unix.Socket"} {
				if strings.Contains(string(data), call) {
					t.Errorf("%s calls %s", path, call)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func goList(t *testing.T, args ...string) []string {
	t.Helper()
	cmd := exec.Command("go", append([]string{"list"}, args...)...)
	cmd.Dir = repo
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list %s: %v", strings.Join(args, " "), err)
	}
	return strings.Fields(string(out))
}

// Every command that fails under --json prints the error object on stdout as well as on stderr.
func TestEveryCommandAnswersAnErrorAsJSON(t *testing.T) {
	w := readyWorld(t)
	want := `{"api_version": 1, "error": {"code": "E001", "message": "no task named nope"}}` + "\n"
	for _, argv := range [][]string{
		{"show", "nope"}, {"cd", "nope"}, {"doctor", "nope"}, {"remove", "nope"}, {"start", "nope"}, {"attach", "nope"},
		{"finish", "nope"}, {"reopen", "nope"}, {"reset", "nope"}, {"switch", "nope", "fake:second"},
	} {
		code, out, errOut := w.run(append(argv, "--json")...)
		if code != 1 || out != want || errOut != "barn: E001 no task named nope\n" {
			t.Errorf("%v: got %d %q %q", argv, code, out, errOut)
		}
	}
	code, out, errOut := w.run("--json", "new", "../x")
	if code != 1 || !strings.HasPrefix(out, `{"api_version": 1, "error": {"code": "E011", `) || !strings.HasPrefix(errOut, "barn: E011 ") {
		t.Errorf("new ../x: got %d %q %q", code, out, errOut)
	}
}

// After init and every command but watch, nothing Barn started still runs, and nothing is written
// outside the config, state, cache and tasks folders (the fake harness's own folder and the exec stub's record aside).
func TestNothingRunsOnOrIsWrittenElsewhere(t *testing.T) {
	w := newWorld(t)
	before := snapshot(t, w.root)
	initTasks := w.ok("init")["tasks_dir"].(string)
	if err := os.MkdirAll(w.tasks, 0o755); err != nil {
		t.Fatal(err)
	}
	w.writeConfig("[steps]\nsetup_folder = { shell = 'echo " + w.root + " >/dev/null' }\n" +
		"[events]\n\"*\" = [{ shell = 'test -d " + w.root + "' }]\n")
	w.ok("doctor")
	w.ok("config")
	w.ok("new", "fix-auth", "Fix the login")
	w.ok("new", "other")
	w.ok("list")
	w.ok("show", "fix-auth")
	w.run("cd", "fix-auth")
	w.ok("doctor", "fix-auth")
	w.ok("start", "fix-auth")
	w.ok("status")
	w.ok("accounts", "--refresh")
	w.run("attach", "fix-auth")
	w.ok("switch", "fix-auth", "fake:second")
	w.ok("finish", "fix-auth")
	w.ok("reopen", "fix-auth")
	w.ok("reset", "fix-auth")
	w.ok("events")
	w.ok("remove", "other")
	if slices.Contains(w.kinds(), "barn.handler_failed") {
		t.Fatal("a handler failed")
	}

	allowed := []string{w.config, filepath.Join(w.root, "config.schema.json"), filepath.Join(w.root, "recipe.schema.json"), w.tasks, initTasks, filepath.Join(w.home, ".config"), filepath.Join(w.home, ".local", "state"),
		filepath.Join(w.home, ".cache", "barn"), w.fake, filepath.Join(w.root, "execs")}
	for path, mod := range snapshot(t, w.root) {
		if was, ok := before[path]; ok && was.Equal(mod) {
			continue
		}
		if !slices.ContainsFunc(allowed, func(dir string) bool { return path == dir || strings.HasPrefix(path, dir+"/") }) {
			t.Errorf("barn wrote %s", path)
		}
	}

	out, err := exec.Command("ps", "-A", "-o", "command=").Output()
	if err != nil {
		t.Skip("ps:", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, w.root) {
			t.Errorf("still running: %s", line)
		}
	}
}

func snapshot(t *testing.T, root string) map[string]time.Time {
	t.Helper()
	files := map[string]time.Time{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files[path] = info.ModTime()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// A prompt reaches the session but no file in the state or cache folder and no sidecar.
func TestPromptsAreNotStored(t *testing.T) {
	const marker = "PROMPT-MARKER-7f3a"
	w := readyWorld(t)
	w.writeConfig("[steps]\nstart_message = { shell = 'echo Do it " + marker + "' }\ncontinue_message = { shell = 'echo Carry on " + marker + "' }\n")
	w.ok("new", "fix-auth")
	w.ok("start", "fix-auth", "--no-open")
	w.ok("switch", "fix-auth", "fake:second", "--no-open")
	w.ok("finish", "fix-auth")
	w.ok("accounts")

	equal(t, loads(t, w.read(filepath.Join(w.fake, "sessions", "f0001.json")))["prompts"], []any{"Do it " + marker})
	equal(t, loads(t, w.read(filepath.Join(w.fake, "sessions", "f0002.json")))["prompts"], []any{"Carry on " + marker})

	state := filepath.Join(w.home, ".local", "state")
	cache := filepath.Join(w.home, ".cache", "barn")
	for _, dir := range []string{state, cache} {
		if len(snapshot(t, dir)) == 0 {
			t.Fatalf("nothing in %s", dir)
		}
	}
	var sidecars int
	for _, root := range []string{state, cache, w.tasks} {
		for path := range snapshot(t, root) {
			if root == w.tasks && filepath.Base(path) != ".barn.json" {
				continue
			}
			if root == w.tasks {
				sidecars++
			}
			if strings.Contains(w.read(path), marker) {
				t.Errorf("%s holds the prompt", path)
			}
		}
	}
	equal(t, sidecars, 1)
}

// barn list and barn status with 300 tasks, 60 in progress, and a fresh usage cache. The time is
// logged, not checked: the target is for a developer laptop.
func TestListAndStatusWith300Tasks(t *testing.T) {
	w := readyWorld(t)
	w.writeUsage("work", 42, 10, "allowed")
	w.writeUsage("second", 12, 3, "allowed")
	w.ok("new", "model", "Some text")
	w.ok("start", "model", "--no-open")
	model := filepath.Join(w.tasks, "model")
	taskMD, sidecar := w.read(filepath.Join(model, "TASK.md")), w.read(filepath.Join(model, ".barn.json"))
	if err := os.RemoveAll(model); err != nil {
		t.Fatal(err)
	}
	for i := range 300 {
		dir := filepath.Join(w.tasks, fmt.Sprintf("task-%03d", i))
		w.write(filepath.Join(dir, "TASK.md"), taskMD)
		switch []string{"todo", "done", "in_progress", "todo", "done"}[i%5] {
		case "done":
			w.write(filepath.Join(dir, ".barn.json"), `{"schema_version": 1, "status": "done"}`)
		case "in_progress":
			w.write(filepath.Join(dir, ".barn.json"), sidecar)
		}
	}
	w.ok("accounts")
	equal(t, len(objs(w.ok("list", "--all")["tasks"])), 300)
	equal(t, len(objs(w.ok("status")["in_progress"])), 60)

	for _, argv := range [][]string{{"list"}, {"status"}} {
		var times []time.Duration
		for range 10 {
			start := time.Now()
			if code, _, errOut := w.run(argv...); code != 0 {
				t.Fatal(errOut)
			}
			times = append(times, time.Since(start))
		}
		slices.Sort(times)
		t.Logf("barn %s: median of 10 runs %v (min %v, max %v)", argv[0], (times[4]+times[5])/2, times[0], times[9])
	}
}
