package hooks

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/harness/registry"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

const (
	claudeID = "46457969-e64c-45cb-a2f5-9edf1f6d64d9"
	accounts = "[accounts.claude-code]\nwork = \"/claude\"\n[accounts.codex]\nwork = \"/codex\"\n[accounts.grok]\nwork = \"/grok\"\n"
)

// onTask makes fix-auth a task on account, with sessions.
func (h *Hooks) onTask(account string, sessions ...model.SessionRef) *model.Task {
	task := &model.Task{Name: "fix-auth", Meta: &model.Dict{}, State: model.TaskState{On: account, Sessions: sessions}}
	h.Task = func(name string) *model.Task {
		if name == task.Name {
			return task
		}
		return nil
	}
	return task
}

func (h *Hooks) realHarnesses(cache string) {
	h.HarnessFor = func(name string) (harness.Harness, error) {
		return registry.GetHarness(name, h.Config.HarnessSettings(name), h.Runner, cache)
	}
}

func claudeRef() model.SessionRef {
	return model.SessionRef{Harness: "claude-code", Account: "work", ID: "46457969", Extra: model.NewDict("session_id", claudeID)}
}

func TestSessionArgvOnClaudeCode(t *testing.T) {
	for session, want := range map[string][]string{
		"new":  {"claude", "--bg", "-n", "fix-auth-event", "--verbose", "--model", "haiku"},
		"task": {"claude", "--bg", "--resume", claudeID},
	} {
		t.Run(session, func(t *testing.T) {
			f := setup(t)
			runner := &run.ScriptedRunner{Script: map[string][]run.Completed{
				"claude --bg":          {{Stdout: "backgrounded · 46457969\n"}},
				"claude agents --json": {{Stdout: "[]"}},
			}}
			h := f.make(accounts+"[harness.claude-code]\nargs = [\"--verbose\"]\n[events]\n\"task.finished\" = { agent = \"Sum up $BARN_TASK\", session = \""+session+
				"\", args = [\"--model\", \"haiku\"] }\n", runner)
			h.realHarnesses(t.TempDir())
			task := h.onTask("claude-code:work", claudeRef())
			task.State.Folder = t.TempDir()
			before := model.Dumps(task.State.ToDict())
			event := f.taskEvent("task.finished")
			h.Emit(event)
			if f.stderr.Len() > 0 {
				t.Fatal(f.stderr.String())
			}
			folder := task.State.Folder
			if session == "new" {
				folder = event.Data.Get("path").(string)
			}
			i := slices.IndexFunc(runner.Calls, func(c run.Call) bool { return slices.Contains(c.Argv, "--bg") })
			if i < 0 {
				t.Fatal(runner.Calls)
			}
			call := runner.Calls[i]
			if !reflect.DeepEqual(call.Argv, want) || *call.Stdin != "Sum up fix-auth" || call.Cwd != folder {
				t.Errorf("argv %q stdin %q in %s", call.Argv, *call.Stdin, call.Cwd)
			}
			if after := model.Dumps(task.State.ToDict()); after != before {
				t.Errorf("the task's state changed: %s", after)
			}
		})
	}
}

// A task prompt reaches a Claude Code session that's still running as a message, live in its terminal, and
// starts no session of its own.
func TestATaskPromptReachesARunningClaudeCodeSession(t *testing.T) {
	f := setup(t)
	runner := &run.ScriptedRunner{Script: map[string][]run.Completed{
		"claude agents --json":   {{Stdout: `[{"id": "46457969", "sessionId": "` + claudeID + `", "pid": 69349}]`}},
		"ps -o lstart= -p 69349": {{Stdout: "Fri Dec 18 22:00:00 2026\n"}},
		"claude -p":              {{Stdout: `{"result": "barn-send: delivered"}`}},
	}}
	h := f.make(accounts, runner)
	h.realHarnesses(t.TempDir())
	h.onTask("claude-code:work", claudeRef()).State.Folder = t.TempDir()
	if _, err := h.RunHandler(config.HandlerSpec{Kind: "agent", Message: &config.HandlerSpec{Kind: "text", Value: "Sum up."}, Session: "task"}, f.taskEvent("task.finished"), EventTimeout, ""); err != nil {
		t.Fatal(err)
	}
	last := runner.Calls[len(runner.Calls)-1]
	if last.Argv[1] != "-p" || last.Stdin == nil || *last.Stdin != "/barn-send "+claudeID+" Sum up." {
		t.Errorf("%q stdin %v", last.Argv, last.Stdin)
	}
	if slices.ContainsFunc(runner.Calls, func(c run.Call) bool { return slices.Contains(c.Argv, "--bg") }) {
		t.Error("started a session:", runner.Calls)
	}
}

