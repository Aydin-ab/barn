// Package e2e runs whole flows through the barn binary, as a user would type them, on the fake harness only.
package e2e

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/testutil"
)

var (
	fixedNow  = time.Date(2026, 12, 18, 23, 0, 0, 0, time.FixedZone("", 3600))
	reset5h   = time.Date(2026, 12, 19, 2, 0, 0, 0, time.FixedZone("", 3600))
	resetWeek = time.Date(2026, 12, 24, 10, 0, 0, 0, time.FixedZone("", 3600))

	repo string
	barn string
	path string
)

// TestMain builds barn once, with -tags e2e so BARN_E2E_NOW fixes its clock, and runs the tests under
// testutil.Main's home guard. Go's own caches stay where they are, so the build in the scratch home reuses them.
func TestMain(m *testing.M) {
	if err := pinGoEnv(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(testutil.Main(built{m}))
}

type built struct{ m *testing.M }

func (b built) Run() int {
	var err error
	if repo, err = filepath.Abs(filepath.Join("..", "..")); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	bin, err := os.MkdirTemp("", "barn-e2e-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(bin)
	barn = filepath.Join(bin, "barn")
	build := exec.Command("go", "build", "-tags", "e2e", "-o", barn, "./cmd/barn")
	build.Dir = repo
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "go build: %v\n%s", err, out)
		return 1
	}
	path = pathWithoutClaude()
	return b.m.Run()
}

// pinGoEnv sets GOCACHE, GOMODCACHE, GOPATH and GOENV to what go resolves from the real home.
func pinGoEnv() error {
	names := []string{"GOCACHE", "GOMODCACHE", "GOPATH", "GOENV"}
	out, err := exec.Command("go", append([]string{"env"}, names...)...).Output()
	if err != nil {
		return fmt.Errorf("go env: %w", err)
	}
	values := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(values) != len(names) {
		return fmt.Errorf("go env: %q", out)
	}
	for i, name := range names {
		os.Setenv(name, values[i])
	}
	return nil
}

