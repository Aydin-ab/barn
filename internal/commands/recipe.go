package commands

import (
	"fmt"
	"strings"

	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/render"
)

// Recipe is barn recipe show <name>: a recipe as it would run, with its includes, inputs and harness args, as
// written. It runs nothing. barn recipe schema prints recipe.toml's JSON Schema.
func Recipe(args *Args) (int, error) {
	if args.Action == "schema" {
		return printSchema(args, config.RecipeSchema)
	}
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
	vars := []any{}
	for _, v := range r.Vars {
		vars = append(vars, model.NewDict("name", v.Name, "description", v.Description))
	}
	harnessArgs := model.NewDict()
	for _, item := range r.Args.Items() {
		list := []any{}
		for _, a := range item.Value.([]string) {
			list = append(list, a)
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
		"folder", r.Dir,
		"match", matchValue(r),
		"includes", includesValue(tree, map[string]bool{tree.Name: true}),
		"inputs", inputs,
		"vars", vars,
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
	var vars []string
	for _, v := range r.Vars {
		vars = append(vars, v.Name+": "+v.Description)
	}
	section("Vars", vars)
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
