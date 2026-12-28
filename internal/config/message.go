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

// stepParser reads one of step's handlers: a message or a shell handler on the message steps, a handler whose message
// starts a new session on write_task, else a handler with no message.
func stepParser(step string) func(any) (HandlerSpec, error) {
	switch {
	case contains(messageSteps, step):
		return func(value any) (HandlerSpec, error) { return messageTable(step, value) }
	case step == "write_task":
		return newSessionOnly("steps.write_task")
	}
	return func(value any) (HandlerSpec, error) {
		if d, ok := value.(*model.Dict); ok && (isMessage(d) || d.Has("agent")) {
			return HandlerSpec{}, noMessage(step)
		}
		return handler(value)
	}
}

// eventParser reads one of the handlers of an event of kind.
func eventParser(kind string) func(any) (HandlerSpec, error) {
	if contains(sessionless, kind) {
		return newSessionOnly(fmt.Sprintf("events.%q", kind))
	}
	return handler
}

// newSessionOnly reads a handler at where, which has no task session, so a message there can only start a new one.
func newSessionOnly(where string) func(any) (HandlerSpec, error) {
	return func(value any) (HandlerSpec, error) {
		if d, ok := value.(*model.Dict); ok && isMessage(d) && !d.Has("session") {
			return HandlerSpec{}, problem(fmt.Sprintf(`a message on %s needs session = "new": there's no task session there`, where))
		}
		return handler(value)
	}
}

// noMessage refuses a message on step, which answers with a handler's output or exit status, or acts on the task.
func noMessage(step string) error {
	why := "it answers with a handler's output; write a shell handler"
	switch {
	case contains(exitSteps, step):
		why = "it answers with a handler's exit status; write a shell handler"
	case step == "open_session":
		why = "it would start a session of its own, not open the task's; write a shell handler"
	case step == "on_limit":
		why = "it would start a session of its own, not move the task; write switch_to or a shell handler"
	}
	return problem(fmt.Sprintf("steps.%s can't take a message: %s", step, why))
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
		return HandlerSpec{}, problem(fmt.Sprintf("steps.%s can't take agent: write the message itself, such as %s", step, Repr(agentAsMessage(d, false))))
	case d.Has("switch_to"):
		return HandlerSpec{}, problem(fmt.Sprintf(
			"steps.%s can't take switch_to: it works only on on_limit; write { text = \"…\" }", step))
	case d.Has("shell") && d.Len() == 1:
		return handler(value)
	case d.Has("shell"):
		return HandlerSpec{}, problem("bad message " + Repr(value) + ": shell works only on its own, as a shell handler that prints the whole message")
	}
	for _, k := range sentKeys {
		if d.Has(k) {
			return HandlerSpec{}, problem(fmt.Sprintf("steps.%s's message goes to the session Barn starts, so it takes no %s", step, k))
		}
	}
	return messageFields(d, d)
}

// messageFields is the message d: a skill, a text source (text or file), or both. Its Kind is the source,
// or "skill" when skill stands alone. A refusal names whole, the handler d is part of.
func messageFields(d *model.Dict, whole any) (HandlerSpec, error) {
	if d.Len() == 0 {
		return HandlerSpec{}, badMessage(whole)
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
			return HandlerSpec{}, badMessage(whole)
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
