package run

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A Terminal run stays in Barn's process group, on its terminal, so the program can ask there: git for a password.
func TestATerminalRunKeepsBarnsProcessGroup(t *testing.T) {
	group := strconv.Itoa(syscall.Getpgrp())
	pgid := func(opts Options) string {
		t.Helper()
		c := SubprocessRunner{}.Run([]string{"/bin/sh", "-c", "ps -o pgid= -p $$"}, opts)
		if c.Returncode != 0 {
			t.Fatalf("%+v", c)
		}
		return strings.TrimSpace(c.Stdout)
	}
	if got := pgid(Options{}); got == group {
		t.Errorf("a plain run shares Barn's group %s", group)
	}
	if got := pgid(Options{Terminal: true}); got != group {
		t.Errorf("a terminal run is in group %s, not Barn's %s", got, group)
	}
}

// terminalHelperEnv names the variable that turns TestTerminalInterruptHelper into the helper process.
const terminalHelperEnv = "RUN_TEST_TERMINAL_HELPER"

func TestTerminalInterruptHelper(t *testing.T) {
	dir := os.Getenv(terminalHelperEnv)
	if dir == "" {
		t.Skip("only as a helper")
	}
	SubprocessRunner{}.Run([]string{"/bin/sh", "-c", `trap 'sleep 0.5; touch "$D/cleaned"; exit 130' INT; touch "$D/started"; while :; do sleep 0.1; done`},
		Options{Terminal: true, Env: map[string]*string{"D": &dir}})
}

// A Ctrl-C reaches a Terminal run's program too, as from the terminal, and Barn lets it clean up before it stops:
// git then removes a clone it didn't finish.
func TestATerminalRunCleansUpOnCtrlCBeforeBarnStops(t *testing.T) {
	dir := t.TempDir()
	helper := exec.Command(os.Args[0], "-test.run=^TestTerminalInterruptHelper$")
	helper.Env = append(os.Environ(), terminalHelperEnv+"="+dir)
	helper.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := helper.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Kill(-helper.Process.Pid, syscall.SIGKILL) })
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(dir, "started")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the helper's program never started")
		}
	}
	syscall.Kill(-helper.Process.Pid, syscall.SIGINT)
	err := helper.Wait()
	if ws, ok := helper.ProcessState.Sys().(syscall.WaitStatus); !ok || !ws.Signaled() || ws.Signal() != syscall.SIGINT {
		t.Errorf("the helper ended with %v, not the Ctrl-C", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "cleaned")); err != nil {
		t.Error("Barn stopped the program before it cleaned up")
	}
}
