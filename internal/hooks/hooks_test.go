package hooks

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/events"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

type stubHarness struct{ launched []model.LaunchSpec }

func (s *stubHarness) Name() string { return "fake" }
func (s *stubHarness) Probe(model.Account) (model.Probe, error) {
	return model.Probe{}, nil
}
func (s *stubHarness) Launch(spec model.LaunchSpec) (model.SessionRef, error) {
	s.launched = append(s.launched, spec)
	return model.SessionRef{Harness: "fake", Account: spec.Account.Name, ID: "1"}, nil
}
func (s *stubHarness) AttachArgv(model.SessionRef) []string { return nil }

type fixture struct {
	t      *testing.T
	dir    string
	stub   *stubHarness
	stderr *bytes.Buffer
}

func setup(t *testing.T) *fixture {
	t.Helper()
	testutil.Isolated(t)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "Tasks"), 0o755); err != nil {
		t.Fatal(err)
	}
	return &fixture{t: t, dir: dir, stub: &stubHarness{}, stderr: &bytes.Buffer{}}
}

func (f *fixture) make(toml string, runner run.Runner) *Hooks {
	f.t.Helper()
	path := filepath.Join(f.dir, "config.toml")
	text := "tasks_dir = \"" + filepath.Join(f.dir, "Tasks") + "\"\n" + toml + "\n[accounts.fake]\na = \"/a\"\nb = \"/b\"\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
	cfg, err := config.LoadConfig(path, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	if runner == nil {
		runner = run.SubprocessRunner{}
	}
	h := NewHooks(cfg, runner, events.NewEventLog(filepath.Join(cfg.StateDir, "events.jsonl")),
		func(string) (harness.Harness, error) { return f.stub, nil })
	h.Stderr = f.stderr
	return h
}

func (f *fixture) taskEvent(kind string, data ...any) model.Event {
	folder := filepath.Join(f.dir, "Tasks", "fix-auth")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		f.t.Fatal(err)
	}
	d := model.NewDict("path", folder)
	for i := 0; i < len(data); i += 2 {
		d.Set(data[i], data[i+1])
	}
	return model.Event{Kind: kind, Source: "barn", At: clock.Now(), Task: "fix-auth", Account: "fake:a", Data: d}
}

func barnErr(t *testing.T, err error, code string) *errs.Error {
	t.Helper()
	var e *errs.Error
	if !errors.As(err, &e) || e.Code != code {
		t.Fatalf("want %s, got %v", code, err)
	}
	return e
}

// stdinOf is the JSON a shell handler reads for event: the event itself.
func stdinOf(event model.Event) string { return model.Dumps(event.ToDict()) }

func none() (string, error) { return "", nil }

func answer(s string) func() (string, error) { return func() (string, error) { return s, nil } }

