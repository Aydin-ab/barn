package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// lastData is the data of the newest event of kind.
func (w *world) lastData(kind string) map[string]any {
	w.t.Helper()
	found := w.events("kind", kind)
	if len(found) == 0 {
		w.t.Fatalf("no %s event", kind)
	}
	return obj(found[len(found)-1]["data"])
}

// dependsOn gives the task a depends_on in its TASK.md.
func (w *world) dependsOn(name string, deps ...string) {
	w.t.Helper()
	path := filepath.Join(w.tasks, name, "TASK.md")
	w.write(path, strings.Replace(w.read(path), "---\n", "---\ndepends_on: ["+strings.Join(deps, ", ")+"]\n", 1))
}

// The events that end a task's run carry the folder its session ran in, so a handler can clean it up.
func TestEndEventsCarryTheSessionFolder(t *testing.T) {
	w := readyWorld(t)
	folders := map[string]string{}
	for _, name := range []string{"a", "b", "c"} {
		folders[name] = filepath.Join(w.root, "wt-"+name)
		if err := os.MkdirAll(folders[name], 0o755); err != nil {
			t.Fatal(err)
		}
		w.ok("new", name)
		w.ok("start", name, "--folder", folders[name])
		folders[name] = obj(w.events("kind", "task.started", "task", name)[0]["data"])["folder"].(string)
	}
	w.ok("finish", "a")
	equal(t, w.lastData("task.finished")["folder"], folders["a"])
	w.ok("reset", "b")
	equal(t, w.lastData("task.reset")["folder"], folders["b"])
	w.ok("finish", "c")
	w.ok("rm", "c")
	equal(t, w.lastData("task.removed")["folder"], folders["c"])
	w.ok("new", "d")
	w.ok("rm", "d")
	equal(t, w.lastData("task.removed")["folder"], nil)
}

// Finishing a task's last dependency raises task.ready for each task to do that waited on it.
func TestFinishingTheLastDependencyRaisesTaskReady(t *testing.T) {
	w := readyWorld(t)
	log := filepath.Join(w.root, "ready")
	w.writeConfig("[events]\n\"task.ready\" = { shell = 'echo \"$BARN_TASK\" >> " + log + "' }\n")
	for _, name := range []string{"a", "b", "deploy", "early"} {
		w.ok("new", name)
	}
	w.dependsOn("deploy", "a", "b")
	w.dependsOn("early", "b")
	w.ok("start", "early")
	w.ok("start", "a")
	w.ok("finish", "a")
	equal(t, len(w.events("kind", "task.ready")), 0)
	w.ok("start", "b")
	w.ok("finish", "b")
	ready := w.events("kind", "task.ready")
	equal(t, len(ready), 1)
	equal(t, []any{ready[0]["task"], obj(ready[0]["data"])["after"]}, []any{"deploy", "b"})
	equal(t, w.read(log), "deploy\n")
}

// The watcher raises task.stopped once it finds a session stopped on two polls in a row, once for each stop: again
// when it stops after a restore.
func TestTheWatcherRaisesTaskStoppedOncePerStop(t *testing.T) {
	w := readyWorld(t)
	w.writeConfig("[watch]\nauto = false\n")
	w.ok("new", "fix-auth")
	w.ok("start", "fix-auth")
	w.ok("watch", "--once")
	stopSession(t, w, "f0001")
	w.ok("watch", "--once")
	equal(t, len(w.events("kind", "task.stopped")), 0)
	w.ok("watch", "--once")
	w.ok("watch", "--once")
	stops := w.events("kind", "task.stopped")
	equal(t, len(stops), 1)
	equal(t, []any{stops[0]["task"], stops[0]["account"], obj(stops[0]["data"])["session"]}, []any{"fix-auth", "fake:work", "f0001"})
	if code, _, errOut := w.run("restore"); code != 0 {
		t.Fatal(errOut)
	}
	w.ok("watch", "--once")
	stopSession(t, w, "f0001")
	w.ok("watch", "--once")
	w.ok("watch", "--once")
	equal(t, len(w.events("kind", "task.stopped")), 2)
}

// Once a limit's reset time passes, the watcher raises harness.reset for it, once.
func TestTheWatcherRaisesHarnessResetOnceALimitResets(t *testing.T) {
	w := readyWorld(t)
	w.writeConfig("[watch]\nauto = false\n")
	w.writeLimit("work")
	w.ok("watch", "--once")
	equal(t, []any{len(w.events("kind", "harness.limit")), len(w.events("kind", "harness.reset"))}, []any{1, 0})
	w.now = reset5h.Add(time.Minute)
	w.ok("watch", "--once")
	w.ok("watch", "--once")
	resets := w.events("kind", "harness.reset")
	equal(t, len(resets), 1)
	data := obj(resets[0]["data"])
	equal(t, []any{resets[0]["account"], resets[0]["source"], data["window"], data["resets_at"]}, []any{"fake:work", "fake", "5-hour", iso(reset5h)})
}

// A handler for an event the watcher raises has Barn start the watcher, as an on_limit does. A "*" handler doesn't.
func TestAWatcherEventHandlerStartsTheWatcher(t *testing.T) {
	for kind, starts := range map[string]bool{"task.stopped": true, "harness.reset": true, "harness.limit": true, "*": false} {
		t.Run(kind, func(t *testing.T) {
			w := watchWorld(t, fastWatch+"[events]\n\""+kind+"\" = { shell = 'true' }\n")
			w.ok("start", "a", "--no-open")
			equal(t, w.watcher() != 0, starts)
		})
	}
}

func TestDoctorWarnsWhenNoWatcherRunsForAHandler(t *testing.T) {
	w := watchWorld(t, fastWatch+"[events]\n\"task.stopped\" = { shell = 'true' }\n")
	w.ok("start", "a", "--no-open")
	w.kill(w.running())
	_, _, errOut := w.run("doctor")
	if !strings.Contains(errOut, "barn: warning: a task in progress has a task.stopped handler, but no barn watch is running, so it never fires; run barn watch\n") {
		t.Fatal(errOut)
	}
}

// task.ready runs the handlers of the ready task's own recipes, not those of the task that finished.
func TestTaskReadyRunsTheReadyTasksRecipes(t *testing.T) {
	w := readyWorld(t)
	log := filepath.Join(w.root, "ready")
	for _, name := range []string{"mine", "theirs"} {
		w.write(filepath.Join(filepath.Dir(w.config), "recipes", name, "recipe.toml"),
			"[events]\n\"task.ready\" = { shell = 'echo \""+name+" $BARN_TASK\" >> "+log+"' }\n")
	}
	w.ok("new", "a")
	w.ok("new", "deploy", "--recipe", "theirs")
	w.dependsOn("deploy", "a")
	w.ok("start", "a", "--recipe", "mine")
	w.ok("finish", "a")
	equal(t, w.read(log), "theirs deploy\n")
}
