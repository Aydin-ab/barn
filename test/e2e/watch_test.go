package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	fastWatch = "[watch]\ninterval = \"0.1s\"\n"
	onLimit   = "[steps]\non_limit = { switch_to = \"fake:second\" }\n"
)

// watchWorld is a world with extra in its config and the tasks a and b to do. When the test ends, it kills the
// watcher that a command started, if one still runs.
func watchWorld(t *testing.T, extra string) *world {
	t.Helper()
	w := readyWorld(t)
	w.writeConfig(extra)
	w.ok("new", "a")
	w.ok("new", "b")
	t.Cleanup(func() {
		if pid := w.watcher(); pid != 0 {
			w.kill(pid)
		}
	})
	return w
}

func (w *world) state(name string) string {
	return filepath.Join(w.home, ".local", "state", "barn", name)
}

// watcher is the pid of the watcher that holds the lock, 0 when none does. Each world has a lock of its own, so it's
// one this test started.
func (w *world) watcher() int {
	w.t.Helper()
	f, err := os.Open(w.state("watch.lock"))
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		w.t.Fatal(err)
	}
	defer f.Close()
	if syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB) == nil {
		return 0
	}
	var holder struct{ Pid int }
	if err := json.NewDecoder(f).Decode(&holder); err != nil || holder.Pid <= 1 {
		w.t.Fatalf("watch.lock: %v %+v", err, holder)
	}
	return holder.Pid
}

func (w *world) running() int {
	w.t.Helper()
	pid := w.watcher()
	if pid == 0 {
		w.t.Fatal("no watcher runs")
	}
	return pid
}

func (w *world) kill(pid int) {
	w.t.Helper()
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		w.t.Errorf("kill %d: %v", pid, err)
		return
	}
	w.stopped()
}

func (w *world) stopped() {
	w.t.Helper()
	w.until("the watcher to stop", func() bool { return w.watcher() == 0 })
}

func (w *world) until(what string, done func() bool) {
	w.t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if done() {
			return
		}
	}
	w.t.Errorf("waited 20s for %s", what)
}

// The command's output is read through pipes until they close, so a watcher that held one would hang it.
func TestStartStartsOneWatcherInTheBackground(t *testing.T) {
	w := watchWorld(t, fastWatch+onLimit)
	done := make(chan string, 1)
	go func() {
		cmd := exec.Command("/bin/sh", "-c", `out=$("$0" start a --no-open 2>&1); printf %s "$out"`, barn)
		cmd.Env, cmd.Dir = w.env(), w.root
		out, err := cmd.CombinedOutput()
		done <- fmt.Sprintf("%s %v", out, err)
	}()
	select {
	case got := <-done:
		if !strings.HasPrefix(got, "Started a on fake:work in ") || strings.Contains(got, "warning") || !strings.HasSuffix(got, "<nil>") {
			t.Fatal(got)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("barn start is still running, or something holds its output")
	}
	pid := w.running()
	if pgid, err := syscall.Getpgid(pid); err != nil || pgid != pid {
		t.Errorf("process %d is in group %d (%v), not a session of its own", pid, pgid, err)
	}
	tty, err := exec.Command("ps", "-o", "tty=", "-p", strconv.Itoa(pid)).Output()
	if name := strings.Trim(string(tty), "? \n"); err != nil || name != "" {
		t.Errorf("terminal %q %v", tty, err)
	}
	if info, err := os.Stat(w.state("watch.log")); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("watch.log: %v %v", info, err)
	}

	w.ok("start", "b", "--no-open")
	equal(t, w.running(), pid)
}

// After an upgrade, the watcher an older Barn started can't read the tasks the new one writes, so the new one takes over.
func TestAWatcherFromAnOlderBarnIsReplaced(t *testing.T) {
	w := watchWorld(t, fastWatch+onLimit)
	w.ok("start", "a", "--no-open")
	old := w.running()
	w.write(w.state("watch.lock"), fmt.Sprintf(`{"pid": %d, "log": %q}`+"\n", old, w.state("watch.log")))
	w.ok("start", "b", "--no-open")
	if now := w.running(); now == old || syscall.Kill(old, 0) == nil {
		t.Fatalf("the watcher is %d, and the older one %d still runs: %v", now, old, syscall.Kill(old, 0) == nil)
	}
	if lock := loads(t, w.read(w.state("watch.lock"))); lock["schemas"] == nil {
		t.Errorf("watch.lock: %v", lock)
	}
}

