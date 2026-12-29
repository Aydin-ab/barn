package run

import (
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func str(s string) *string { return &s }

func TestBackgroundChildDoesNotHang(t *testing.T) {
	start := time.Now()
	done := SubprocessRunner{}.Run([]string{"sh", "-c", "sleep 5 & echo hi"}, Options{})
	if time.Since(start) >= 3*time.Second {
		t.Fatal("hung")
	}
	if done.Returncode != 0 || done.Stdout != "hi\n" {
		t.Fatalf("got %+v", done)
	}
}

func TestTimeoutKillsTheGroupAndKeepsOutput(t *testing.T) {
	start := time.Now()
	done := SubprocessRunner{}.Run([]string{"sh", "-c", "echo early; sleep 5 & sleep 5"}, Options{Timeout: 500 * time.Millisecond})
	if time.Since(start) >= 3*time.Second {
		t.Fatal("hung")
	}
	if done.Returncode != 124 || done.Stdout != "early\n" || !strings.Contains(done.Stderr, "timed out") {
		t.Fatalf("got %+v", done)
	}
	if done.Stderr != "timed out after 0.5s" {
		t.Fatalf("got %q", done.Stderr)
	}
}

func TestOutputThatIsntUtf8IsReplaced(t *testing.T) {
	done := SubprocessRunner{}.Run([]string{"sh", "-c", `printf 'caf\351'; printf 'b\377' >&2`}, Options{})
	if done.Stdout != "caf\ufffd" || done.Stderr != "b\ufffd" {
		t.Fatalf("got %q %q", done.Stdout, done.Stderr)
	}
}

func TestDecodeReplaceMatchesPython(t *testing.T) {
	cases := map[string]string{
		"caf\xe9":         "caf\ufffd",
		"a\xe2\x82b":      "a\ufffdb",
		"\xf0\x9f\x98":    "\ufffd",
		"\xed\xa0\x80":    "\ufffd\ufffd\ufffd",
		"\xc0\xaf":        "\ufffd\ufffd",
		"ok \xef\xbf\xbd": "ok \ufffd",
	}
	for in, want := range cases {
		if got := DecodeReplace([]byte(in)); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestStdinAndEnv(t *testing.T) {
	done := SubprocessRunner{}.Run([]string{"sh", "-c", `cat; printf "$X"`}, Options{Stdin: str("in "), Env: map[string]*string{"X": str("x")}})
	if done.Stdout != "in x" {
		t.Fatalf("got %q", done.Stdout)
	}
}

func TestEnvNoneRemovesAVariable(t *testing.T) {
	t.Setenv("BARN_RUN_TEST", "set")
	done := SubprocessRunner{}.Run([]string{"sh", "-c", `printf "${BARN_RUN_TEST-unset}"`}, Options{Env: map[string]*string{"BARN_RUN_TEST": nil}})
	if done.Stdout != "unset" {
		t.Fatalf("got %q", done.Stdout)
	}
}

func TestCwd(t *testing.T) {
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	done := SubprocessRunner{}.Run([]string{"pwd"}, Options{Cwd: dir})
	if done.Stdout != dir+"\n" {
		t.Fatalf("got %q", done.Stdout)
	}
}

func TestMissingProgramIs127(t *testing.T) {
	done := SubprocessRunner{}.Run([]string{"/no/such/program"}, Options{})
	if done.Returncode != 127 || !strings.Contains(done.Stderr, "/no/such/program") {
		t.Fatalf("got %+v", done)
	}
	if done.Stderr != "/no/such/program: no such file or directory" {
		t.Fatalf("got %q", done.Stderr)
	}
	if done := (SubprocessRunner{}).Run([]string{"no-such-program-barn"}, Options{}); done.Returncode != 127 || done.Stderr != "no-such-program-barn isn't on PATH" {
		t.Fatalf("got %+v", done)
	}
}

func plain(t *testing.T) string {
	path := filepath.Join(t.TempDir(), "plain")
	if err := os.WriteFile(path, []byte("echo hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestNotExecutableIs126(t *testing.T) {
	done := SubprocessRunner{}.Run([]string{plain(t)}, Options{})
	if done.Returncode != 126 || done.Stderr == "" {
		t.Fatalf("got %+v", done)
	}
}

func captureStderr(t *testing.T, f func()) string {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = w
	defer func() { os.Stderr = old }()
	f()
	w.Close()
	b, _ := io.ReadAll(r)
	return string(b)
}

func TestExecNotExecutableIs126(t *testing.T) {
	path := plain(t)
	var code int
	stderr := captureStderr(t, func() { code = SubprocessRunner{}.Exec([]string{path}, Options{}) })
	if code != 126 || stderr != "barn: "+path+": permission denied\n" {
		t.Fatalf("got %d %q", code, stderr)
	}
	stderr = captureStderr(t, func() { code = SubprocessRunner{}.Exec([]string{"/no/such/program"}, Options{}) })
	if code != 127 || stderr != "barn: /no/such/program: no such file or directory\n" {
		t.Fatalf("got %d %q", code, stderr)
	}
}

func TestExecReturnsTheExitCode(t *testing.T) {
	if code := (SubprocessRunner{}).Exec([]string{"sh", "-c", "exit 3"}, Options{}); code != 3 {
		t.Fatalf("got %d", code)
	}
}

func TestScriptedRunnerMatchesTheLongestPrefix(t *testing.T) {
	r := &ScriptedRunner{Lenient: true, Script: map[string][]Completed{
		"claude":        {{Stdout: "a"}},
		"claude agents": {{Stdout: "b"}},
	}}
	if got := r.Run([]string{"claude", "agents", "--json"}, Options{}).Stdout; got != "b" {
		t.Fatalf("got %q", got)
	}
	if got := r.Run([]string{"claude", "--version"}, Options{}).Stdout; got != "a" {
		t.Fatalf("got %q", got)
	}
	if got := r.Run([]string{"codex"}, Options{}).Returncode; got != 127 {
		t.Fatalf("got %d", got)
	}
}

func TestScriptedRunnerRepliesInTurnAndRecordsCalls(t *testing.T) {
	r := &ScriptedRunner{Script: map[string][]Completed{"x": {{Returncode: 1}, {Returncode: 2}}}}
	got := []int{
		r.Run([]string{"x"}, Options{Timeout: 30 * time.Second, Env: map[string]*string{"A": nil}}).Returncode,
		r.Exec([]string{"x", "y"}, Options{Cwd: "/w"}),
		r.Run([]string{"x"}, Options{Stdin: str("in")}).Returncode,
	}
	if got[0] != 1 || got[1] != 2 || got[2] != 2 {
		t.Fatalf("got %v", got)
	}
	c := r.Calls
	if len(c) != 3 || c[0].Timeout != 30*time.Second || c[0].Exec || c[0].Env["A"] != nil || len(c[0].Env) != 1 {
		t.Fatalf("got %+v", c)
	}
	if !c[1].Exec || c[1].Cwd != "/w" || c[1].Argv[1] != "y" || *c[2].Stdin != "in" {
		t.Fatalf("got %+v", c)
	}
	if done := (&ScriptedRunner{Lenient: true}).Run([]string{"a b"}, Options{}); done.Stderr != "no scripted reply for ['a b']" {
		t.Fatalf("got %q", done.Stderr)
	}
}

func TestInterruptKillsTheGroupAndIsHandedOn(t *testing.T) {
	watcher := make(chan os.Signal, 1)
	signal.Notify(watcher, os.Interrupt)
	defer signal.Stop(watcher)
	pidfile := filepath.Join(t.TempDir(), "pid")
	go func() {
		time.Sleep(300 * time.Millisecond)
		syscall.Kill(os.Getpid(), syscall.SIGINT)
	}()
	start := time.Now()
	done := SubprocessRunner{}.Run([]string{"sh", "-c", "sleep 30 & echo $! > " + pidfile + "; wait"}, Options{})
	if time.Since(start) >= 3*time.Second || done.Returncode != 130 {
		t.Fatalf("got %+v after %v", done, time.Since(start))
	}
	select {
	case <-watcher:
	case <-time.After(time.Second):
		t.Fatal("interrupt not handed on")
	}
	b, _ := os.ReadFile(pidfile)
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; syscall.Kill(pid, 0) == nil; i++ {
		if i == 20 {
			t.Fatalf("background child %d still runs", pid)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// No process inherits a run's values, so one a handler started can't pass them on. Barn's other variables
// pass through, and env sets a run's values explicitly.
func TestMergedEnvDropsInheritedRunValues(t *testing.T) {
	t.Setenv("BARN_TASK", "outer")
	t.Setenv("BARN_ATTACH", "claude attach x")
	t.Setenv("BARN_RECIPE", "/r")
	t.Setenv("BARN_INPUT_ROOT", "/x")
	t.Setenv("BARN_CONFIG", "/c")
	inner := "inner"
	got := strings.Join(MergedEnv(map[string]*string{"BARN_SESSION": &inner}), "\n")
	for _, gone := range []string{"BARN_TASK=", "BARN_ATTACH=", "BARN_RECIPE=", "BARN_INPUT_ROOT="} {
		if strings.Contains(got, gone) {
			t.Errorf("%s inherited", gone)
		}
	}
	if !strings.Contains(got, "BARN_CONFIG=/c") || !strings.Contains(got, "BARN_SESSION=inner") {
		t.Errorf("env: %s", got)
	}
}

// A runner that isn't Lenient fails the test that sends a command with no scripted reply.
func TestAStrictRunnerPanicsOnAnUnscriptedCommand(t *testing.T) {
	defer func() {
		if r := recover(); r != "ScriptedRunner: no scripted reply for ['codex', 'exec']" {
			t.Errorf("recovered %v", r)
		}
	}()
	(&ScriptedRunner{Script: map[string][]Completed{"claude": {{}}}}).Run([]string{"codex", "exec"}, Options{})
	t.Error("no panic")
}
