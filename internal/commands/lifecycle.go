package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/lifecycle"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/render"
)

func session(task *model.Task) string {
	if ref := task.State.Current(); ref != nil {
		return ref.ID
	}
	return "-"
}

// opens is false under --json, which behaves as --no-open, so stdout is only the JSON object.
func opens(args *Args) bool {
	return !(args.NoOpen || args.JSON)
}

// purePath is pathlib's PurePath(p): "." parts and repeated slashes dropped, ".." kept.
func purePath(p string) string {
	parts := []string{}
	for _, part := range strings.Split(p, "/") {
		if part != "" && part != "." {
			parts = append(parts, part)
		}
	}
	joined := strings.Join(parts, "/")
	if strings.HasPrefix(p, "/") {
		return "/" + joined
	}
	if joined == "" {
		return "."
	}
	return joined
}

// absolute is pathlib's Path(p).expanduser().absolute(): joined to the working folder, not resolved.
func absolute(p string) string {
	p = expandUser(p)
	if !filepath.IsAbs(p) {
		if cwd, err := os.Getwd(); err == nil {
			p = cwd + "/" + p
		}
	}
	return purePath(p)
}

func harnessArgs(args *Args) []string {
	return append([]string{}, args.HarnessArgs...)
}

func Start(args *Args) (int, error) {
	barn, err := loadStarts(args)
	if err != nil {
		return 1, err
	}
	task, text, err := start(args, barn, args.Task)
	if err != nil {
		return 1, err
	}
	return Reply(args, model.NewDict("task", task.ToJSON()), text), nil
}

// start is barn start's body, shared with barn new --start: the started task and the line that says so.
func start(args *Args, barn *app.Barn, name string) (*model.Task, string, error) {
	picks(barn, args)
	folder := ""
	if args.WorkDir != "" {
		folder = absolute(args.WorkDir)
	}
	task, err := lifecycle.Start(barn, name, args.Account, folder, harnessArgs(args), opens(args))
	if err != nil {
		return nil, "", err
	}
	where := task.State.Folder
	if where == "" {
		where = task.Path
	}
	text := fmt.Sprintf("Started %s on %s in %s (session %s).", task.Name, task.State.On, render.Tilde(where), session(task))
	return task, text, nil
}

func Attach(args *Args) (int, error) {
	barn, err := load(args)
	if err != nil {
		return 1, err
	}
	if args.JSON {
		return attachJSON(args, barn)
	}
	return lifecycle.Attach(barn, args.Task, args.Session)
}

// attachJSON prints the task, the argv attach would run and the folder it runs in, and doesn't attach, as start --json skips
// the open_session step.
func attachJSON(args *Args, b *app.Barn) (int, error) {
	task, command, folder, err := lifecycle.AttachArgv(b, args.Task, args.Session)
	if err != nil {
		return 1, err
	}
	argv := []any{}
	for _, a := range command {
		argv = append(argv, a)
	}
	return Reply(args, model.NewDict("task", task.ToJSON(), "attach", argv, "work_dir", folder), ""), nil
}

func Finish(args *Args) (int, error) {
	barn, err := load(args)
	if err != nil {
		return 1, err
	}
	picks(barn, args)
	task, err := lifecycle.Finish(barn, args.Task, args.Force, args.KeepSession)
	if err != nil {
		return 1, err
	}
	text := fmt.Sprintf("Finished %s.", task.Name)
	ref := task.State.Current()
	if ref != nil && ref.Ended == "stopped" {
		text = fmt.Sprintf("Finished %s. Session %s stopped.", task.Name, ref.ID)
	} else if ref != nil {
		text += fmt.Sprintf(" Session %s on %s is still running.", ref.ID, ref.On())
	}
	return Reply(args, model.NewDict("task", task.ToJSON()), text), nil
}

func Restart(args *Args) (int, error) {
	barn, err := loadStarts(args)
	if err != nil {
		return 1, err
	}
	picks(barn, args)
	task, err := lifecycle.Restart(barn, args.Task, args.Fresh, opens(args), harnessArgs(args))
	if err != nil {
		return 1, err
	}
	text := fmt.Sprintf("Restarted %s on %s (session %s).", task.Name, task.State.On, session(task))
	return Reply(args, model.NewDict("task", task.ToJSON()), text), nil
}

