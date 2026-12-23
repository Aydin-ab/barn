package hooks

import (
	"path/filepath"
	"reflect"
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
		"fork": {"claude", "--bg", "--resume", claudeID, "--fork-session", "-n", "fix-auth-event", "--verbose", "--model", "haiku"},
	} {
		t.Run(session, func(t *testing.T) {
			f := setup(t)
			runner := &run.ScriptedRunner{Script: map[string][]run.Completed{
				"claude --bg":          {{Stdout: "backgrounded · 68c6a4d0\n"}},
				"claude agents --json": {{Stdout: "[]"}},
			}}
			h := f.make(accounts+"[harness.claude-code]\nargs = [\"--verbose\"]\n[events]\n\"task.finished\" = { prompt = \"Sum up $BARN_TASK\", session = \""+session+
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
			call := runner.Calls[0]
			if !reflect.DeepEqual(call.Argv, want) || *call.Stdin != "Sum up fix-auth" || call.Cwd != folder {
				t.Errorf("argv %q stdin %q in %s", call.Argv, *call.Stdin, call.Cwd)
			}
			if after := model.Dumps(task.State.ToDict()); after != before {
				t.Errorf("the task's state changed: %s", after)
			}
		})
	}
}

func TestATaskSessionThatIsntThereFails(t *testing.T) {
	for _, session := range []string{"task", "fork"} {
		f := setup(t)
		h := f.make("default_account = 'fake:a'\n[events]\n'*' = { prompt = 'p', session = '"+session+"' }\n", nil)
		h.onTask("fake:a")
		h.Emit(f.taskEvent("task.reset"))
		h.Emit(model.Event{Kind: "harness.limit", Source: "fake", Account: "fake:a"})
		if len(f.stub.launched) != 0 {
			t.Fatal(f.stub.launched)
		}
		for _, want := range []string{"fix-auth has none", "this event has no task"} {
			line := `barn: warning: events."*"[0] (prompt) failed: session = "` + session + `" needs a task with a session, and ` + want + "\n"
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
	h.onTask("grok:work", model.SessionRef{Harness: "grok", Account: "work", ID: claudeID})
	_, err := h.RunHandler(config.HandlerSpec{Kind: "prompt", Value: "p", Session: "fork"}, f.taskEvent("task.finished"), EventTimeout, "")
	if e := barnErr(t, err, "E010"); e.Message != "grok can't fork a task's session" {
		t.Error(e.Message)
	}
	// The stub harness has neither capability.
	h = f.make("", runner)
	h.onTask("fake:a", model.SessionRef{Harness: "fake", Account: "a", ID: "1"})
	_, err = h.RunHandler(config.HandlerSpec{Kind: "prompt", Value: "p", Session: "task"}, f.taskEvent("task.finished"), EventTimeout, "")
	if e := barnErr(t, err, "E010"); e.Message != "fake can't send a prompt to a task's session" {
		t.Error(e.Message)
	}
	if len(runner.Calls) != 0 || len(f.stub.launched) != 0 {
		t.Error(runner.Calls, f.stub.launched)
	}
}

func TestAPromptHandlersAccountFollowsItsTask(t *testing.T) {
	limit := model.Event{Kind: "harness.limit", Source: "fake", Account: "fake:b"}
	for name, c := range map[string]struct {
		on, own, step string
		event         *model.Event
		want          string
	}{
		"the task's":          {on: "fake:b", want: "fake:b"},
		"its own":             {on: "fake:b", own: "fake:a", want: "fake:a"},
		"a task on none":      {want: "fake:a"},
		"on_limit":            {on: "fake:b", step: "on_limit", want: "fake:a"},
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
			if _, err := h.RunHandler(config.HandlerSpec{Kind: "prompt", Value: "p", On: c.own, Args: []string{"$BARN_ACCOUNT"}}, event, EventTimeout, c.step); err != nil {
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
	h := f.make("default_account = 'fake:a'\n"+accounts+"[events]\n'task.finished' = { prompt = 'p', args = ['--json'] }\n", runner)
	h.realHarnesses(filepath.Join(f.dir, "cache"))
	h.onTask("codex:work")
	h.Emit(f.taskEvent("task.finished"))
	if !strings.Contains(f.stderr.String(), "failed: args: --json is set by Barn; remove it\n") || len(runner.Calls) != 0 {
		t.Error(f.stderr.String(), runner.Calls)
	}
}