func readKinds(t *testing.T, h *Hooks, kind string) []model.Event {
	t.Helper()
	all, err := h.Log.Read(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	got := []model.Event{}
	for _, e := range all {
		if kind == "" || e.Kind == kind {
			got = append(got, e)
		}
	}
	return got
}

func kindsOf(evs []model.Event) string {
	var out []string
	for _, e := range evs {
		out = append(out, e.Kind)
	}
	return strings.Join(out, " ")
}

func lines(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(string(data), "\n")
}

func scripted(replies ...run.Completed) *run.ScriptedRunner {
	return &run.ScriptedRunner{Script: map[string][]run.Completed{"/bin/sh -c": replies}}
}

func TestNoHandlerRunsTheDefault(t *testing.T) {
	f := setup(t)
	got, err := f.make("", nil).RunStep("start_message", f.taskEvent("task.started"), answer("the default"))
	if err != nil || got != "the default" {
		t.Fatal(got, err)
	}
}

func TestShellStepAnswersWithTrimmedStdout(t *testing.T) {
	f := setup(t)
	h := f.make("[steps]\nchoose_account = { shell = \"printf '  fake:b \\\\n\\\\n'\" }\n", nil)
	got, err := h.RunStep("choose_account", f.taskEvent("task.started"), answer("fake:a"))
	if err != nil || got != "fake:b" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestShellStepWithEmptyStdoutAnswersNone(t *testing.T) {
	f := setup(t)
	got, err := f.make("[steps]\nsetup_folder = { shell = 'true' }\n", nil).RunStep("setup_folder", f.taskEvent("task.started"), answer("default"))
	if err != nil || got != "" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestShellHandlerGetsFolderStdinAndVariables(t *testing.T) {
	f := setup(t)
	script := `pwd; echo "$BARN_EVENT|$BARN_TASK|$BARN_TASK_PATH|$BARN_ACCOUNT|$BARN_STEP"; cat`
	event := f.taskEvent("task.started", "text", "hi")
	out, err := f.make("", nil).RunHandler(config.HandlerSpec{Kind: "shell", Value: script}, event, 5*time.Second, "setup_folder")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.SplitN(out, "\n", 3)
	path := event.Data.Get("path").(string)
	if resolve(parts[0]) != resolve(path) {
		t.Error(parts[0], path)
	}
	if parts[1] != "task.started|fix-auth|"+path+"|fake:a|setup_folder" {
		t.Error(parts[1])
	}
	if parts[2] != stdinOf(event) {
		t.Error(parts[2])
	}
}

func resolve(p string) string {
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		return p
	}
	return r
}

func TestShellHandlerWithoutATaskRunsInTasksDirWithEmptyVariables(t *testing.T) {
	f := setup(t)
	event := model.Event{Kind: "harness.limit", Source: "fake", At: clock.Now(), Data: model.NewDict("window", "weekly")}
	spec := config.HandlerSpec{Kind: "shell", Value: `pwd; echo "[$BARN_TASK|$BARN_TASK_PATH|$BARN_ACCOUNT|$BARN_STEP]"`}
	out, err := f.make("", nil).RunHandler(spec, event, 5*time.Second, "")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Fields(out)
	if resolve(parts[0]) != resolve(filepath.Join(f.dir, "Tasks")) || parts[1] != "[|||]" {
		t.Error(parts)
	}
}

func TestTheRunnerGetsArgvEnvStdinAndTheStepTimeout(t *testing.T) {
	f := setup(t)
	runner := scripted(run.Completed{Stdout: "/x\n"})
	h := f.make("[steps]\nsetup_folder = { shell = 'make-tree' }\n", runner)
	event := f.taskEvent("task.started")
	got, err := h.RunStep("setup_folder", event, none)
	if err != nil || got != "/x" {
		t.Fatal(got, err)
	}
	call := runner.Calls[0]
	if !reflect.DeepEqual(call.Argv, []string{"/bin/sh", "-c", "make-tree"}) || call.Cwd != event.Data.Get("path") {
		t.Error(call.Argv, call.Cwd)
	}
	if *call.Env["BARN_STEP"] != "setup_folder" || *call.Env["BARN_EVENT"] != "task.started" {
		t.Error(call.Env)
	}
	if *call.Stdin != stdinOf(event) {
		t.Error(*call.Stdin)
	}
}

func TestTimeoutsReachTheRunner(t *testing.T) {
	f := setup(t)
	runner := scripted(run.Completed{})
	h := f.make("[steps]\nsetup_folder = { shell = 'x' }\n[events]\n'task.started' = { shell = 'y' }\n", runner)
	h.RunStep("setup_folder", f.taskEvent("task.started"), none)
	h.Emit(f.taskEvent("task.started"))
	var seen []time.Duration
	for _, c := range runner.Calls {
		seen = append(seen, c.Timeout)
	}
	if !reflect.DeepEqual(seen, []time.Duration{StepTimeout, EventTimeout}) || StepTimeout != 600*time.Second || EventTimeout != 60*time.Second {
		t.Fatal(seen)
	}
}

func TestAFailingStepIsE009(t *testing.T) {
	f := setup(t)
	_, err := f.make("[steps]\nsetup_folder = { shell = 'echo oops >&2; exit 3' }\n", nil).RunStep("setup_folder", f.taskEvent("task.started"), none)
	e := barnErr(t, err, "E009")
	if !strings.Contains(e.Message, "setup_folder") || !strings.Contains(e.Message, "exit 3: oops") {
		t.Fatal(e.Message)
	}
}

func TestAFailingStepCarriesItsExitCode(t *testing.T) {
	f := setup(t)
	_, err := f.make("[steps]\nsetup_folder = { shell = 'exit 3' }\n", nil).RunStep("setup_folder", f.taskEvent("task.started"), none)
	var failed *HandlerFailed
	if !errors.As(err, &failed) || failed.Exit == nil || *failed.Exit != 3 || failed.Err.Code != "E009" {
		t.Fatal(err)
	}
	_, err = f.make("[steps]\nwrite_task = { text = 'x', session = 'new' }\n", nil).RunStep("write_task", f.taskEvent("step.write_task"), none)
	if !errors.As(err, &failed) || failed.Exit != nil {
		t.Fatal(err)
	}
}

func TestAStepPastItsTimeoutIsE009(t *testing.T) {
	f := setup(t)
	old := StepTimeout
	StepTimeout = 200 * time.Millisecond
	t.Cleanup(func() { StepTimeout = old })
	_, err := f.make("[steps]\nsetup_folder = { shell = 'sleep 5' }\n", nil).RunStep("setup_folder", f.taskEvent("task.started"), none)
	if e := barnErr(t, err, "E009"); !strings.Contains(e.Message, "timed out") {
		t.Fatal(e.Message)
	}
}

func TestLaunchRefusalCarriesStderr(t *testing.T) {
	f := setup(t)
	_, err := f.make("[steps]\ncheck_launch = { shell = 'echo too many tasks running >&2; exit 1' }\n", nil).RunStep("check_launch", f.taskEvent("task.started"), none)
	if e := barnErr(t, err, "E009"); e.Message != "step check_launch failed: too many tasks running" {
		t.Fatal(e.Message)
	}
	_, err = f.make("[steps]\ncheck_launch = { shell = 'echo too busy >&2; echo retry later >&2; exit 1' }\n", nil).RunStep("check_launch", f.taskEvent("task.started"), none)
	if e := barnErr(t, err, "E009"); e.Message != "step check_launch failed: retry later" {
		t.Fatalf("%q", e.Message)
	}
	got, err := f.make("[steps]\ncheck_launch = { shell = 'exit 0' }\n", nil).RunStep("check_launch", f.taskEvent("task.started"), answer("no"))
	if err != nil || got != "" {
		t.Fatal(got, err)
	}
}

// The config refuses switch_to outside on_limit when it loads. A config built some other way still fails
// when it runs.
func TestSwitchToIsOnlyForOnLimit(t *testing.T) {
	f := setup(t)
	h := f.make("[steps]\non_limit = { switch_to = 'fake:b' }\n", nil)
	h.Config.Steps.Set("setup_folder", config.RecipeStep{Handlers: []config.HandlerSpec{{Kind: "switch_to", Value: "fake:b"}}})
	got, err := h.RunStep("on_limit", f.taskEvent("harness.limit"), answer("x"))
	if err != nil || got != "" {
		t.Fatal(got, err)
	}
	_, err = h.RunStep("setup_folder", f.taskEvent("task.started"), none)
	barnErr(t, err, "E009")
}

func TestAnAgentLaunchesOnItsAccount(t *testing.T) {
	f := setup(t)
	h := f.make("[steps]\nwrite_task = { text = 'Create $BARN_TASK from $BARN_TEXT in ${BARN_TASK_PATH}{nope}$NOPE', account = 'fake:b', session = 'new' }\n", nil)
	event := f.taskEvent("step.write_task", "text", "the text")
	got, err := h.RunStep("write_task", event, answer("default"))
	if err != nil || got != "" {
		t.Fatal(got, err)
	}
	if len(f.stub.launched) != 1 {
		t.Fatal(f.stub.launched)
	}
	spec := f.stub.launched[0]
	path := event.Data.Get("path").(string)
	if spec.Account.On() != "fake:b" || spec.Folder != path || spec.Prompt != "Create fix-auth from the text in "+path+"{nope}$NOPE" || spec.Name != "fix-auth-write_task" {
		t.Fatalf("%+v", spec)
	}
}

func TestAnAgentFallsBackToDefaultOnAndTasksDir(t *testing.T) {
	f := setup(t)
	h := f.make("default_account = 'fake:a'\n", nil)
	event := model.Event{Kind: "harness.limit", Source: "fake", At: clock.Now()}
	got, err := h.RunHandler(config.HandlerSpec{Kind: "text", Value: "look at $BARN_TASK", Session: "new"}, event, 5*time.Second, "")
	if err != nil || got != "" {
		t.Fatal(got, err)
	}
	spec := f.stub.launched[0]
	if spec.Account.On() != "fake:a" || spec.Folder != filepath.Join(f.dir, "Tasks") || spec.Prompt != "look at " || spec.Name != "barn-event" {
		t.Fatalf("%+v", spec)
	}
}

func TestAnAgentWithoutAnAccountIsE009(t *testing.T) {
	f := setup(t)
	_, err := f.make("", nil).RunHandler(config.HandlerSpec{Kind: "text", Value: "p", Session: "new"}, f.taskEvent("task.started"), 5*time.Second, "setup_folder")
	barnErr(t, err, "E009")
}

func TestAPythonHandlerIsE005(t *testing.T) {
	f := setup(t)
	path := filepath.Join(f.dir, "config.toml")
	os.WriteFile(path, []byte("[steps]\nsetup_folder = { python = 'barn_test_handlers:answer' }\n"), 0o644)
	_, err := config.LoadConfig(path, nil)
	e := barnErr(t, err, "E005")
	if !strings.Contains(e.Message, `python handlers were removed, so write a shell handler, such as { shell = "python3 -m barn_test_handlers" }`) {
		t.Fatal(e.Message)
	}
}

func TestAPythonSpecBuiltByHandIsE009(t *testing.T) {
	f := setup(t)
	_, err := f.make("", nil).RunHandler(config.HandlerSpec{Kind: "python", Value: "m:f"}, f.taskEvent("task.started"), 5*time.Second, "setup_folder")
	barnErr(t, err, "E009")
}

func TestEmitLogsThenRunsKindAndStarHandlers(t *testing.T) {
	f := setup(t)
	out := filepath.Join(f.dir, "out.txt")
	h := f.make("[events]\n'task.started' = { shell = \"echo kind >> "+out+"\" }\n'*' = [{ shell = \"echo \\\"star $BARN_EVENT\\\" >> "+out+"\" }]\n", nil)
	h.Emit(f.taskEvent("task.started"))
	h.Emit(f.taskEvent("task.finished"))
	if got := lines(t, out); got != "kind\nstar task.started\nstar task.finished" {
		t.Error(got)
	}
	if got := kindsOf(readKinds(t, h, "")); got != "task.started task.finished" {
		t.Error(got)
	}
}

func TestEmitLogsAFailedHandlerAndWarns(t *testing.T) {
	f := setup(t)
	h := f.make("[events]\n'task.started' = [{ shell = 'exit 4' }, { shell = 'echo fine' }]\n", nil)
	h.Emit(f.taskEvent("task.started"))
	logged := readKinds(t, h, "")
	if kindsOf(logged) != "task.started barn.handler_failed" {
		t.Fatal(kindsOf(logged))
	}
	if !model.Equal(logged[1].Data, model.NewDict("handler", `events."task.started"[0] (shell)`, "event", "task.started", "exit", 4)) {
		t.Error(model.Dumps(logged[1].Data))
	}
	if logged[1].Task != "fix-auth" {
		t.Error(logged[1].Task)
	}
	if !strings.Contains(f.stderr.String(), "barn: warning: events.\"task.started\"[0] (shell) failed: exit 4\n") {
		t.Error(f.stderr.String())
	}
}

func TestEmitSurvivesSwitchToAndSentMessageFailures(t *testing.T) {
	f := setup(t)
	h := f.make("[events]\n'*' = { text = 'p', session = 'new' }\n", nil)
	h.Config.Events.Set("*", []config.HandlerSpec{{Kind: "switch_to", Value: "fake:b"}, {Kind: "text", Value: "p", Session: "new"}})
	h.Emit(f.taskEvent("task.started"))
	failed := readKinds(t, h, "barn.handler_failed")
	if len(failed) != 2 {
		t.Fatal(kindsOf(failed))
	}
	for _, e := range failed {
		if v, ok := e.Data.Lookup("exit"); !ok || v != nil || e.Data.Get("event") != "task.started" {
			t.Error(model.Dumps(e.Data))
		}
	}
	if n := strings.Count(f.stderr.String(), "warning"); n != 6 {
		t.Error(n, f.stderr.String())
	}
}

func TestHandlerFailedRunsStarAndItsOwnHandlers(t *testing.T) {
	f := setup(t)
	out := filepath.Join(f.dir, "out.txt")
	h := f.make("[events]\n'*' = { shell = \"echo star $BARN_EVENT >> "+out+"\" }\n'barn.handler_failed' = { shell = \"echo own >> "+out+"\" }\n", nil)
	h.Emit(model.Event{Kind: "barn.handler_failed", Source: "barn", At: clock.Now(), Data: model.NewDict("handler", "h", "event", "e", "exit", 1)})
	if got := lines(t, out); got != "own\nstar barn.handler_failed" {
		t.Error(got)
	}
	if got := kindsOf(readKinds(t, h, "")); got != "barn.handler_failed" {
		t.Error(got)
	}
}

func TestAFailedHandlerReachesStarHandlers(t *testing.T) {
	f := setup(t)
	out := filepath.Join(f.dir, "out.txt")
	h := f.make("[events]\n'task.started' = { shell = 'exit 4' }\n'*' = { shell = \"echo star $BARN_EVENT >> "+out+"\" }\n", nil)
	h.Emit(f.taskEvent("task.started"))
	if got := lines(t, out); got != "star task.started\nstar barn.handler_failed" {
		t.Error(got)
	}
}

func TestAFailingStarHandlerIsNotReEmitted(t *testing.T) {
	f := setup(t)
	h := f.make("[events]\n'*' = { shell = 'exit 3' }\n", nil)
	h.Emit(f.taskEvent("task.started"))
	if got := kindsOf(readKinds(t, h, "")); got != "task.started barn.handler_failed" {
		t.Error(got)
	}
	if n := strings.Count(f.stderr.String(), "barn: warning: events.\"*\"[0] (shell) failed: exit 3\n"); n != 2 {
		t.Error(n, f.stderr.String())
	}
}

func TestEmitWarnsWhenTheLogCantBeWritten(t *testing.T) {
	f := setup(t)
	out := filepath.Join(f.dir, "out.txt")
	h := f.make("[events]\n'*' = { shell = \"echo x >> "+out+"\" }\n", nil)
	blocker := filepath.Join(f.dir, "blocker")
	os.WriteFile(blocker, nil, 0o644)
	h.Log = events.NewEventLog(filepath.Join(blocker, "events.jsonl"))
	h.Emit(f.taskEvent("task.started"))
	if got := lines(t, out); got != "x" {
		t.Error(got)
	}
	if !strings.Contains(f.stderr.String(), "E015") {
		t.Error(f.stderr.String())
	}
}

func TestStepEventsAreNeverLogged(t *testing.T) {
	f := setup(t)
	h := f.make("[steps]\nsetup_folder = { shell = 'true' }\n", nil)
	h.RunStep("setup_folder", f.taskEvent("step.setup_folder"), none)
	h.RunStep("start_message", f.taskEvent("step.start_message"), answer("p"))
	if got := readKinds(t, h, ""); len(got) != 0 {
		t.Fatal(kindsOf(got))
	}
}

func TestTaskRemovedHandlerRunsInTheTasksFolder(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	tasks := filepath.Join(dir, "Tasks")
	os.Mkdir(tasks, 0o755)
	out := filepath.Join(dir, "out.txt")
	cfg := &config.Config{
		Path:     filepath.Join(dir, "config.toml"),
		TasksDir: tasks,
		StateDir: filepath.Join(dir, "state"),
		Steps:    &model.Dict{},
		Events:   model.NewDict("task.removed", []config.HandlerSpec{{Kind: "shell", Value: `pwd > "` + out + `"`}}),
	}
	h := NewHooks(cfg, run.SubprocessRunner{}, events.NewEventLog(filepath.Join(dir, "state", "events.jsonl")),
		func(string) (harness.Harness, error) { return nil, nil })
	gone := filepath.Join(tasks, "old-task")
	h.Emit(model.Event{Kind: "task.removed", Source: "barn", At: clock.Now(), Task: "old-task", Data: model.NewDict("path", gone)})
	if got := lines(t, out); resolve(got) != resolve(tasks) {
		t.Fatal(got)
	}
}

// A step's handler reads its session in data.session_id, the id BARN_SESSION gives, or null with none.
func TestAStepHandlerReadsItsSessionInItsData(t *testing.T) {
	f := setup(t)
	runner := scripted(run.Completed{Stdout: "/x\n"}, run.Completed{Stdout: "/y\n"})
	h := f.make("[steps]\nsetup_folder = { shell = 'make-tree' }\n", runner)
	if _, err := h.RunStepFor("setup_folder", f.taskEvent("step.setup_folder"), "s-7", none); err != nil {
		t.Fatal(err)
	}
	if _, err := h.RunStep("setup_folder", f.taskEvent("step.setup_folder"), none); err != nil {
		t.Fatal(err)
	}
	for i, want := range []any{"s-7", nil} {
		d, err := model.LoadsDict(*runner.Calls[i].Stdin)
		if err != nil {
			t.Fatal(err)
		}
		data := d.Get("data").(*model.Dict)
		if got := data.Get("session_id"); got != want || !data.Has("session_id") {
			t.Errorf("run %d: %s", i, model.Dumps(data))
		}
	}
}

// A message for the task's session never reaches one whose sign-in folder the config doesn't list.
func TestAMessageNeverReachesAnUnreachableSession(t *testing.T) {
	f := setup(t)
	h := f.make("", nil)
	ref := model.SessionRef{Harness: "fake", Account: "a", ID: "f0001", Extra: model.NewDict(), Unreachable: true}
	err := h.toTask(f.stub, "fake", "fix-auth", ref, model.LaunchSpec{})
	var e *errs.Error
	if !errors.As(err, &e) || e.Code != "E008" || e.Message != "fake:a: the session's sign-in folder isn't in your config" {
		t.Fatalf("%v", err)
	}
}
