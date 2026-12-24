package watch

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// program finds the barn to run in the background; tests replace it.
var program = os.Executable

// startTries, startPause apart, are how long a command waits for the watcher it started to take the lock.
const (
	startTries = 200
	startPause = 10 * time.Millisecond
)

// watched are the kinds the watcher raises.
var watched = []string{Limit, Reset, Stopped}

// Needs is what needs the watcher: "on_limit", or the kind the watcher raises that has a handler, for the first task in
// progress that has either, from the config or the recipes the task remembers or matches; "" when none does. The running
// command's own recipes don't count, nor does a "*" handler. A task whose recipes can't load is an error only when no
// other task needs the watcher.
func Needs(b *app.Barn) (string, error) {
	recipes, picks, drops := b.Hooks.Recipes, b.RecipePicks, b.RecipeDrops
	b.Hooks.Recipes, b.RecipePicks, b.RecipeDrops = nil, nil, nil
	defer func() { b.Hooks.Recipes, b.RecipePicks, b.RecipeDrops = recipes, picks, drops }()
	tasks, err := b.Store.List([]model.Status{model.InProgress})
	if err != nil {
		return "", err
	}
	var failure error
	note := func(err error) {
		if failure == nil {
			failure = err
		}
	}
	for _, task := range tasks {
		handlers, err := b.Hooks.Handlers("on_limit", task.Name)
		if len(handlers) > 0 {
			return "on_limit", nil
		}
		note(err)
		for _, kind := range watched {
			listens, err := b.Hooks.Listens(kind, task.Name)
			if listens {
				return kind, nil
			}
			note(err)
		}
	}
	return "", failure
}

// Ensure starts barn watch in the background when a task in progress needs it, [watch] auto isn't false and none runs.
// It returns once the new watcher holds the lock, so that the next command finds it.
func Ensure(b *app.Barn) error {
	if !b.Config.WatchAuto {
		return nil
	}
	if need, err := Needs(b); err != nil || need == "" {
		return err
	}
	lock, err := take(b)
	if err != nil || lock == nil {
		return err
	}
	log := LogPath(b)
	err = newLog(log)
	lock.Release()
	if err != nil {
		return err
	}
	barn, err := program()
	if err != nil {
		return err
	}
	path, err := filepath.Abs(b.Config.Path)
	if err != nil {
		return err
	}
	d, err := b.Runner.Detach([]string{barn, "--config", path, "watch"},
		run.DetachOptions{Cwd: folder(b), StdoutFile: log, StderrFile: log})
	if err != nil {
		return err
	}
	for range startTries {
		if readHolder(b).Pid == d.Pid {
			return nil
		}
		if !b.Runner.Alive(d.Pid) {
			// Another command's watcher may have taken the lock first.
			if running, err := Running(b); err != nil || running {
				return err
			}
			return fmt.Errorf("it stopped at once; its log is %s", log)
		}
		time.Sleep(startPause)
	}
	return nil
}

func newLog(path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	return f.Close()
}

// folder is where the watcher runs: the state folder, since the command's own may be deleted while it runs. With a
// relative path in the config it's the command's, "", so that the path means the same.
func folder(b *app.Barn) string {
	paths := []string{b.Config.TasksDir, b.Config.StateDir, b.Config.CacheDir}
	for _, a := range b.Config.AllAccounts() {
		paths = append(paths, a.ConfigDir)
	}
	for _, p := range paths {
		if !filepath.IsAbs(p) {
			return ""
		}
	}
	return b.Config.StateDir
}