func TestATaskSessionThatIsntThereFails(t *testing.T) {
	for _, session := range []string{"task"} {
		f := setup(t)
		h := f.make("default_account = 'fake:a'\n[events]\n'*' = { agent = 'p', session = '"+session+"' }\n", nil)
		h.onTask("fake:a")
		h.Emit(f.taskEvent("task.reset"))
		h.Emit(model.Event{Kind: "harness.limit", Source: "fake", Account: "fake:a"})
		if len(f.stub.launched) != 0 {
			t.Fatal(f.stub.launched)
		}
		for _, want := range []string{"fix-auth has none", "this event has no task"} {
			line := `barn: warning: events."*"[0] (agent) failed: session = "` + session + `" needs a task with a session, and ` + want + "\n"
			if !strings.Contains(f.stderr.String(), line) {
				t.Errorf("no %q in %s", line, f.stderr.String())
			}
		}
		if n := len(readKinds(t, h, "barn.handler_failed")); n != 2 {
			t.Errorf("%d failures logged", n)
		}
	}
}

func TestAHarnessThatCantIsE010(t *testing.T) {
	f := setup(t)
	runner := &run.ScriptedRunner{}
	h := f.make(accounts, runner)
	h.realHarnesses(t.TempDir())
	runner.Script = map[string][]run.Completed{"ps": {{Stdout: "Fri Dec 18 22:00:00 2026\n"}}}
	runner.Running = map[int][]bool{4242: {true}}
	h.onTask("grok:work", model.SessionRef{Harness: "grok", Account: "work", ID: claudeID,
		Extra: model.NewDict("pid", 4242, "started", "Fri Dec 18 22:00:00 2026")})
	_, err := h.RunHandler(config.HandlerSpec{Kind: "agent", Message: &config.HandlerSpec{Kind: "text", Value: "p"}, Session: "task"}, f.taskEvent("task.finished"), EventTimeout, "")
	if e := barnErr(t, err, "E010"); e.Message != "grok can't send a prompt to a session that's still running" {
		t.Error(e.Message)
	}
	runner.Calls, runner.Script = nil, nil
	// The stub harness has neither capability.
	h = f.make("", runner)
	h.onTask("fake:a", model.SessionRef{Harness: "fake", Account: "a", ID: "1"})
	_, err = h.RunHandler(config.HandlerSpec{Kind: "agent", Message: &config.HandlerSpec{Kind: "text", Value: "p"}, Session: "task"}, f.taskEvent("task.finished"), EventTimeout, "")
	if e := barnErr(t, err, "E010"); e.Message != "fake can't send a prompt to a task's session" {
		t.Error(e.Message)
	}
	if len(runner.Calls) != 0 || len(f.stub.launched) != 0 {
		t.Error(runner.Calls, f.stub.launched)
	}
}

func TestAnAgentsAccountFollowsItsTask(t *testing.T) {
	limit := model.Event{Kind: "harness.limit", Source: "fake", Account: "fake:b"}
	for name, c := range map[string]struct {
		on, own string
		event   *model.Event
		want    string
	}{
		"the task's":          {on: "fake:b", want: "fake:b"},
		"its own":             {on: "fake:b", own: "fake:a", want: "fake:a"},
		"a task on none":      {want: "fake:a"},
		"an event of no task": {on: "fake:b", event: &limit, want: "fake:a"},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			h := f.make("default_account = 'fake:a'\n", nil)
			h.onTask(c.on)
			event := f.taskEvent("task.finished")
			if c.event != nil {
				event = *c.event
			}
			if _, err := h.RunHandler(config.HandlerSpec{Kind: "agent", Message: &config.HandlerSpec{Kind: "text", Value: "p"}, On: c.own, Args: []string{"$BARN_ACCOUNT"}}, event, EventTimeout, ""); err != nil {
				t.Fatal(err)
			}
			if got := f.stub.launched[0]; got.Account.On() != c.want || got.Args[0] != c.want {
				t.Errorf("ran on %s with %q, want %s", got.Account.On(), got.Args, c.want)
			}
		})
	}
}

// The load checks args for default_account's harness, so a task on another one is checked when the handler runs.
func TestAFlagReservedOnTheTasksHarnessFails(t *testing.T) {
	f := setup(t)
	runner := &run.ScriptedRunner{}
	h := f.make("default_account = 'fake:a'\n"+accounts+"[events]\n'task.finished' = { agent = 'p', args = ['--json'] }\n", runner)
	h.realHarnesses(filepath.Join(f.dir, "cache"))
	h.onTask("codex:work")
	h.Emit(f.taskEvent("task.finished"))
	if !strings.Contains(f.stderr.String(), "failed: args: --json is set by Barn; remove it\n") || len(runner.Calls) != 0 {
		t.Error(f.stderr.String(), runner.Calls)
	}
}