// Two commands at once both find the older watcher: one replaces it, and the other uses the new one.
func TestTwoCommandsAtOnceReplaceAnOlderWatcherOnce(t *testing.T) {
	w := watchWorld(t, fastWatch+onLimit)
	w.ok("new", "c")
	w.ok("start", "a", "--no-open")
	old := w.running()
	w.write(w.state("watch.lock"), fmt.Sprintf(`{"pid": %d, "log": %q}`+"\n", old, w.state("watch.log")))
	results := make(chan string, 2)
	for _, task := range []string{"b", "c"} {
		go func() {
			cmd := exec.Command(barn, "start", task, "--no-open")
			cmd.Env, cmd.Dir = w.env(), w.root
			began := time.Now()
			out, err := cmd.CombinedOutput()
			results <- fmt.Sprintf("%v %v %s", err, time.Since(began) < 8*time.Second, out)
		}()
	}
	for range 2 {
		if got := <-results; !strings.HasPrefix(got, "<nil> true Started ") || strings.Contains(got, "warning") {
			t.Error(got)
		}
	}
	if now := w.running(); now == old || syscall.Kill(old, 0) == nil {
		t.Fatalf("the watcher is %d, and the older one %d still runs", now, old)
	}
}

// One started by hand is the user's to stop.
func TestAWatcherFromAnOlderBarnStartedByHandGetsAWarning(t *testing.T) {
	w := watchWorld(t, fastWatch+onLimit)
	cmd := exec.Command(barn, "watch")
	cmd.Env, cmd.Dir = w.env(), w.root
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go cmd.Wait()
	pid := cmd.Process.Pid
	w.until("the watcher to start", func() bool { return w.watcher() == pid })
	w.write(w.state("watch.lock"), fmt.Sprintf(`{"pid": %d, "log": null}`+"\n", pid))
	code, _, errOut := w.run("start", "a", "--no-open")
	want := fmt.Sprintf("barn: warning: barn watch, process %d, is from an older Barn and can't read your tasks: stop it, then start it again\n", pid)
	if code != 0 || errOut != want {
		t.Fatalf("%d %q", code, errOut)
	}
	equal(t, w.running(), pid)
}

func TestOneWatcherAtATime(t *testing.T) {
	w := watchWorld(t, fastWatch+onLimit)
	w.ok("start", "a", "--no-open")
	pid := w.running()
	want := fmt.Sprintf("barn: E016 barn watch is already running (process %d, log %s)\n", pid, w.state("watch.log"))
	equal(t, w.fails("E016", "watch"), want)
	equal(t, w.fails("E016", "watch", "--once"), want)
	code, out, _ := w.run("watch", "--once", "--json")
	equal(t, []any{code, obj(loads(t, out)["error"])["code"]}, []any{1, "E016"})
	equal(t, w.running(), pid)
}

func TestTheWatcherStopsOnceNoTaskIsInProgress(t *testing.T) {
	w := watchWorld(t, fastWatch+onLimit)
	w.ok("start", "a", "--no-open")
	w.ok("start", "b", "--no-open")
	pid := w.running()
	w.ok("finish", "a")
	time.Sleep(500 * time.Millisecond)
	equal(t, w.running(), pid)
	w.ok("reset", "b")
	w.stopped()
	equal(t, w.read(w.state("watch.log")), "No task in progress needs barn watch, so it stopped.\n")
}

func TestNoWatcherWithoutOnLimitOrWithAutoOff(t *testing.T) {
	for name, extra := range map[string]string{
		"auto = false":     "[watch]\nauto = false\n" + onLimit,
		"no on_limit":      fastWatch,
		"on_limit = false": fastWatch + "[steps]\non_limit = false\n",
	} {
		t.Run(name, func(t *testing.T) {
			w := watchWorld(t, extra)
			w.ok("start", "a", "--no-open")
			w.ok("switch", "a", "fake:second", "--no-open")
			equal(t, []any{w.watcher(), exists(w.state("watch.lock")), exists(w.state("watch.log"))}, []any{0, false, false})
		})
	}
}

