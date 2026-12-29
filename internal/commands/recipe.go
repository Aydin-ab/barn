package commands

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/render"
	"github.com/Aydin-ab/barn/internal/run"
)

// Recipe is barn recipe list, show <name> or new <name>.
func Recipe(args *Args) (int, error) {
	switch args.Action {
	case "list":
		return listRecipes(args)
	case "new":
		return newRecipe(args)
	}
	return showRecipe(args)
}

// listRecipes is barn recipe list [<cookbook>]: every recipe there is, your own then each cookbook's, or only one
// cookbook's, with its description. A default recipe says so, and one that can't load says why.
func listRecipes(args *Args) (int, error) {
	barn, err := load(args)
	if err != nil {
		return 1, err
	}
	found := foundRecipes(barn.Config)
	if book := args.Name; book != "" {
		if err := knownCookbook(barn.Config, book); err != nil {
			return 1, err
		}
		found = slices.DeleteFunc(found, func(r *model.Dict) bool { return !strings.HasPrefix(r.Get("name").(string), book+"/") })
	}
	if len(found) == 0 {
		return Reply(args, model.NewDict("recipes", []any{}), "No recipes."), nil
	}
	items, width := []any{}, 0
	for _, r := range found {
		r.Set("default", slices.Contains(barn.Config.Recipes, r.Get("name").(string)))
		items = append(items, r)
		width = max(width, len(r.Get("name").(string)))
	}
	lines := make([]string, len(found))
	for i, r := range found {
		about, _ := r.Get("description").(string)
		if e, ok := r.Get("error").(string); ok {
			about = "can't load it: " + e
		}
		if r.Get("default") == true {
			about = strings.TrimSpace(about + " (default)")
		}
		name := r.Get("name").(string)
		lines[i] = strings.TrimRight(name+strings.Repeat(" ", width-len(name)+2)+about, " ")
	}
	return Reply(args, model.NewDict("recipes", items), strings.Join(lines, "\n")), nil
}

const (
	newRecipeTOML = `description = "Says what the recipe does, in one short line"

[steps]
check_launch = { shell = '"$BARN_RECIPE/check.sh"' }
`
	newRecipeCheck = `#!/bin/sh
# Runs before each launch. To refuse it, print what's missing on stderr and exit 1, such as:
# command -v git >/dev/null 2>&1 || { echo "git isn't installed" >&2; exit 1; }
exit 0
`
	newRecipeReadme = "# %s\n\nWhat the recipe does, in a few short paragraphs.\n\n## Requirements\n\nNone.\n\n" +
		"## Usage\n\nTurn it on for every task:\n\n```toml\nrecipes = [\"%s\"]\n```\n"
)

// newRecipe is barn recipe new <name>: a recipe folder in your recipes folder, or in --dir, holding a recipe.toml
// that loads, the check.sh its check_launch runs, and a README with the sections a shared recipe has. In a
// cookbook's recipes folder, the README names the recipe as that cookbook's.
func newRecipe(args *Args) (int, error) {
	barn, err := load(args)
	if err != nil {
		return 1, err
	}
	name := args.Name
	if !config.IsRecipeName(name) {
		return 1, errs.New("E021", name, "isn't a recipe name (lowercase letters, digits and -)")
	}
	parent, full := barn.Config.RecipesDir, name
	if args.Dir != "" {
		if parent, err = filepath.Abs(expandUser(args.Dir)); err != nil {
			return 1, err
		}
		book := filepath.Base(filepath.Dir(parent))
		if filepath.Base(parent) == config.RecipesFolder && config.IsCookbookName(book) && !samePath(parent, barn.Config.RecipesDir) {
			full = book + "/" + name
		}
	}
	dir := filepath.Join(parent, name)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return 1, errs.New("E021", name, "can't make "+render.Tilde(parent)+": "+err.Error())
	}
	switch err := os.Mkdir(dir, 0o755); {
	case errors.Is(err, fs.ErrExist):
		return 1, errs.New("E021", name, "exists already in "+render.Tilde(parent)+". Give another name")
	case err != nil:
		return 1, errs.New("E021", name, "can't make its folder: "+err.Error())
	}
	files := []struct {
		name, text string
		mode       os.FileMode
	}{
		{config.RecipeFile, newRecipeTOML, 0o644},
		{"check.sh", newRecipeCheck, 0o755},
		{"README.md", fmt.Sprintf(newRecipeReadme, name, full), 0o644},
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.name), []byte(f.text), f.mode); err != nil {
			os.RemoveAll(dir)
			return 1, errs.New("E021", name, "can't write "+f.name+": "+err.Error())
		}
	}
	return Reply(args, model.NewDict("name", full, "path", dir), "Created "+name+" in "+render.Tilde(dir)+"."), nil
}