// resumer resumes a session under a new process, as Codex and Grok Build do.
type resumer struct{ stubHarness }

func (*resumer) Resume(ref model.SessionRef, _ model.LaunchSpec) (model.SessionRef, error) {
	ref.Extra = model.NewDict("pid", 4343)
	return ref, nil
}

// The task records the session a prompt resumed, so the next check looks at the process that runs it now and a
// second prompt can't resume it again under that process.
func TestATaskSessionItResumesIsRecorded(t *testing.T) {
	f := setup(t)
	h := f.make("default_account = 'fake:a'\n", nil)
	h.HarnessFor = func(string) (harness.Harness, error) { return &resumer{}, nil }
	h.onTask("fake:a", model.SessionRef{Harness: "fake", Account: "a", ID: "1", Extra: model.NewDict("pid", 4242)})
	var got []model.SessionRef
	h.Resumed = func(task string, ref model.SessionRef) error {
		if task != "fix-auth" {
			t.Error(task)
		}
		got = append(got, ref)
		return nil
	}
	if _, err := h.RunHandler(config.HandlerSpec{Kind: "agent", Message: &config.HandlerSpec{Kind: "text", Value: "p"}, Session: "task"}, f.taskEvent("task.finished"), EventTimeout, ""); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "1" || got[0].Extra.Get("pid") != 4343 {
		t.Fatal(got)
	}
}

// A task session that won't continue fails the handler: Barn never runs the prompt in a copy instead.
func TestATaskSessionThatWontContinueIsntCopied(t *testing.T) {
	f := setup(t)
	runner := &run.ScriptedRunner{Script: map[string][]run.Completed{
		"claude --bg":          {{Returncode: 1, Stderr: "Workspace not trusted\n"}},
		"claude agents --json": {{Stdout: "[]"}},
	}}
	h := f.make(accounts, runner)
	h.realHarnesses(t.TempDir())
	h.onTask("claude-code:work", claudeRef()).State.Folder = t.TempDir()
	_, err := h.RunHandler(config.HandlerSpec{Kind: "agent", Message: &config.HandlerSpec{Kind: "text", Value: "Sum up."}, Session: "task"}, f.taskEvent("task.finished"), EventTimeout, "")
	if e := barnErr(t, err, "E014"); !strings.Contains(e.Message, "trust") || f.stderr.Len() > 0 {
		t.Errorf("%s, stderr %q", e.Message, f.stderr.String())
	}
	if n := len(slices.DeleteFunc(slices.Clone(runner.Calls), func(c run.Call) bool { return !slices.Contains(c.Argv, "--bg") })); n != 1 {
		t.Errorf("%d sessions started: %v", n, runner.Calls)
	}
}

// The prompt may have gone through, so Barn doesn't send it again.
func TestATaskSessionThatMayHaveThePromptIsntResent(t *testing.T) {
	for name, c := range map[string]struct {
		resumed run.Completed
		reason  string
	}{
		"timed out":     {run.Completed{Returncode: 124, Stdout: "not trusted", Stderr: "timed out after 120s"}, "timed out after 120s"},
		"no session id": {run.Completed{Stdout: "something else\n"}, "no session id"},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			runner := &run.ScriptedRunner{Script: map[string][]run.Completed{
				"claude --bg":          {c.resumed, {Stdout: "backgrounded · 68c6a4d0\n"}},
				"claude agents --json": {{Stdout: "[]"}},
			}}
			h := f.make(accounts, runner)
			h.realHarnesses(t.TempDir())
			h.onTask("claude-code:work", claudeRef())
			_, err := h.RunHandler(config.HandlerSpec{Kind: "agent", Message: &config.HandlerSpec{Kind: "text", Value: "p"}, Session: "task"}, f.taskEvent("task.finished"), EventTimeout, "")
			if e := barnErr(t, err, "E014"); e.Message != "launch on claude-code:work failed: "+c.reason || f.stderr.Len() > 0 {
				t.Errorf("%s, stderr %q", e.Message, f.stderr.String())
			}
			if n := len(slices.DeleteFunc(slices.Clone(runner.Calls), func(c run.Call) bool { return !slices.Contains(c.Argv, "--bg") })); n != 1 {
				t.Errorf("calls %v", runner.Calls)
			}
		})
	}
}