func TestAKilledWatcherIsReplaced(t *testing.T) {
	w := watchWorld(t, fastWatch+onLimit)
	w.ok("start", "a", "--no-open")
	first := w.running()
	w.kill(first)
	w.write(w.state("watch.log"), "the last run's\n")
	w.ok("start", "b", "--no-open")
	if w.running() == first {
		t.Fatal("the killed watcher still holds the lock")
	}
	if log := w.read(w.state("watch.log")); strings.Contains(log, "the last run's") {
		t.Errorf("watch.log isn't new: %q", log)
	}
}

func TestDoctorWarnsWhenNoWatcherRuns(t *testing.T) {
	const warning = "barn: warning: a task in progress has an on_limit, but no barn watch is running, so a limit goes unseen; run barn watch\n"
	warns := func(w *world) bool {
		_, _, errOut := w.run("doctor")
		return strings.Contains(errOut, warning)
	}
	w := watchWorld(t, fastWatch+onLimit)
	equal(t, warns(w), false)
	w.ok("start", "a", "--no-open")
	w.running()
	equal(t, warns(w), false)
	w.kill(w.running())
	equal(t, warns(w), true)
	w.ok("finish", "a")
	equal(t, warns(w), false)

	off := watchWorld(t, "[watch]\nauto = false\n"+onLimit)
	off.ok("start", "a", "--no-open")
	equal(t, warns(off), true)
	off.writeConfig("")
	equal(t, warns(off), false)
}

// on_limit comes from a listed recipe here, and each command that puts a task in progress or switches it starts one.
func TestEveryCommandThatLeavesATaskInProgressStartsTheWatcher(t *testing.T) {
	w := watchWorld(t, "")
	w.write(filepath.Join(w.root, "recipes", "auto", "recipe.toml"), onLimit)
	config := w.read(w.config)
	w.write(w.config, "recipes = [\"auto\"]\n"+config+fastWatch)
	for _, argv := range [][]string{
		{"new", "c", "--start", "--no-open"},
		{"switch", "c", "fake:second", "--no-open"},
	} {
		w.ok(argv...)
		w.kill(w.running())
	}
	w.ok("finish", "c")
	w.ok("reopen", "c", "--no-open")
	w.running()
}

func TestTheBackgroundWatcherRunsOnLimit(t *testing.T) {
	w := watchWorld(t, fastWatch+onLimit)
	w.writeLimit("work")
	w.ok("start", "a", "--no-open")
	w.until("a to move", func() bool { return w.taskOf("a")["account"] == "fake:second" })
	w.until("the limit in the log", func() bool {
		return strings.Contains(w.read(w.state("watch.log")), "harness.limit fake:work 5-hour 100%")
	})
}

// It passes every 0.1 s: with no task in progress at first, then after one is finished.
func TestAWatcherStartedByHandKeepsRunning(t *testing.T) {
	w := watchWorld(t, fastWatch+onLimit)
	w.writeLimit("work")
	printed := filepath.Join(w.root, "by-hand.txt")
	out, err := os.Create(printed)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	cmd := exec.Command(barn, "watch")
	cmd.Env, cmd.Dir, cmd.Stdout, cmd.Stderr = w.env(), w.root, out, out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	w.until("its first pass", func() bool { return strings.Contains(w.read(printed), "harness.limit") })
	time.Sleep(500 * time.Millisecond)
	equal(t, w.running(), cmd.Process.Pid)
	want := fmt.Sprintf("barn: E016 barn watch is already running (process %d, started by hand, so it has no log)\n", cmd.Process.Pid)
	equal(t, w.fails("E016", "watch"), want)

	w.ok("start", "a", "--no-open")
	w.ok("finish", "a")
	time.Sleep(500 * time.Millisecond)
	equal(t, w.running(), cmd.Process.Pid)
	if got := w.read(printed); strings.Contains(got, "stopped") {
		t.Errorf("printed %q", got)
	}
}
