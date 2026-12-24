package run

import (
	"strconv"
	"strings"
	"syscall"
	"testing"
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
