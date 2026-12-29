package lifecycle

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// barn restart stops the task's session and resumes it in place with the continue_message, then opens it.
func TestRestartStopsTheSessionAndResumesItInPlace(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	task := must[*model.Task](t)(Restart(b, "fix-auth", false, true, nil))
	eq(t, task.Status, model.InProgress)
	eq(t, ids(task), "f0001")
	eq(t, endeds(find(t, b, "fix-auth")), "f0001:None")
	s := f.session("f0001")
	eq(t, s.Get("state"), any("running"))
	prompts := strs(s.Get("prompts"))
	eq(t, prompts[len(prompts)-1], "Do the task in TASK.md at "+task.Path+". Continue where the last session stopped.")
	e := lastEvent(t, b)
	eq(t, e.Kind+" "+e.Task+" "+e.Account, "task.restarted fix-auth fake:work")
	eq(t, e.Data.Get("session_id"), any("f0001"))
	eq(t, e.Data.Get("previous_session_id"), any("f0001"))
	eq(t, e.Data.Get("path"), any(task.Path))
	sameExecs(t, b, attachArgv("f0001"))
	eq(t, f.stderr.String(), "")
}

func TestRestartNeedsATaskInProgress(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	_, err := Restart(b, "fix-auth", false, false, nil)
	code(t, err, "E004")
}

// Without a way to stop the session there is nothing to restart: barn restart refuses and changes nothing.
func TestRestartRefusesWhenTheHarnessCantStop(t *testing.T) {
	f := newFixture(t)
	f.patch.noStop = true
	b := f.make("", nil)
	started(t, b)
	_, err := Restart(b, "fix-auth", false, false, nil)
	eq(t, code(t, err, "E010").Message, "fake can't stop this session")
	eq(t, f.session("f0001").Get("state"), any("running"))
	eq(t, lastEvent(t, b).Kind, "task.started")
}

// check_launch runs before the stop, with $BARN_COMMAND set to restart, so a refusal leaves the session running.
func TestRestartRefusedByCheckLaunchLeavesTheSessionRunning(t *testing.T) {
	f := newFixture(t)
	b := f.make("[steps]\ncheck_launch = { shell = \"busy\" }\n",
		map[string][]run.Completed{sh("busy"): append(ok(""), fails(1, "no restarts\n")...)})
	started(t, b)
	_, err := Restart(b, "fix-auth", false, false, nil)
	eq(t, strings.Contains(code(t, err, "E009").Message, "no restarts"), true)
	eq(t, f.session("f0001").Get("state"), any("running"))
	calls := b.Runner.(*run.ScriptedRunner).Calls
	eq(t, *calls[len(calls)-1].Env["BARN_COMMAND"], "restart")
}

// A resume that fails after the stop records the session as stopped, so barn restore can bring it back.
func TestRestartRecordsTheStoppedSessionWhenTheResumeFails(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	f.patch.resume = func(model.SessionRef, model.LaunchSpec) (model.SessionRef, error) {
		return model.SessionRef{}, errs.New("E014", "fake:work", "full")
	}
	_, err := Restart(b, "fix-auth", false, false, nil)
	code(t, err, "E014")
	task := find(t, b, "fix-auth")
	eq(t, task.Status, model.InProgress)
	eq(t, endeds(task), "f0001:stopped")
}

// --fresh stops the session and starts a new one with the arguments, on every harness.
func TestRestartFreshStartsANewSessionWithTheArguments(t *testing.T) {
	f := newFixture(t)
	b := f.make("", nil)
	started(t, b)
	task := must[*model.Task](t)(Restart(b, "fix-auth", true, false, []string{"--model", "opus"}))
	eq(t, endeds(task), "f0001:stopped f0002:None")
	eq(t, f.session("f0001").Get("state"), any("stopped"))
	eq(t, strings.Join(strs(f.session("f0002").Get("args")), " "), "--model opus")
	e := lastEvent(t, b)
	eq(t, e.Data.Get("session_id"), any("f0002"))
	eq(t, e.Data.Get("previous_session_id"), any("f0001"))
}

const claudeAgents = `[{"pid": 69349, "id": "46457969", "cwd": "/x", "kind": "background", ` +
	`"sessionId": "46457969-e64c-45cb-a2f5-9edf1f6d64d9", "name": "fix-auth", "status": "idle", "state": "done"}]`

// onClaudeCode is the fixture's barn on a claude-code account: the real adapter, on scripted commands.
func onClaudeCode(f *fixture) *app.Barn {
	return f.make("[accounts.claude-code]\nwork = \""+filepath.Join(f.tmp, "acct")+"\"\n", map[string][]run.Completed{
		"claude --version":     ok("2.1.0 (Claude Code)\n"),
		"claude auth status":   ok(`{"loggedIn": true}`),
		"claude --bg":          ok("backgrounded · 46457969 · fix-auth\n  claude attach 46457969    open in this terminal\n"),
		"claude stop":          ok("stopped 46457969\n"),
		"claude agents --json": {{Stdout: claudeAgents}, {Stdout: claudeAgents}, {Stdout: "[]"}},
		"ps":                   {{Returncode: 1}}, // the stopped session's process is gone
	})
}

func stops(b *app.Barn) int {
	n := 0
	for _, c := range b.Runner.(*run.ScriptedRunner).Calls {
		if len(c.Argv) > 1 && c.Argv[0] == "claude" && c.Argv[1] == "stop" {
			n++
		}
	}
	return n
}

const keepsArgs = "claude-code can't give a resumed session new arguments: add --fresh to start a new session with them"

// A resumed Claude Code session keeps the arguments it started with, so barn restart refuses new ones without
// --fresh, before it stops anything.
func TestRestartRefusesArgumentsThatAClaudeCodeResumeWouldDrop(t *testing.T) {
	f := newFixture(t)
	b := onClaudeCode(f)
	must[*model.Task](t)(Start(b, "fix-auth", "claude-code:work", "", nil, false))
	_, err := Restart(b, "fix-auth", false, false, []string{"--model", "opus"})
	eq(t, code(t, err, "E010").Message, keepsArgs)
	eq(t, stops(b), 0)
	eq(t, endeds(find(t, b, "fix-auth")), "46457969:None")
	eq(t, lastEvent(t, b).Kind, "task.started")
}

// barn reopen refuses them too, and the task stays done.
func TestReopenRefusesArgumentsThatAClaudeCodeResumeWouldDrop(t *testing.T) {
	f := newFixture(t)
	b := onClaudeCode(f)
	must[*model.Task](t)(Start(b, "fix-auth", "claude-code:work", "", nil, false))
	must[*model.Task](t)(Finish(b, "fix-auth", false, false))
	_, err := Reopen(b, "fix-auth", false, false, []string{"--model", "opus"})
	eq(t, code(t, err, "E010").Message, keepsArgs)
	eq(t, find(t, b, "fix-auth").Status, model.Done)
}
