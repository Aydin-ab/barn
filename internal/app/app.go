// Package app is the Barn object every command works through: config, tasks folder, event log, hooks,
// runner, adapters.
package app

import (
	"path/filepath"

	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/events"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/harness/registry"
	"github.com/Aydin-ab/barn/internal/hooks"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/store"
)

type Barn struct {
	Config    *config.Config
	Store     *store.TaskStore
	Log       *events.EventLog
	Runner    run.Runner
	Hooks     *hooks.Hooks
	harnesses map[string]harness.Harness

	// RecipePicks and RecipeDrops are the command's --recipe and --no-recipe names.
	RecipePicks []string
	RecipeDrops []string

	// Started, when set, runs once a command has put a task in progress or switched it, before the open_session step,
	// which may hold the terminal for as long as the session is open.
	Started func()
}

// NewBarn builds a Barn and its hooks over the other parts.
func NewBarn(cfg *config.Config, st *store.TaskStore, log *events.EventLog, runner run.Runner) *Barn {
	b := &Barn{Config: cfg, Store: st, Log: log, Runner: runner, harnesses: map[string]harness.Harness{}}
	if st.SignIn == nil {
		st.SignIn = func(harness string) map[string]string {
			dirs := map[string]string{}
			for _, account := range cfg.AllAccounts() {
				if account.Harness == harness {
					dirs[account.Name] = account.ConfigDir
				}
			}
			return dirs
		}
	}
	b.Hooks = hooks.NewHooks(cfg, runner, log, b.Harness)
	b.Hooks.Resolve = b.resolve
	b.Hooks.Task = b.task
	b.Hooks.Resumed = b.resumed
	return b
}

// TaskRecipes are the recipes task gets, with why, from the config, the task's TASK.md and the picks and
// drops it remembers, then the command's own, in that order. A nil task has no TASK.md yet.
func (b *Barn) TaskRecipes(task *model.Task) ([]config.AppliedRecipe, error) {
	if err := b.Config.CheckRecipeNames(b.RecipeDrops, "--no-recipe"); err != nil {
		return nil, err
	}
	var meta *model.Dict
	var state model.TaskState
	if task != nil {
		meta = task.Meta
		state = task.State
	}
	picks, drops := b.ordered(state)
	return b.Config.Apply(meta, picks, drops)
}

// ordered applies the command's picks and drops after the ones state remembers, so a later drop removes an
// earlier pick and a later pick an earlier drop. Within one command, a pick wins over a drop.
func (b *Barn) ordered(state model.TaskState) (picks, drops []string) {
	dropping := without(b.RecipeDrops, b.RecipePicks)
	picks = merge(without(state.Recipes, dropping), b.RecipePicks)
	drops = without(without(state.NoRecipes, state.Recipes), b.RecipePicks)
	return picks, merge(drops, dropping)
}

func without(names, gone []string) []string {
	out := []string{}
	for _, n := range names {
		found := false
		for _, g := range gone {
			found = found || g == n
		}
		if !found {
			out = append(out, n)
		}
	}
	return out
}

// InEffect is the recipes of applied, without the dropped ones.
func InEffect(applied []config.AppliedRecipe) []*config.Recipe {
	out := []*config.Recipe{}
	for _, a := range applied {
		if a.Reason != "dropped" {
			out = append(out, a.Recipe)
		}
	}
	return out
}

func merge(names, more []string) []string {
	out := append([]string{}, names...)
	for _, n := range more {
		found := false
		for _, x := range out {
			found = found || x == n
		}
		if !found {
			out = append(out, n)
		}
	}
	return out
}

// Remember applies the command's picks and drops to the ones task keeps, in command order, as new and start
// do; the caller saves the sidecar.
func (b *Barn) Remember(task *model.Task) {
	picks, drops := b.ordered(task.State)
	task.State.Recipes, task.State.NoRecipes = nilIfEmpty(picks), nilIfEmpty(drops)
}

func nilIfEmpty(names []string) []string {
	if len(names) == 0 {
		return nil
	}
	return names
}

// resumed records ref, the session a sent message resumed, in place of the task's current one, so the task follows
// the process that runs it now.
func (b *Barn) resumed(name string, ref model.SessionRef) error {
	task, err := b.Store.FindExact(name)
	if err != nil {
		return err
	}
	current := task.State.Current()
	if current == nil || current.ID != ref.ID {
		return nil
	}
	*current = ref
	return b.Store.SaveState(task)
}

// task is the task named name as it is on disk now, or nil.
func (b *Barn) task(name string) *model.Task {
	if name == "" {
		return nil
	}
	task, err := b.Store.FindExact(name)
	if err != nil {
		return nil
	}
	return task
}

func (b *Barn) resolve(name string) ([]*config.Recipe, error) {
	applied, err := b.TaskRecipes(b.task(name))
	if err != nil {
		return nil, err
	}
	return InEffect(applied), nil
}

func (b *Barn) Harness(name string) (harness.Harness, error) {
	if h, ok := b.harnesses[name]; ok {
		return h, nil
	}
	h, err := registry.GetHarness(name, b.Config.HarnessSettings(name), b.Runner, b.Config.CacheDir)
	if err != nil {
		return nil, err
	}
	b.harnesses[name] = h
	return h, nil
}

func (b *Barn) Account(on string) (model.Account, error) {
	return b.Config.Account(on)
}

// FromConfig builds a Barn over cfg; a nil runner is a SubprocessRunner.
func FromConfig(cfg *config.Config, runner run.Runner) *Barn {
	if runner == nil {
		runner = run.SubprocessRunner{}
	}
	return NewBarn(cfg, store.NewTaskStore(cfg.TasksDir, cfg.StateDir), events.NewEventLog(filepath.Join(cfg.StateDir, "events.jsonl")), runner)
}

// Load reads the config at configPath ("" for the default) and builds a Barn over it.
func Load(configPath string, runner run.Runner) (*Barn, error) {
	cfg, err := config.LoadConfig(configPath, nil)
	if err != nil {
		return nil, err
	}
	return FromConfig(cfg, runner), nil
}
