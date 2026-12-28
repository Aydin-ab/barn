package config

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// messageSteps answer with the session's message: a message table, or a shell handler that prints it.
var messageSteps = []string{"start_message", "continue_message"}

// messageSources are where a message's text comes from; a message has at most one.
var messageSources = []string{"text", "file"}

// stepParser reads one of step's handlers: a message or a shell handler on the message steps, else a handler.
func stepParser(step string) func(any) (HandlerSpec, error) {
	if !contains(messageSteps, step) {
		return handler
	}
	return func(value any) (HandlerSpec, error) { return messageTable(step, value) }
}

// messageTable is step's message, refusing the handlers that give none.
func messageTable(step string, value any) (HandlerSpec, error) {
	if s, ok := value.(string); ok {
		return HandlerSpec{}, stringHandler(s)
	}
	d, ok := value.(*model.Dict)
	switch {
	case !ok:
		return HandlerSpec{}, badMessage(value)
	case d.Has("agent"):
		return HandlerSpec{}, problem(fmt.Sprintf(
			"steps.%s can't take an agent: it answers with a message, and an agent gives none; write { text = \"…\" }", step))
	case d.Has("switch_to"):
		return HandlerSpec{}, problem(fmt.Sprintf(
			"steps.%s can't take switch_to: it works only on on_limit; write { text = \"…\" }", step))
	case d.Has("shell") && d.Len() == 1:
		return handler(value)
	case d.Has("shell"):
		return HandlerSpec{}, problem("bad message " + Repr(value) + ": shell works only on its own, as a shell handler that prints the whole message")
	}
	return messageFields(d)
}

// messageFields is the message d: a skill, a text source (text or file), or both. Its Kind is the source,
// or "skill" when skill stands alone.
func messageFields(d *model.Dict) (HandlerSpec, error) {
	if d.Len() == 0 {
		return HandlerSpec{}, badMessage(d)
	}
	spec := HandlerSpec{Kind: "skill"}
	for _, it := range d.Items() {
		key := fmt.Sprint(it.Key)
		s, isStr := it.Value.(string)
		switch {
		case key == "skill":
			if !strings.HasPrefix(s, "/") {
				return HandlerSpec{}, problem(`skill must start with /, such as "/work-on-task"`)
			}
			spec.Skill = s
		case !contains(messageSources, key), !isStr, spec.Kind != "skill", key == "file" && s == "":
			return HandlerSpec{}, badMessage(d)
		default:
			spec.Kind, spec.Value = key, s
		}
	}
	return spec, nil
}

func badMessage(value any) error {
	return problem("bad message " + Repr(value) + ": write a table with a skill, a text or a file, or a skill and one of the others")
}

func stringHandler(s string) error {
	return problem(fmt.Sprintf("bad handler %s: write { shell = %s }", Repr(s), Repr(s)))
}

// MessageFile is the path of a file message: values and the recipe's own filled in, any other $NAME from the
// environment, and a ~ the path starts with expanded, all once. A relative path is taken from the folder of
// the recipe or config that spec is in.
func (c *Config) MessageFile(spec HandlerSpec, values map[string]string) string {
	path := run.Expand(spec.Value, func(name string) (string, bool) {
		if v, ok := spec.Fill(name, values); ok {
			return v, true
		}
		return lookupEnv(c.env, name)
	})
	if strings.HasPrefix(spec.Value, "~") {
		path = expand(path, c.env)
	} else {
		path = cleanPath(path)
	}
	if filepath.IsAbs(path) {
		return path
	}
	dir := spec.Env["BARN_RECIPE"]
	if dir == "" {
		dir = filepath.Dir(c.Path)
	}
	return filepath.Join(dir, path)
}

// Fill is the value of name in one of spec's fields: from values, the run's, or the recipe's own; "" for a
// known name with no value, and false for a name that isn't Barn's.
func (spec HandlerSpec) Fill(name string, values map[string]string) (string, bool) {
	if v, ok := values[name]; ok {
		return v, true
	}
	return spec.Env[name], run.IsValue(name, true)
}