// samePath reports whether a and b name the same folder: the same absolute path, or one folder reached two ways.
func samePath(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA == nil && errB == nil && absA == absB {
		return true
	}
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// showRecipe is barn recipe show <name>: a recipe as it would run, with its includes, inputs and harness args, as
// written. It runs nothing.
func showRecipe(args *Args) (int, error) {
	barn, err := load(args)
	if err != nil {
		return 1, err
	}
	cfg := barn.Config
	tree, err := cfg.Tree(args.Name, "recipe show")
	if err != nil {
		return 1, err
	}
	r := tree.Recipe
	var description any
	if r.Description != "" {
		description = r.Description
	}
	inputs := []any{}
	for _, in := range r.Inputs {
		var value any
		if in.Source != "missing" {
			value = in.Value
		}
		inputs = append(inputs, model.NewDict("name", in.Name, "description", in.Description, "value", value, "source", in.Source))
	}
	harnessArgs := model.NewDict()
	own := r.Env()
	for _, item := range r.Args.Items() {
		list := []any{}
		for _, a := range item.Value.([]string) {
			list = append(list, run.Preview(a, own))
		}
		harnessArgs.Set(item.Key, list)
	}
	steps := model.NewDict()
	for _, item := range r.Steps.Items() {
		steps.Set(item.Key, stepValue(item.Value.(config.RecipeStep)))
	}
	events := model.NewDict()
	for _, item := range r.Events.Items() {
		events.Set(item.Key, handlerValues(item.Value.([]config.HandlerSpec)))
	}
	data := model.NewDict(
		"name", r.Name,
		"description", description,
		"path", r.Dir,
		"match", matchValue(r),
		"includes", includesValue(tree, map[string]bool{tree.Name: true}),
		"inputs", inputs,
		"args", harnessArgs,
		"steps", steps,
		"events", events,
	)
	return Reply(args, data, recipeText(tree, data)), nil
}

// includesValue is the tree of includes under t, each recipe once, at the place it first applies.
func includesValue(t *config.Included, seen map[string]bool) []any {
	out := []any{}
	for _, child := range t.Includes {
		if seen[child.Name] {
			continue
		}
		seen[child.Name] = true
		out = append(out, model.NewDict("name", child.Name, "includes", includesValue(child, seen)))
	}
	return out
}

func includeLines(includes []any, depth int) []string {
	var out []string
	for _, x := range includes {
		d := x.(*model.Dict)
		out = append(out, strings.Repeat("  ", depth)+d.Get("name").(string))
		out = append(out, includeLines(d.Get("includes").([]any), depth+1)...)
	}
	return out
}

func recipeText(t *config.Included, data *model.Dict) string {
	r := t.Recipe
	rows := [][2]string{{"Recipe", r.Name}}
	if r.Description != "" {
		rows = append(rows, [2]string{"About", r.Description})
	}
	rows = append(rows, [2]string{"Folder", render.Tilde(r.Dir)})
	match := "every task"
	if m := data.Get("match").(*model.Dict); m.Len() > 0 {
		match = tomlValue(m)
	}
	rows = append(rows, [2]string{"Match", match})
	section := func(title string, lines []string) {
		for i, line := range lines {
			if i == 0 {
				rows = append(rows, [2]string{title, line})
			} else {
				rows = append(rows, [2]string{"", line})
			}
		}
	}
	section("Includes", includeLines(data.Get("includes").([]any), 0))
	var inputs []string
	for _, in := range r.Inputs {
		line := in.Name + " (" + in.Source + ")"
		if in.Source != "missing" {
			line = in.Name + " = " + config.Repr(in.Value) + " (" + in.Source + ")"
		}
		if in.Description != "" {
			line += ": " + in.Description
		}
		inputs = append(inputs, line)
	}
	section("Inputs", inputs)
	var harnessArgs []string
	for _, item := range data.Get("args").(*model.Dict).Items() {
		harnessArgs = append(harnessArgs, fmt.Sprintf("%s = %s", tomlKey(model.PyStr(item.Key)), tomlValue(item.Value)))
	}
	section("Args", harnessArgs)
	var steps []string
	for _, item := range data.Get("steps").(*model.Dict).Items() {
		steps = append(steps, fmt.Sprintf("%s = %s", tomlKey(model.PyStr(item.Key)), tomlValue(item.Value)))
	}
	section("Steps", steps)
	var events []string
	for _, item := range data.Get("events").(*model.Dict).Items() {
		events = append(events, fmt.Sprintf("%s = %s", tomlKey(model.PyStr(item.Key)), tomlValue(item.Value)))
	}
	section("Events", events)
	const width = len("Includes  ")
	lines := make([]string, len(rows))
	for i, row := range rows {
		lines[i] = strings.TrimRight(row[0]+strings.Repeat(" ", width-len(row[0]))+row[1], " ")
	}
	return strings.Join(lines, "\n")
}
