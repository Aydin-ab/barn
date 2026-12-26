package e2e

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// closedPipe runs barn with stdout a pipe the reader closes after one line, as `barn ... | head -1` does,
// then calls more (when set) and waits for barn to end; barn must exit 0. It returns that line and barn's stderr.
func (w *world) closedPipe(more func(), argv ...string) (string, string) {
	w.t.Helper()
	r, wr, err := os.Pipe()
	if err != nil {
		w.t.Fatal(err)
	}
	cmd := exec.Command(barn, argv...)
	cmd.Env = w.env()
	cmd.Dir = w.root
	var errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = wr, &errOut
	if err := cmd.Start(); err != nil {
		w.t.Fatal(err)
	}
	wr.Close()
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil {
		w.t.Fatal(err)
	}
	r.Close()
	if more != nil {
		more()
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
	case <-time.After(10 * time.Second):
		cmd.Process.Kill()
		w.t.Fatal("barn kept running after its stdout closed")
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		w.t.Fatal(err)
	}
	if code := cmd.ProcessState.ExitCode(); code != 0 {
		w.t.Errorf("%v: ended %v, want exit 0", argv, cmd.ProcessState)
	}
	return line, errOut.String()
}

func (w *world) logEvents(n int) {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, `{"kind": "task.created", "source": "barn", "time": "%s", "task": "t%05d", "account": null, "data": {}}`+"\n", iso(fixedNow), i)
	}
	w.write(filepath.Join(w.home, ".local", "state", "barn", "events.jsonl"), b.String())
}

func TestEventsIntoAClosedPipeEndsQuietly(t *testing.T) {
	w := readyWorld(t)
	w.logEvents(5000)
	for _, argv := range [][]string{{"events", "--tail", "5000"}, {"events", "--tail", "5000", "--json"}} {
		line, errOut := w.closedPipe(nil, argv...)
		if !strings.Contains(line, "t00000") || errOut != "" {
			t.Errorf("%v: line %q, stderr %q", argv, line, errOut)
		}
	}
}

func TestFollowingIntoAClosedPipeEndsQuietly(t *testing.T) {
	w := readyWorld(t)
	w.logEvents(1)
	line, errOut := w.closedPipe(func() { w.ok("new", "next") }, "events", "--follow")
	if !strings.Contains(line, "t00000") || errOut != "" {
		t.Errorf("line %q, stderr %q", line, errOut)
	}
}
