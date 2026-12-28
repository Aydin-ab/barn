package commands

import (
	"fmt"
	"strings"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/store"
	"github.com/Aydin-ab/barn/internal/watch"
)

// limitWarnings are the handlers for a usage limit in the config and in each listed recipe, with its includes,
// for a config where no account's harness reads usage, so nothing raises a limit.
func limitWarnings(cfg *config.Config) []string {
	var out []string
	find := func(in string, steps, events *model.Dict) {
		var found []string
		if step, ok := steps.Get("on_limit").(config.RecipeStep); ok && len(step.Handlers) > 0 {
			found = append(found, "steps.on_limit")
		}
		if specs, _ := events.Get(watch.Limit).([]config.HandlerSpec); len(specs) > 0 {
			found = append(found, "events."+tomlKey(watch.Limit))
		}
		for _, where := range found {
			out = append(out, fmt.Sprintf("%s%s never runs: no account's harness reads usage, so nothing raises %s",
				in, where, watch.Limit))
		}
	}
	find("", cfg.Steps, cfg.Events)
	seen := map[string]bool{}
	for _, name := range cfg.Recipes {
		tree, err := cfg.Tree(name, "recipes")
		if err != nil {
			continue
		}
		for _, n := range tree.Order() {
			if !seen[n.Name] {
				seen[n.Name] = true
				find("recipe "+n.Name+" ", n.Recipe.Steps, n.Recipe.Events)
			}
		}
	}
	return out
}

// watchWarnings is the warning that no barn watch runs, so what a task in progress needs from it can't happen.
func watchWarnings(b *app.Barn) ([]string, error) {
	// A recipe that can't load is a failure of its own, so it isn't one here.
	need, err := watch.Needs(b)
	if err != nil || need == "" {
		return nil, nil
	}
	if running, err := watch.Running(b); err != nil || running {
		return nil, err
	}
	if need == "on_limit" {
		return []string{"a task in progress has an on_limit, but no barn watch is running, so a limit goes unseen; run barn watch"}, nil
	}
	return []string{"a task in progress has a " + need + " handler, but no barn watch is running, so it never fires; run barn watch"}, nil
}

// accountProblems are the recipes that name an account the config doesn't define: a failure for a listed recipe or
// one it includes, whatever their when says, and a warning for any other, which applies only when picked.
func accountProblems(cfg *config.Config) (failures []*model.Dict, warnings []string) {
	listed := map[string]bool{}
	for _, name := range cfg.Recipes {
		tree, err := cfg.Tree(name, "recipes")
		if err != nil {
			continue
		}
		for _, n := range tree.Order() {
			if listed[n.Name] {
				continue
			}
			listed[n.Name] = true
			if err := cfg.UndefinedAccount(n.Recipe); err != nil {
				failures = append(failures, check("recipe "+n.Name+" accounts", false, errMessage(err)))
			}
		}
	}
	for _, name := range cfg.FoundRecipes() {
		r, err := cfg.LoadRecipe(name, "recipes")
		if err != nil || listed[name] {
			continue
		}
		if err := cfg.UndefinedAccount(r); err != nil {
			warnings = append(warnings, strings.TrimPrefix(errMessage(err), "config: "))
		}
	}
	return failures, warnings
}

// skillWarnings are the skills that a message starts with and only some accounts have, for each account without,
// among the accounts whose adapter can look. One that none has may come with the harness, a plugin or a project.
func skillWarnings(b *app.Barn) []string {
	var out []string
	find := func(in string, steps *model.Dict) {
		for _, step := range []string{"start_message", "continue_message"} {
			set, _ := steps.Get(step).(config.RecipeStep)
			for _, spec := range set.Handlers {
				name, known := skillName(spec)
				if !known {
					continue
				}
				var has, lacks []string
				for _, a := range b.Config.AllAccounts() {
					h, err := b.Harness(a.Harness)
					if err != nil {
						continue
					}
					skills, ok := h.(interface {
						HasSkill(account model.Account, name string) bool
					})
					switch {
					case !ok:
					case skills.HasSkill(a, name):
						has = append(has, a.On())
					default:
						lacks = append(lacks, a.On())
					}
				}
				if len(has) == 0 {
					continue
				}
				for _, on := range lacks {
					out = append(out, fmt.Sprintf("%ssteps.%s starts with /%s, which %s doesn't have; %s does",
						in, step, name, on, has[0]))
				}
			}
		}
	}
	find("", b.Config.Steps)
	for _, name := range b.Config.FoundRecipes() {
		if r, err := b.Config.LoadRecipe(name, "recipes"); err == nil {
			find("recipe "+name+" ", r.Steps)
		}
	}
	return out
}

// skillName is the name of the skill spec starts with, without its / and what follows it; false when there's none
// or an input in it has no value yet.
func skillName(spec config.HandlerSpec) (string, bool) {
	missing := false
	skill := run.Expand(spec.Skill, func(name string) (string, bool) {
		v, ok := spec.Env[name]
		missing = missing || !ok && run.IsRecipeValue(name)
		return v, ok
	})
	words := strings.Fields(strings.TrimPrefix(skill, "/"))
	if missing || len(words) == 0 {
		return "", false
	}
	return words[0], true
}

// whenWarnings are the recipes' when keys that no TASK.md has and that are a typo away from a key Barn reads.
func whenWarnings(b *app.Barn) ([]string, error) {
	tasks, err := tasksIn(b.Store, nil)
	if err != nil {
		return nil, err
	}
	used := func(key any) bool {
		for _, task := range tasks {
			if task.Meta.Has(key) {
				return true
			}
		}
		return false
	}
	var out []string
	for _, name := range b.Config.FoundRecipes() {
		r, err := b.Config.LoadRecipe(name, "recipes")
		if err != nil {
			continue
		}
		for _, k := range r.Match.Keys() {
			key := model.PyStr(k)
			if near := store.NearKey(key); near != "" && !used(k) {
				out = append(out, fmt.Sprintf("recipe %s match.%s: no TASK.md has %s (did you mean %s?)",
					name, tomlKey(key), config.Repr(key), config.Repr(near)))
			}
		}
	}
	return out, nil
}