// pathWithoutClaude is PATH less every folder that has a claude, so init and doctor see no Claude Code.
func pathWithoutClaude() string {
	var kept []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if info, err := os.Stat(filepath.Join(dir, "claude")); err == nil && !info.IsDir() {
			continue
		}
		kept = append(kept, dir)
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

// world is one user's machine in a temp folder: the config, the tasks folder, the fake harness's folder,
// and every exec, which a python3 stub on PATH records instead of running.
type world struct {
	t      *testing.T
	root   string
	home   string
	config string
	tasks  string
	fake   string
	stubs  string
	now    time.Time
}

func newWorld(t *testing.T) *world {
	root := t.TempDir()
	w := &world{
		t:      t,
		root:   root,
		home:   filepath.Join(root, "home"),
		config: filepath.Join(root, "barn.toml"),
		tasks:  filepath.Join(root, "Tasks"),
		fake:   filepath.Join(root, "fake"),
		stubs:  filepath.Join(root, "stubs"),
		now:    fixedNow,
	}
	for _, dir := range []string{w.home, w.stubs} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	stub := "#!/bin/sh\n{ for a in \"$@\"; do printf '%s\\0' \"$a\"; done; printf '\\036'; } >>'" +
		filepath.Join(root, "execs") + "'\n"
	if err := os.WriteFile(filepath.Join(w.stubs, "python3"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	return w
}

func readyWorld(t *testing.T) *world {
	w := newWorld(t)
	w.writeConfig("")
	for _, status := range []string{"todo", "in-progress", "done"} {
		if err := os.MkdirAll(filepath.Join(w.tasks, status), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

func (w *world) writeConfig(extra string) {
	w.write(w.config, fmt.Sprintf("tasks_dir = %q\ndefault_account = \"fake:work\"\n[accounts.fake]\nwork = %q\nsecond = %q\n",
		w.tasks, filepath.Join(w.root, "acct-work"), filepath.Join(w.root, "acct-second"))+extra)
}

func (w *world) write(path, text string) {
	w.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) read(path string) string {
	w.t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		w.t.Fatal(err)
	}
	return string(data)
}

func (w *world) env() []string {
	return []string{
		"HOME=" + w.home,
		"XDG_CONFIG_HOME=" + filepath.Join(w.home, ".config"),
		"XDG_STATE_HOME=" + filepath.Join(w.home, ".local", "state"),
		"XDG_CACHE_HOME=" + filepath.Join(w.home, ".cache"),
		"BARN_CONFIG=" + w.config,
		"BARN_FAKE_DIR=" + w.fake,
		"BARN_E2E_NOW=" + w.now.Format(time.RFC3339Nano),
		"PATH=" + w.stubs + string(os.PathListSeparator) + path,
		"TMPDIR=" + w.root,
	}
}

func (w *world) run(argv ...string) (int, string, string) {
	w.t.Helper()
	cmd := exec.Command(barn, argv...)
	cmd.Env = w.env()
	cmd.Dir = w.root
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		w.t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), out.String(), errOut.String()
}

func (w *world) ok(argv ...string) map[string]any {
	w.t.Helper()
	code, out, errOut := w.run(append(argv, "--json")...)
	if code != 0 {
		w.t.Fatalf("barn %s: exit %d: %s", strings.Join(argv, " "), code, errOut)
	}
	data := loads(w.t, out)
	if data["api_version"] != 1.0 {
		w.t.Fatalf("api_version: %s", out)
	}
	return data
}

func (w *world) fails(code string, argv ...string) string {
	w.t.Helper()
	exit, out, errOut := w.run(argv...)
	if exit != 1 || out != "" {
		w.t.Fatalf("barn %s: exit %d, stdout %q", strings.Join(argv, " "), exit, out)
	}
	if !strings.HasPrefix(errOut, "barn: "+code+" ") {
		w.t.Fatalf("barn %s: %q", strings.Join(argv, " "), errOut)
	}
	return errOut
}

// events reads the log through barn events, filtered by pairs of flag and value.
func (w *world) events(filters ...string) []map[string]any {
	w.t.Helper()
	argv := []string{"events", "--tail", "100"}
	for i := 0; i < len(filters); i += 2 {
		argv = append(argv, "--"+filters[i], filters[i+1])
	}
	return objs(w.ok(argv...)["events"])
}

func (w *world) kinds() []string {
	var kinds []string
	for _, e := range w.events() {
		kinds = append(kinds, e["kind"].(string))
	}
	return kinds
}

func (w *world) execs() [][]string {
	data, err := os.ReadFile(filepath.Join(w.root, "execs"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		w.t.Fatal(err)
	}
	var execs [][]string
	for _, record := range strings.Split(strings.TrimSuffix(string(data), "\x1e"), "\x1e") {
		argv := append([]string{"python3"}, strings.Split(record, "\x00")...)
		execs = append(execs, argv[:len(argv)-1])
	}
	return execs
}

func (w *world) writeUsage(account string, fiveHour, weekly float64, status string) {
	usage := map[string]any{
		"windows": []any{
			map[string]any{"name": "5-hour", "used_pct": fiveHour, "resets_at": iso(reset5h), "status": status},
			map[string]any{"name": "weekly", "used_pct": weekly, "resets_at": iso(resetWeek), "status": "allowed"},
		},
		"read_at": iso(w.now),
	}
	w.write(filepath.Join(w.fake, "usage-"+account+".json"), dumps(w.t, usage))
}

// writeLimit is the fake raising harness.limit for the 5-hour window at 100%, a minute ago.
func (w *world) writeLimit(account string) {
	w.writeUsage(account, 100, 40, "rejected")
	event := map[string]any{
		"schema_version": 1,
		"kind":           "harness.limit",
		"source":         "fake",
		"at":             iso(w.now.Add(-time.Minute)),
		"task":           nil,
		"account":        "fake:" + account,
		"data":           map[string]any{"window": "5-hour", "used_pct": 100.0, "resets_at": iso(reset5h), "status": "rejected"},
	}
	w.write(filepath.Join(w.fake, "events-"+account+".jsonl"), dumps(w.t, event)+"\n")
}

func (w *world) taskOf(name string) map[string]any {
	w.t.Helper()
	return obj(w.ok("show", name)["task"])
}

func iso(at time.Time) string { return at.Format("2006-01-02T15:04:05-07:00") }

func dumps(t *testing.T, v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func loads(t *testing.T, text string) map[string]any {
	t.Helper()
	var data map[string]any
	if err := json.Unmarshal([]byte(text), &data); err != nil {
		t.Fatalf("%v: %q", err, text)
	}
	return data
}

func obj(v any) map[string]any { m, _ := v.(map[string]any); return m }

func objs(v any) []map[string]any {
	var out []map[string]any
	for _, item := range v.([]any) {
		out = append(out, obj(item))
	}
	return out
}

func column(items []map[string]any, key string) []any {
	out := []any{}
	for _, item := range items {
		out = append(out, item[key])
	}
	return out
}

func equal(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// 1. Init

func TestInitThenDoctorPasses(t *testing.T) {
	w := newWorld(t)
	if exists(w.config) {
		t.Fatal("config exists")
	}
	data := w.ok("init")
	equal(t, data["config"], w.config)
	tasks := data["tasks_dir"].(string)
	if !strings.HasPrefix(tasks, w.root+"/") {
		t.Fatal(tasks)
	}
	if !isDir(tasks) {
		t.Fatal(tasks)
	}
	for _, c := range objs(w.ok("doctor")["checks"]) {
		if c["ok"] != true {
			t.Fatal(c)
		}
	}
	if code, _, _ := w.run("doctor"); code != 0 {
		t.Fatal(code)
	}
	if wrote := w.ok("init")["wrote"].([]any); slices.Contains(wrote, any(w.config)) || len(wrote) != 2 {
		t.Fatal(wrote)
	}
}

func TestDoctorPassesWithFakeAccounts(t *testing.T) {
	w := readyWorld(t)
	checks := objs(w.ok("doctor")["checks"])
	for _, c := range checks {
		if c["ok"] != true {
			t.Fatal(c)
		}
	}
	names := column(checks, "name")
	for _, name := range []string{"account fake:work", "account fake:second", "tasks valid"} {
		if !slices.Contains(names, any(name)) {
			t.Fatal(name, names)
		}
	}
}

// 2. Tasks

func TestTaskCommands(t *testing.T) {
	w := readyWorld(t)
	task := obj(w.ok("new", "fix-auth", "Fix the login", "--priority", "high", "--due", "2026-12-24")["task"])
	equal(t, []any{task["priority"], task["due"]}, []any{"high", "2026-12-24"})
	task = obj(w.ok("new", "fix-docs", "--from", "https://example.com/issue/7", "--type", "writing")["task"])
	equal(t, task["type"], "writing")
	equal(t, obj(w.ok("show", "fix-docs")["meta"])["source"], "https://example.com/issue/7")
	w.fails("E003", "new", "fix-auth")

	equal(t, column(objs(w.ok("list")["tasks"]), "name"), []any{"fix-auth", "fix-docs"})
	_, out, _ := w.run("ls")
	equal(t, strings.Fields(strings.Split(out, "\n")[0]), []string{"Task", "Status", "Priority", "Due", "Waiting", "on"})

	shown := w.ok("show", "fix-a")
	task = obj(shown["task"])
	equal(t, []any{task["status"], task["created"]}, []any{"todo", "2026-12-18"})
	if !strings.Contains(shown["body"].(string), "Fix the login") {
		t.Fatal(shown["body"])
	}
	w.fails("E002", "show", "fix")

	dir := filepath.Join(w.tasks, "fix-auth")
	code, out, errOut := w.run("cd", "fix-auth")
	equal(t, []any{code, out, errOut}, []any{0, dir + "\n", ""})
	if isDir(filepath.Join(dir, "refs")) {
		t.Fatal("refs was made")
	}

	equal(t, w.ok("validate")["results"], []any{
		map[string]any{"task": "fix-auth", "problems": []any{}},
		map[string]any{"task": "fix-docs", "problems": []any{}},
	})
	code, out, errOut = w.run("validate", "fix-auth")
	equal(t, []any{code, out, errOut}, []any{0, "fix-auth is valid.\n", ""})

	w.fails("E001", "rm", "fix-d")
	if !isDir(filepath.Join(w.tasks, "fix-docs")) {
		t.Fatal("rm removed a prefix match")
	}
	equal(t, obj(w.ok("rm", "fix-docs")["task"])["name"], "fix-docs")
	if exists(filepath.Join(w.tasks, "fix-docs")) {
		t.Fatal("fix-docs is still there")
	}

	w.ok("new", "deploy")
	taskMD := filepath.Join(w.tasks, "deploy", "TASK.md")
	w.write(taskMD, strings.Replace(w.read(taskMD), "---\n", "---\ndepends_on: [fix-auth]\n", 1))
	tasks := objs(w.ok("list")["tasks"])
	equal(t, tasks[len(tasks)-1]["waiting_on"], []any{"fix-auth"})
	if errOut := w.fails("E012", "rm", "fix-auth"); !strings.Contains(errOut, "E012 other tasks depend on fix-auth") {
		t.Fatal(errOut)
	}
	w.ok("rm", "fix-auth", "-f")
	equal(t, column(w.events("kind", "task.removed"), "task"), []any{"fix-docs", "fix-auth"})
	equal(t, column(w.events("kind", "task.created"), "task"), []any{"fix-auth", "fix-docs", "deploy"})
}

func TestValidateFailsOnABrokenTask(t *testing.T) {
	w := readyWorld(t)
	w.ok("new", "broken")
	taskMD := filepath.Join(w.tasks, "broken", "TASK.md")
	w.write(taskMD, strings.Replace(w.read(taskMD), "priority: medium", "priority: urgent", -1))
	code, out, _ := w.run("validate")
	if code != 1 || !strings.Contains(out, "broken: error:") {
		t.Fatal(code, out)
	}
}

// 3. Lifecycle

func TestLifecycle(t *testing.T) {
	w := readyWorld(t)
	w.ok("new", "fix-auth")
	started := obj(w.ok("start", "fix-auth", "--no-open")["task"])
	equal(t, []any{started["status"], started["account"], started["session"]}, []any{"in-progress", "fake:work", "f0001"})
	equal(t, len(w.execs()), 0)
	session := loads(t, w.read(filepath.Join(w.fake, "sessions", "f0001.json")))
	equal(t, session["prompts"], []any{"Do the task in TASK.md at " + filepath.Join(w.tasks, "fix-auth") + "."})

	w.now = fixedNow.Add(2*time.Hour + 5*time.Minute)
	rows := objs(w.ok("status")["in_progress"])
	equal(t, len(rows), 1)
	row := rows[0]
	equal(t, []any{row["name"], row["account"], row["session"], row["since"]}, []any{"fix-auth", "fake:work", "f0001", float64(2*3600 + 5*60)})
	if _, out, _ := w.run("status"); !strings.Contains(out, "2h 05m") {
		t.Fatal(out)
	}

	code, out, errOut := w.run("attach", "fix")
	equal(t, []any{code, out, errOut}, []any{0, "", ""})
	execs := w.execs()
	equal(t, execs[len(execs)-1][len(execs[len(execs)-1])-1], "print('attached f0001')")

	equal(t, obj(w.ok("finish", "fix-auth")["task"])["status"], "done")
	equal(t, objs(w.ok("status")["done"])[0]["name"], "fix-auth")
	equal(t, column(objs(w.ok("show", "fix-auth")["sessions"]), "ended"), []any{"stopped"})
	finished := w.events("kind", "task.finished")
	equal(t, len(finished), 1)
	equal(t, obj(finished[0]["data"])["stopped"], true)

	reopened := obj(w.ok("reopen", "fix-auth", "--no-open")["task"])
	equal(t, []any{reopened["status"], reopened["account"]}, []any{"in-progress", "fake:work"})
	sessions := objs(w.ok("show", "fix-auth")["sessions"])
	equal(t, []any{column(sessions, "id"), column(sessions, "ended")}, []any{[]any{"f0001"}, []any{nil}})

	equal(t, obj(w.ok("reset", "fix-auth")["task"])["status"], "todo")
	equal(t, objs(w.ok("status")["todo"])[0]["name"], "fix-auth")
	equal(t, column(objs(w.ok("show", "fix-auth")["sessions"]), "ended"), []any{"stopped"})
	resets := w.events("kind", "task.reset")
	equal(t, len(resets), 1)
	equal(t, obj(resets[0]["data"])["stopped"], true)

	equal(t, w.kinds(), []string{"task.created", "task.started", "task.finished", "task.reopened", "task.reset"})
	startedEvents := w.events("kind", "task.started")
	equal(t, len(startedEvents), 1)
	equal(t, startedEvents[0]["account"], "fake:work")
	doing := filepath.Join(w.tasks, "fix-auth")
	equal(t, startedEvents[0]["data"], map[string]any{"folder": doing, "session": "f0001", "path": doing})
	equal(t, len(w.execs()), 1)
}

func TestStartOpensByDefault(t *testing.T) {
	w := readyWorld(t)
	w.ok("new", "fix-auth")
	if code, _, errOut := w.run("start", "fix-auth"); code != 0 {
		t.Fatal(errOut)
	}
	execs := w.execs()
	equal(t, len(execs), 1)
	equal(t, execs[0][len(execs[0])-1], "print('attached f0001')")
}

// stopSession marks a fake session stopped, as a reboot would.
func stopSession(t *testing.T, w *world, id string) {
	t.Helper()
	path := filepath.Join(w.fake, "sessions", id+".json")
	session := loads(t, w.read(path))
	session["state"] = "stopped"
	data, err := json.Marshal(session)
	if err != nil {
		t.Fatal(err)
	}
	w.write(path, string(data))
}

// barn restore resumes a session that stopped, as a reboot leaves it, keeps the task in progress, and leaves a
// running one alone.
func TestRestore(t *testing.T) {
	w := readyWorld(t)
	w.ok("new", "fix-auth")
	w.ok("start", "fix-auth", "--no-open")
	path := filepath.Join(w.fake, "sessions", "f0001.json")
	stopSession(t, w, "f0001")
	if _, out, _ := w.run("status"); !strings.Contains(out, "fix-auth (stopped)") {
		t.Errorf("the dashboard doesn't mark the stopped session:\n%s", out)
	}
	equal(t, objs(w.ok("status")["in_progress"])[0]["running"], false)

	code, out, errOut := w.run("restore")
	equal(t, []any{code, out, errOut}, []any{0, "Restored fix-auth on fake:work (session f0001).\n", ""})
	if _, out, _ := w.run("status"); strings.Contains(out, "(stopped)") {
		t.Errorf("still marked after restore:\n%s", out)
	}
	equal(t, loads(t, w.read(path))["state"], "running")
	equal(t, w.taskOf("fix-auth")["status"], "in-progress")
	equal(t, len(w.events("kind", "task.restored")), 1)
	equal(t, w.execs(), [][]string(nil))

	code, out, _ = w.run("restore")
	equal(t, []any{code, out}, []any{0, "Nothing to restore.\n"})
}

// barn switch keeps the task in progress and its folder, stops the old session and launches on the target.
func TestSwitch(t *testing.T) {
	w := readyWorld(t)
	w.ok("new", "fix-auth")
	w.ok("start", "fix-auth", "--no-open")
	doing := filepath.Join(w.tasks, "fix-auth")

	code, _, errOut := w.run("switch", "fix-auth", "fake:second")
	equal(t, []any{code, errOut}, []any{0, ""})
	execs := w.execs()
	equal(t, len(execs), 1)
	equal(t, execs[0][len(execs[0])-1], "print('attached f0002')")

	task := w.taskOf("fix-auth")
	equal(t, []any{task["status"], task["account"], task["session"], task["folder"]},
		[]any{"in-progress", "fake:second", "f0002", doing})
	sessions := objs(w.ok("show", "fix-auth")["sessions"])
	equal(t, []any{column(sessions, "id"), column(sessions, "ended")}, []any{[]any{"f0001", "f0002"}, []any{"switched", nil}})
	equal(t, loads(t, w.read(filepath.Join(w.fake, "sessions", "f0001.json")))["state"], "stopped")
	second := loads(t, w.read(filepath.Join(w.fake, "sessions", "f0002.json")))
	equal(t, []any{second["account"], second["folder"], second["state"]}, []any{"second", doing, "running"})

	switched := w.events("kind", "task.switched")
	equal(t, len(switched), 1)
	equal(t, switched[0]["data"], map[string]any{"from": "fake:work", "to": "fake:second", "session": "f0002", "previous_session": "f0001", "path": doing})

	equal(t, obj(w.ok("switch", "fix-auth", "fake:work")["task"])["account"], "fake:work")
	equal(t, len(w.execs()), 1)
	w.fails("E007", "switch", "fix-auth", "fake:nobody")
	equal(t, w.taskOf("fix-auth")["account"], "fake:work")
}

// 4. Steps and event handlers

func TestSteps(t *testing.T) {
	w := readyWorld(t)
	worktree := filepath.Join(w.root, "worktree")
	finishedLog := filepath.Join(w.root, "finished.log")
	w.ok("new", "fix-auth")
	w.ok("new", "later")

	w.writeConfig("[steps]\nlaunch = { shell = 'echo too busy >&2; exit 3' }\n")
	if errOut := w.fails("E009", "start", "fix-auth", "--no-open"); !strings.Contains(errOut, "too busy") {
		t.Fatal(errOut)
	}
	equal(t, w.taskOf("fix-auth")["status"], "todo")

	w.writeConfig("[steps]\n" +
		"setup = { shell = 'mkdir -p " + worktree + " && echo $BARN_STEP >&2 && echo " + worktree + "' }\n" +
		"finish = { shell = 'echo tests fail >&2; exit 1' }\n" +
		"[events]\n" +
		"\"task.finished\" = [{ shell = 'echo \"$BARN_TASK $BARN_EVENT\" >> " + finishedLog + "' }]\n")
	started := obj(w.ok("start", "fix-auth", "--no-open")["task"])
	equal(t, started["folder"], worktree)
	equal(t, loads(t, w.read(filepath.Join(w.fake, "sessions", "f0001.json")))["folder"], worktree)

	if errOut := w.fails("E009", "finish", "fix-auth"); !strings.Contains(errOut, "tests fail") {
		t.Fatal(errOut)
	}
	equal(t, w.taskOf("fix-auth")["status"], "in-progress")
	if exists(finishedLog) {
		t.Fatal("the finished handler ran")
	}

	code, out, errOut := w.run("finish", "fix-auth", "--force", "--json")
	if code != 0 || obj(loads(t, out)["task"])["status"] != "done" {
		t.Fatal(code, out, errOut)
	}
	if !strings.Contains(errOut, "finishing anyway (--force)") {
		t.Fatal(errOut)
	}
	equal(t, w.read(finishedLog), "fix-auth task.finished\n")
	if slices.Contains(w.kinds(), "barn.handler_failed") {
		t.Fatal("a handler failed")
	}
}

func TestAFailingEventHandlerWarnsAndIsLogged(t *testing.T) {
	w := readyWorld(t)
	w.writeConfig("[events]\n\"task.created\" = [{ shell = \"printf 'first\\\\nbad\\\\033[2Jline\\\\n' >&2; exit 5\" }]\n")
	code, out, errOut := w.run("new", "fix-auth", "--json")
	if code != 0 || obj(loads(t, out)["task"])["name"] != "fix-auth" {
		t.Fatal(code, out, errOut)
	}
	equal(t, errOut, "barn: warning: events.\"task.created\"[0] (shell) failed: bad?[2Jline\n")
	failed := w.events("kind", "barn.handler_failed")
	equal(t, len(failed), 1)
	equal(t, failed[0]["data"], map[string]any{"handler": `events."task.created"[0] (shell)`, "event": "task.created", "exit": 5.0})
}

// 5. Accounts and limits

func TestAccountsAndLimits(t *testing.T) {
	w := readyWorld(t)
	w.writeUsage("work", 42, 10, "allowed")
	byOn := map[string]map[string]any{}
	for _, a := range objs(w.ok("accounts")["accounts"]) {
		byOn[a["account"].(string)] = a
	}
	equal(t, len(byOn), 2)
	work, second := byOn["fake:work"], byOn["fake:second"]
	if work == nil || second == nil {
		t.Fatal(byOn)
	}
	equal(t, []any{work["signed_in"], work["at_limit"]}, []any{true, false})
	windows := objs(obj(work["usage"])["windows"])
	equal(t, []any{column(windows, "name"), column(windows, "used_pct")}, []any{[]any{"5-hour", "weekly"}, []any{42.0, 10.0}})
	equal(t, second["usage"], nil)

	w.writeLimit("work")
	accounts := objs(w.ok("accounts")["accounts"])
	equal(t, objs(obj(accounts[1]["usage"])["windows"])[0]["used_pct"], 42.0)
	for _, a := range objs(w.ok("accounts", "--refresh")["accounts"]) {
		if a["account"] == "fake:work" {
			equal(t, a["at_limit"], true)
		}
	}
	if _, out, _ := w.run("accounts"); !strings.Contains(out, "at limit") {
		t.Fatal(out)
	}

	raised := objs(w.ok("watch", "--once")["events"])
	equal(t, len(raised), 1)
	equal(t, []any{raised[0]["kind"], raised[0]["account"]}, []any{"harness.limit", "fake:work"})
	data := obj(raised[0]["data"])
	equal(t, []any{data["window"], data["used_pct"]}, []any{"5-hour", 100.0})
	equal(t, column(w.events("kind", "harness.limit"), "account"), []any{"fake:work"})

	w.now = fixedNow.Add(16 * time.Minute)
	w.writeLimit("work")
	equal(t, w.ok("watch", "--once")["events"], []any{})
	code, out, errOut := w.run("watch", "--once")
	equal(t, []any{code, out, errOut}, []any{0, "No new events.\n", ""})
	equal(t, len(w.events("kind", "harness.limit")), 1)
}

// Three tasks in progress, each with its account and run time, and the work account at 72% of its 5-hour window.
func TestDashboardShowsThreeTasksAndTheUsage(t *testing.T) {
	w := readyWorld(t)
	w.writeUsage("work", 72, 10, "allowed")
	for _, task := range []string{"fix-auth", "write-docs", "market-scan"} {
		w.ok("new", task)
	}
	w.ok("start", "fix-auth", "--no-open")
	w.ok("start", "write-docs", "--account", "fake:second", "--no-open")
	w.now = fixedNow.Add(30 * time.Minute)
	w.ok("start", "market-scan", "--no-open")
	w.now = fixedNow.Add(2 * time.Hour)

	rows := objs(w.ok("status")["in_progress"])
	equal(t, []any{column(rows, "name"), column(rows, "account")},
		[]any{[]any{"fix-auth", "write-docs", "market-scan"}, []any{"fake:work", "fake:second", "fake:work"}})
	code, out, _ := w.run()
	if code != 0 {
		t.Fatal(code)
	}
	for _, want := range []string{"fix-auth", "write-docs", "market-scan", "2h 00m", "1h 30m", "72% · "} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}

// With on_limit set, both tasks on the account at its limit move at once; without it nothing moves and
// Accounts says at limit.
func TestALimitMovesEveryTaskOnlyWhenOnLimitIsSet(t *testing.T) {
	w := readyWorld(t)
	w.writeConfig("[watch]\nauto = false\n[steps]\non_limit = { switch_to = \"fake:second\" }\n")
	w.ok("new", "fix-auth")
	w.ok("new", "write-docs")
	w.ok("start", "fix-auth", "--no-open")
	w.ok("start", "write-docs", "--no-open")
	w.writeLimit("work")
	w.ok("watch", "--once")
	equal(t, []any{w.taskOf("fix-auth")["account"], w.taskOf("write-docs")["account"]}, []any{"fake:second", "fake:second"})
	equal(t, column(w.events("kind", "task.switched"), "task"), []any{"fix-auth", "write-docs"})

	other := readyWorld(t)
	other.ok("new", "fix-auth")
	other.ok("new", "write-docs")
	other.ok("start", "fix-auth", "--no-open")
	other.ok("start", "write-docs", "--no-open")
	other.writeLimit("work")
	equal(t, len(objs(other.ok("watch", "--once")["events"])), 1)
	equal(t, []any{other.taskOf("fix-auth")["account"], other.taskOf("write-docs")["account"]}, []any{"fake:work", "fake:work"})
	equal(t, len(other.events("kind", "task.switched")), 0)
	if _, out, _ := other.run(); !strings.Contains(out, "at limit") {
		t.Fatal(out)
	}
}

// A shell on_limit runs once for each task on the account, and not at all when none is on it.
func TestOnLimitHandler(t *testing.T) {
	for _, on := range []string{"fake:work", "fake:second"} {
		w := readyWorld(t)
		marker := filepath.Join(w.root, "on-limit.txt")
		w.writeConfig("[watch]\nauto = false\n[steps]\non_limit = { shell = 'echo \"$BARN_STEP $BARN_ACCOUNT $BARN_TASK\" >> " + marker + "' }\n")
		for _, name := range []string{"a", "b"} {
			w.ok("new", name)
			w.ok("start", name, "--account", on, "--no-open")
		}
		w.writeLimit("work")
		equal(t, len(w.ok("watch", "--once")["events"].([]any)), 1)
		if on == "fake:second" {
			equal(t, exists(marker), false)
			continue
		}
		equal(t, w.read(marker), "on_limit fake:work a\non_limit fake:work b\n")
	}
}

func TestOnLimitSwitchesToAnotherAccount(t *testing.T) {
	w := readyWorld(t)
	w.writeConfig("[watch]\nauto = false\n[steps]\non_limit = { switch_to = \"fake:second\" }\n")
	w.ok("new", "fix-auth")
	w.ok("new", "other")
	w.ok("start", "fix-auth", "--no-open")
	w.ok("start", "other", "--account", "fake:second", "--no-open")
	w.writeLimit("work")
	code, _, errOut := w.run("watch", "--once", "--json")
	equal(t, []any{code, errOut}, []any{0, ""})
	task := w.taskOf("fix-auth")
	equal(t, []any{task["account"], task["status"]}, []any{"fake:second", "in-progress"})
	switched := w.events("kind", "task.switched")
	equal(t, len(switched), 1)
	equal(t, switched[0]["task"], "fix-auth")
	data := obj(switched[0]["data"])
	equal(t, []any{data["from"], data["to"]}, []any{"fake:work", "fake:second"})
	if s, _ := data["session"].(string); s == "" {
		t.Fatal(data)
	}
	if slices.Contains(w.kinds(), "barn.handler_failed") {
		t.Fatal("a handler failed")
	}
}

// 6. Errors

func TestErrors(t *testing.T) {
	w := readyWorld(t)
	equal(t, w.fails("E001", "show", "nope"), "barn: E001 no task named nope\n")
	w.fails("E001", "start", "nope")

	w.ok("new", "fix-auth")
	w.ok("start", "fix-auth", "--no-open")
	w.ok("finish", "fix-auth")
	equal(t, w.fails("E004", "start", "fix-auth"), "barn: E004 fix-auth is done; this needs to do\n")

	w.ok("new", "other")
	equal(t, w.fails("E007", "start", "other", "--account", "fake:nobody"), "barn: E007 no account fake:nobody in config\n")
	equal(t, w.taskOf("other")["status"], "todo")

	w.writeConfig("[harness.fake]\nsigned_out = [\"second\"]\n")
	equal(t, w.fails("E008", "start", "other", "--account", "fake:second"), "barn: E008 fake:second: not signed in\n")
	equal(t, w.taskOf("other")["status"], "todo")
	if code, _, _ := w.run("doctor"); code != 1 {
		t.Fatal(code)
	}
}

func TestBadArgumentsExit2(t *testing.T) {
	for _, argv := range [][]string{
		{"new"}, {"start"}, {"list", "--status", "later"}, {"frobnicate"}, {"new", "x", "--priority", "urgent"},
	} {
		t.Run(strings.Join(argv, " "), func(t *testing.T) {
			w := readyWorld(t)
			code, _, errOut := w.run(argv...)
			if code != 2 || !strings.Contains(errOut, "usage: barn") {
				t.Fatal(code, errOut)
			}
		})
	}
}

func TestArgsOnACommandThatTakesNone(t *testing.T) {
	w := readyWorld(t)
	code, out, errOut := w.run("list", "--", "--model", "x")
	if code != 2 || out != "" || !strings.Contains(errOut, "takes no args") {
		t.Fatal(code, out, errOut)
	}
}
