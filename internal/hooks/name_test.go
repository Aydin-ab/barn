package hooks

import (
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/model"
)

// A session a handler starts is named after its task, its event or step and the event's time, in the characters
// a task name uses, so every harness takes it. Another one from the same event gets -2.
func TestANewSessionIsNamedAfterItsTaskEventAndTime(t *testing.T) {
	f := setup(t)
	h := f.make("default_account = 'fake:a'\n[events]\n'task.finished' = [{ text = 'one', session = 'new' }, { text = 'two', session = 'new' }]\n", nil)
	h.Emit(f.taskEvent("task.finished"))
	limit := model.Event{Kind: "harness.limit", Source: "fake", At: clock.Now()}
	if _, err := h.RunHandler(config.HandlerSpec{Kind: "text", Value: "look", Session: "new"}, limit, 5*time.Second, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := h.RunHandler(config.HandlerSpec{Kind: "text", Value: "check", Session: "new"}, f.taskEvent("step.check_finish"), 5*time.Second, "check_finish"); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, spec := range f.stub.launched {
		names = append(names, spec.Name)
	}
	want := []string{"fix-auth-task-finished-20261218-230000", "fix-auth-task-finished-20261218-230000-2",
		"harness-limit-20261218-230000", "fix-auth-check-finish-20261218-230000"}
	if !slices.Equal(names, want) {
		t.Fatalf("names %q, want %q\n%s", names, want, f.stderr.String())
	}
	taskName := regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	for _, name := range names {
		if !taskName.MatchString(name) {
			t.Errorf("%q has a character a task name can't", name)
		}
	}
}
