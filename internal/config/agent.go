package config

import (
	"fmt"

	"github.com/Aydin-ab/barn/internal/model"
)

var agentKeys = []string{"agent", "account", "args", "session"}

// agentHandler is {agent = <message>, account = …, args = […], session = …}: an agent that starts with the
// message, in a new session or in the task's.
func agentHandler(d *model.Dict) (HandlerSpec, error) {
	for _, k := range d.Keys() {
		if !contains(agentKeys, fmt.Sprint(k)) {
			return HandlerSpec{}, badHandler(d)
		}
	}
	message, err := agentMessage(d)
	if err != nil {
		return HandlerSpec{}, err
	}
	spec := HandlerSpec{Kind: "agent", Message: &message}
	if spec.Args, err = argsList(d, ""); err != nil {
		return HandlerSpec{}, badHandler(d)
	}
	if spec.Session, err = agentSession(d); err != nil {
		return HandlerSpec{}, err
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

// agentMessage is the message in d's agent: a string is its text, and a table is a message. It can't be empty.
func agentMessage(d *model.Dict) (HandlerSpec, error) {
	var message HandlerSpec
	switch v := d.Get("agent").(type) {
	case string:
		message = HandlerSpec{Kind: "text", Value: v}
	case *model.Dict:
		var err error
		if message, err = messageFields(v); err != nil {
			return HandlerSpec{}, err
		}
	default:
		return HandlerSpec{}, problem("bad handler " + Repr(d) + ": agent takes text or a message")
	}
	if message.Skill == "" && message.Value == "" {
		return HandlerSpec{}, problem("bad handler " + Repr(d) + ": the agent's message is empty")
	}
	return message, nil
}

// agentSession is an agent's session, "" for a new one. "task" runs on the task's account, so it takes no account.
func agentSession(d *model.Dict) (string, error) {
	value, has := d.Lookup("session")
	if !has || value == "new" {
		return "", nil
	}
	if value != "task" {
		return "", problem(fmt.Sprintf(`an agent's session is %s: write "new" or "task"`, Repr(value)))
	}
	if d.Has("account") {
		return "", problem(fmt.Sprintf("an agent with session = %s takes no account: it runs on the task's account", Repr(value)))
	}
	return "task", nil
}
