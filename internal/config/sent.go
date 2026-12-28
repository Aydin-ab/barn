package config

import (
	"fmt"

	"github.com/Aydin-ab/barn/internal/model"
)

// sentKeys are what a message adds outside the message steps: the session it goes to, and how a new one runs.
var sentKeys = []string{"session", "account", "args"}

// sentMessageKeys are all a sent message's keys.
var sentMessageKeys = []string{"skill", "text", "file", "session", "account", "args"}

// isMessage reports whether d is written as a message: it has a skill, a text, a file or a session.
func isMessage(d *model.Dict) bool {
	return d.Has("skill") || d.Has("text") || d.Has("file") || d.Has("session")
}

// sentMessage is a message Barn sends to a session, outside the message steps: a skill, and a text or a file, with
// session = "new" or "task". A new session can name its account and args.
func sentMessage(d *model.Dict) (HandlerSpec, error) {
	for _, k := range d.Keys() {
		if !contains(sentMessageKeys, fmt.Sprint(k)) {
			return HandlerSpec{}, problem("bad handler " + Repr(d) + ": a message's keys are skill, text, file, session, account and args")
		}
	}
	content := d.Copy()
	for _, k := range sentKeys {
		content.Delete(k)
	}
	spec, err := messageFields(content, d)
	if err != nil {
		return HandlerSpec{}, err
	}
	if spec.Skill == "" && spec.Value == "" {
		return HandlerSpec{}, problem("bad handler " + Repr(d) + ": the message is empty")
	}
	if spec.Session, err = messageSession(d); err != nil {
		return HandlerSpec{}, err
	}
	if spec.Args, err = argsList(d, ""); err != nil {
		return HandlerSpec{}, badHandler(d)
	}
	if on, has := d.Lookup("account"); has {
		s, isStr := on.(string)
		if !isStr {
			return HandlerSpec{}, problem("bad handler " + Repr(d))
		}
		if _, _, err := model.ParseOn(s); err != nil {
			return HandlerSpec{}, err
		}
		spec.On = s
	}
	return spec, nil
}

// messageSession is where a sent message goes: "new" starts a session, and "task" uses the task's, on its account.
func messageSession(d *model.Dict) (string, error) {
	value, has := d.Lookup("session")
	switch {
	case !has:
		return "", problem("bad handler " + Repr(d) + `: write where the message goes: session = "new" or "task"`)
	case value == "new":
		return "new", nil
	case value != "task":
		return "", problem(fmt.Sprintf(`a message's session is %s: write "new" or "task"`, Repr(value)))
	case d.Has("account"):
		return "", problem(`a message with session = "task" takes no account: it goes to the task's session, on its account`)
	}
	return "task", nil
}

// agentGone refuses the agent key, which a message with its session replaced, and shows that message.
func agentGone(d *model.Dict) error {
	return problem(fmt.Sprintf("bad handler %s: write the message itself with its session: %s", Repr(d), Repr(agentAsMessage(d, true))))
}

// agentAsMessage is d's agent written as a message: its keys, or a string as its text. With session, d's other keys
// follow, and session = "new" when it has none.
func agentAsMessage(d *model.Dict, session bool) *model.Dict {
	out := model.NewDict()
	if m, ok := d.Get("agent").(*model.Dict); ok {
		for _, it := range m.Items() {
			out.Set(it.Key, it.Value)
		}
	} else {
		out.Set("text", d.Get("agent"))
	}
	if !session {
		return out
	}
	for _, it := range d.Items() {
		if it.Key != "agent" {
			out.Set(it.Key, it.Value)
		}
	}
	if !out.Has("session") {
		out.Set("session", "new")
	}
	return out
}