func Reopen(args *Args) (int, error) {
	barn, err := loadStarts(args)
	if err != nil {
		return 1, err
	}
	picks(barn, args)
	task, err := lifecycle.Reopen(barn, args.Task, args.Fresh, opens(args), harnessArgs(args))
	if err != nil {
		return 1, err
	}
	text := fmt.Sprintf("Reopened %s on %s (session %s).", task.Name, task.State.On, session(task))
	return Reply(args, model.NewDict("task", task.ToJSON()), text), nil
}

func Reset(args *Args) (int, error) {
	barn, err := load(args)
	if err != nil {
		return 1, err
	}
	picks(barn, args)
	task, err := lifecycle.Reset(barn, args.Task, args.KeepSession)
	if err != nil {
		return 1, err
	}
	text := fmt.Sprintf("Reset %s.", task.Name)
	ref := task.State.Current()
	if ref != nil && ref.Ended == "stopped" {
		text = fmt.Sprintf("Reset %s. Session %s stopped.", task.Name, ref.ID)
	} else if ref != nil {
		text += fmt.Sprintf(" Session %s on %s is still running.", ref.ID, ref.On())
	}
	return Reply(args, model.NewDict("task", task.ToJSON()), text), nil
}

func Switch(args *Args) (int, error) {
	barn, err := loadStarts(args)
	if err != nil {
		return 1, err
	}
	picks(barn, args)
	found, err := barn.Store.Find(args.Task)
	if err != nil {
		return 1, err
	}
	before := found.State
	var old *model.SessionRef
	if ref := before.Current(); ref != nil {
		copied := *ref
		old = &copied
	}
	task, stopped, err := lifecycle.SwitchStopped(barn, args.Task, args.Account, opens(args), harnessArgs(args))
	if err != nil {
		return 1, err
	}
	from := before.On
	if from == "" {
		from = "-"
	}
	text := fmt.Sprintf("Switched %s from %s to %s (session %s).", task.Name, from, task.State.On, session(task))
	if old != nil && old.Ended == "" && !stopped {
		text += fmt.Sprintf("\nSession %s on %s is still running. Stop it there.", old.ID, old.On())
	}
	return Reply(args, model.NewDict("task", task.ToJSON()), text), nil
}

// Restore prints each session it brought back, and each failure on stderr, as an error does: it exits 1 when
// one failed. Only a task named on the command line gets a line when its session still runs.
func Restore(args *Args) (int, error) {
	barn, err := loadStarts(args)
	if err != nil {
		return 1, err
	}
	results, err := lifecycle.Restore(barn, args.Tasks)
	if err != nil {
		return 1, err
	}
	restored, running, failed := []any{}, []any{}, []any{}
	var lines []string
	code := 0
	for _, r := range results {
		switch r.Outcome {
		case "restored":
			restored = append(restored, r.Task.ToJSON())
			lines = append(lines, fmt.Sprintf("Restored %s on %s (session %s).", r.Task.Name, r.Task.State.On, session(r.Task)))
		case "running":
			running = append(running, r.Task.Name)
			if len(args.Tasks) > 0 {
				lines = append(lines, r.Task.Name+": its session is still running.")
			}
		default:
			e := errs.Of(r.Err)
			failed = append(failed, model.NewDict("task", r.Task.Name, "error", model.NewDict("code", e.Code, "message", e.Message)))
			if !args.JSON {
				message := e.Message
				if !strings.HasPrefix(message, r.Task.Name+" ") && !strings.HasPrefix(message, r.Task.Name+":") {
					message = r.Task.Name + ": " + message
				}
				fmt.Fprintf(args.Stderr, "barn: %s %s\n", e.Code, message)
			}
			code = 1
		}
	}
	if len(args.Tasks) == 0 && len(restored) == 0 && len(failed) == 0 {
		lines = append(lines, "Nothing to restore.")
	}
	Reply(args, model.NewDict("restored", restored, "running", running, "failed", failed), strings.Join(lines, "\n"))
	return code, nil
}
