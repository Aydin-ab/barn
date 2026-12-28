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
		w.ok("start", name, "--work-dir", folders[name])
		folders[name] = obj(w.events("kind", "task.started", "task", name)[0]["data"])["work_dir"].(string)
	}
	w.ok("finish", "a")
	equal(t, w.lastData("task.finished")["work_dir"], folders["a"])
	w.ok("reset", "b")
	equal(t, w.lastData("task.reset")["work_dir"], folders["b"])
	w.ok("finish", "c")
	w.ok("remove", "c")
	equal(t, w.lastData("task.removed")["work_dir"], folders["c"])
	w.ok("new", "d")
	w.ok("remove", "d")
	equal(t, w.lastData("task.removed")["work_dir"], nil)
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
	equal(t, []any{stops[0]["task"], stops[0]["account"], obj(stops[0]["data"])["session_id"]}, []any{"fix-auth", "fake:work", "f0001"})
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
