package commands_test

import (
	"reflect"
	"strings"
	"testing"
)

// --set writes each key into the new task's TASK.md, in the order given, as plain text whatever it looks like.
func TestNewSetsKeysInTheTaskFile(t *testing.T) {
	b := tasksBarn(t, nil, "")
	code, out, errOut := barn(t, "new", "fix-login", "SSO redirect loops", "--set", "repo=templates", "--set", "flag=true",
		"--set", "count=123", "--set", "due=2026-12-31", "--set", "note=a: b #c", "--set", "work_dir=/tmp")
	if code != 0 || out != "Created fix-login.\n" || errOut != "" {
		t.Fatalf("got %d %q %q", code, out, errOut)
	}
	task, err := b.Store.Find("fix-login")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"repo": "templates", "flag": "true", "count": "123", "due": "2026-12-31", "note": "a: b #c", "work_dir": "/tmp"}
	for k, v := range want {
		if got := task.Meta.Get(k); got != v {
			t.Errorf("%s: %#v, want %q", k, got, v)
		}
	}
	var keys []string
	for _, k := range task.Meta.Keys() {
		keys = append(keys, k.(string))
	}
	if !reflect.DeepEqual(keys, []string{"repo", "flag", "count", "due", "note", "work_dir"}) {
		t.Errorf("keys: %v", keys)
	}
}

// A --set that isn't KEY=VALUE on one line, with a key a recipe's match can name, is a usage error. So is a near miss
// of work_dir and a key given twice. Nothing is made.
func TestNewRefusesABadSet(t *testing.T) {
	b := tasksBarn(t, nil, "")
	for value, want := range map[string]string{
		"repo":         "argument --set: write KEY=VALUE, such as repo=web",
		"=x":           "argument --set: write KEY=VALUE, such as repo=web",
		"my repo=x":    `argument --set: "my repo" isn't a key: use letters, digits, - and _`,
		"repo=":        "argument --set: repo needs a value",
		"repo=a\nb":    "argument --set: repo's value must be one line",
		"workdir=/tmp": "argument --set: unknown key workdir (did you mean work_dir?)",
	} {
		code, _, stderr := barn(t, "new", "x", "--set", value)
		if code != 2 || !strings.HasPrefix(stderr, "usage: barn new ") || !strings.Contains(stderr, "barn new: error: "+want+"\n") {
			t.Errorf("%q: %d %q", value, code, stderr)
		}
	}
	code, _, stderr := barn(t, "new", "x", "--set", "repo=a", "--set", "repo=b")
	if code != 2 || !strings.Contains(stderr, "barn new: error: argument --set: repo is set twice\n") {
		t.Errorf("twice: %d %q", code, stderr)
	}
	if _, err := b.Store.Find("x"); err == nil {
		t.Error("a task was made")
	}
}
