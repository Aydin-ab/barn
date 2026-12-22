package e2e

// Accessibility checks: plain words with no escape codes (piped) or box drawing, results on stdout and errors on stderr,
// --json as one object, exit codes, 80 columns, and nothing waiting on a prompt.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

type ran struct {
	argv           []string
	code           int
	stdout, stderr string
}

func (r ran) String() string { return "barn " + strings.Join(r.argv, " ") }

// runOpen runs barn with stdin a pipe that's never written or closed, so a command that waited on a
// prompt would hang until the timeout and fail.
func (w *world) runOpen(argv ...string) ran {
	w.t.Helper()
	stdinR, stdinW, err := os.Pipe()
	if err != nil {
		w.t.Fatal(err)
	}
	defer stdinR.Close()
	defer stdinW.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, barn, argv...)
	cmd.Env = w.env()
	cmd.Dir = w.root
	cmd.Stdin = stdinR
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	if ctx.Err() != nil {
		w.t.Fatalf("barn %s: still running after 20s; is it waiting on stdin?", strings.Join(argv, " "))
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		w.t.Fatal(err)
	}
	return ran{argv, cmd.ProcessState.ExitCode(), out.String(), errOut.String()}
}

// homeWorld is a ready world whose tasks folder is under HOME, as a user's ~/Tasks is.
func homeWorld(t *testing.T) *world {
	w := newWorld(t)
	w.tasks = filepath.Join(w.home, "Tasks")
	w.writeConfig("")
	for _, status := range []string{"todo", "in-progress", "done"} {
		if err := os.MkdirAll(filepath.Join(w.tasks, status), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

// flow is every command a user types in a day, in order, on the fake harness.
var flow = [][]string{
	{"new", "fix-auth", "Login fails after token refresh", "--priority", "high", "--due", "2026-12-20"},
	{"new", "release-notes", "--type", "writing"},
	{"new", "docs-sweep"},
	{},
	{"list"},
	{"ls", "--all"},
	{"show", "fix-auth"},
	{"cd", "fix-auth"},
	{"validate"},
	{"validate", "fix-auth"},
	{"start", "fix-auth", "--no-open"},
	{"attach", "fix-auth"},
	{"status"},
	{"accounts"},
	{"accounts", "--refresh"},
	{"switch", "fix-auth", "fake:second", "--no-open"},
	{"watch", "--once"},
	{"events"},
	{"events", "--tail", "3", "--kind", "task.started"},
	{"finish", "fix-auth"},
	{"reopen", "fix-auth", "--no-open"},
	{"reset", "fix-auth"},
	{"start", "release-notes", "--no-open"},
	{"finish", "release-notes", "--keep-session"},
	{"rm", "docs-sweep"},
	{"doctor"},
	{"config"},
	{"config", "--path"},
}

// sweep runs the whole flow, with --json or without, and every command's help.
func sweep(t *testing.T, withJSON bool) []ran {
	w := homeWorld(t)
	w.writeUsage("work", 72, 45, "allowed")
	w.writeLimit("second")
	var all []ran
	for _, argv := range flow {
		if withJSON {
			argv = append(append([]string{}, argv...), "--json")
		}
		all = append(all, w.runOpen(argv...))
	}
	init := newWorld(t)
	initArgv := []string{"init"}
	if withJSON {
		initArgv = append(initArgv, "--json")
	}
	all = append(all, init.runOpen(initArgv...))
	return all
}

func helps(t *testing.T) []ran {
	w := readyWorld(t)
	all := []ran{w.runOpen("--help"), w.runOpen("--version")}
	for _, name := range []string{"new", "list", "ls", "show", "cd", "validate", "rm", "start", "attach", "switch",
		"finish", "reopen", "reset", "status", "accounts", "events", "watch", "init", "doctor", "config"} {
		all = append(all, w.runOpen(name, "--help"))
	}
	return all
}

var boxDrawing = regexp.MustCompile(`[\x{2500}-\x{259F}]`)

// plain fails on an escape byte (colour, cursor moves), any other control byte but newline and tab,
// text that isn't UTF-8, or a box-drawing character.
func plain(t *testing.T, r ran) {
	t.Helper()
	for stream, text := range map[string]string{"stdout": r.stdout, "stderr": r.stderr} {
		if !utf8.ValidString(text) {
			t.Errorf("%s: %s isn't UTF-8: %q", r, stream, text)
		}
		for _, c := range text {
			if c == '\n' || c == '\t' {
				continue
			}
			if c < 0x20 || c == 0x7f || (c >= 0x80 && c < 0xa0) {
				t.Errorf("%s: control character %U on %s: %q", r, c, stream, text)
				break
			}
		}
		if boxDrawing.MatchString(text) {
			t.Errorf("%s: box drawing on %s: %q", r, stream, text)
		}
	}
}

func TestNoColourEscapeOrBoxDrawingAnywhere(t *testing.T) {
	var all []ran
	all = append(all, helps(t)...)
	all = append(all, sweep(t, false)...)
	all = append(all, sweep(t, true)...)
	w := readyWorld(t)
	all = append(all, w.runOpen("show", "nope"), w.runOpen("show", "nope", "--json"), w.runOpen("frobnicate"),
		w.runOpen("new", "x", "--priority", "urgent"))
	for _, r := range all {
		plain(t, r)
	}
}

func TestNoColourEvenOnATerminalLikeEnvironment(t *testing.T) {
	w := homeWorld(t)
	w.ok("new", "fix-auth")
	w.ok("start", "fix-auth", "--no-open")
	for _, argv := range [][]string{{}, {"list"}, {"show", "fix-auth"}, {"accounts"}, {"events"}, {"show", "nope"}} {
		cmd := exec.Command(barn, argv...)
		cmd.Env = append(w.env(), "TERM=xterm-256color", "COLORTERM=truecolor", "CLICOLOR_FORCE=1", "FORCE_COLOR=1")
		cmd.Dir = w.root
		var out, errOut bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errOut
		_ = cmd.Run()
		plain(t, ran{argv, cmd.ProcessState.ExitCode(), out.String(), errOut.String()})
	}
}

// TestBoldAndDimOnATerminalOnly runs barn on a real terminal: the codes are there, and NO_COLOR and TERM=dumb
// each turn them off.
func TestBoldAndDimOnATerminalOnly(t *testing.T) {
	w := tabWorld(t)
	for env, styled := range map[string]bool{"TERM=xterm NO_COLOR=": true, "TERM=xterm NO_COLOR=1": false, "TERM=dumb NO_COLOR=": false} {
		for command, code := range map[string]string{"barn": "\x1b[1mTo do\x1b[0m\n  \x1b[2mTask", "barn list": "\x1b[2mTask", "barn accounts": "\x1b[2mAccount"} {
			got := w.onTerminal("", "", "sh", "-c", "export "+env+"; "+command)
			if strings.Contains(got, code) != styled || strings.Contains(got, "\x1b") != styled {
				t.Errorf("%s with %s: %q", command, env, got)
			}
		}
	}
}

func TestHelpIsOnStdoutAndExits0(t *testing.T) {
	for _, r := range helps(t) {
		if r.code != 0 || strings.TrimSpace(r.stdout) == "" || r.stderr != "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", r, r.code, r.stdout, r.stderr)
		}
	}
}

func TestResultsGoToStdoutAndNothingToStderr(t *testing.T) {
	for _, r := range sweep(t, false) {
		if r.code != 0 || r.stderr != "" {
			t.Errorf("%s: exit %d, stderr %q", r, r.code, r.stderr)
		}
		if strings.TrimSpace(r.stdout) == "" && r.argv[0] != "attach" {
			t.Errorf("%s: printed nothing", r)
		}
		if strings.Contains(r.stdout, "api_version") {
			t.Errorf("%s: JSON without --json: %q", r, r.stdout)
		}
	}
}

func TestJSONIsOneObjectAndNoHumanText(t *testing.T) {
	for _, r := range sweep(t, true) {
		if r.code != 0 || r.stderr != "" {
			t.Errorf("%s: exit %d, stderr %q", r, r.code, r.stderr)
			continue
		}
		dec := json.NewDecoder(strings.NewReader(r.stdout))
		var data map[string]any
		if err := dec.Decode(&data); err != nil {
			t.Errorf("%s: stdout isn't one JSON object: %v: %q", r, err, r.stdout)
			continue
		}
		if data["api_version"] != 1.0 {
			t.Errorf("%s: api_version: %q", r, r.stdout)
		}
		var more any
		if err := dec.Decode(&more); err == nil || !strings.HasSuffix(r.stdout, "}\n") || strings.Count(r.stdout, "\n") != 1 {
			t.Errorf("%s: more than one JSON object on stdout: %q", r, r.stdout)
		}
	}
}

var errorLine = regexp.MustCompile(`^barn: (E\d{3}) [^\n]+\n$`)

// TestErrorsAreOneCodedLineOnStderr covers the catalog's codes a user meets on the fake harness, each
// without and with --json.
func TestErrorsAreOneCodedLineOnStderr(t *testing.T) {
	w := homeWorld(t)
	w.ok("new", "fix-auth")
	w.ok("new", "fix-login")
	w.ok("new", "done-one")
	w.ok("start", "done-one", "--no-open")
	w.ok("finish", "done-one")
	w.ok("new", "gone-harness")
	w.ok("start", "gone-harness", "--no-open")
	sidecar := filepath.Join(w.tasks, "in-progress", "gone-harness", ".barn.json")
	w.write(sidecar, strings.ReplaceAll(w.read(sidecar), `"fake"`, `"nosuch"`))
	w.writeConfig("[harness.fake]\nsigned_out = [\"second\"]\n")
	cases := []struct {
		code string
		argv []string
	}{
		{"E001", []string{"show", "nope"}},
		{"E002", []string{"show", "fix"}},
		{"E003", []string{"new", "fix-auth"}},
		{"E004", []string{"start", "done-one"}},
		{"E006", []string{"attach", "gone-harness"}},
		{"E007", []string{"start", "fix-auth", "--account", "fake:nobody"}},
		{"E008", []string{"start", "fix-auth", "--account", "fake:second"}},
		{"E013", []string{"attach", "fix-auth"}},
	}
	for _, c := range cases {
		for _, withJSON := range []bool{false, true} {
			argv := c.argv
			if withJSON {
				argv = append(append([]string{}, argv...), "--json")
			}
			r := w.runOpen(argv...)
			m := errorLine.FindStringSubmatch(r.stderr)
			if r.code != 1 || m == nil || m[1] != c.code {
				t.Errorf("%s: exit %d, stderr %q; want exit 1 and one line barn: %s …", r, r.code, r.stderr, c.code)
				continue
			}
			if !withJSON {
				if r.stdout != "" {
					t.Errorf("%s: stdout %q", r, r.stdout)
				}
				continue
			}
			data := loads(t, r.stdout)
			e := obj(data["error"])
			if data["api_version"] != 1.0 || e["code"] != c.code || "barn: "+c.code+" "+e["message"].(string)+"\n" != r.stderr {
				t.Errorf("%s: stdout %q doesn't match stderr %q", r, r.stdout, r.stderr)
			}
		}
	}

	w.writeConfig("bogus_key = 1\n")
	r := w.runOpen("list")
	if m := errorLine.FindStringSubmatch(r.stderr); r.code != 1 || m == nil || m[1] != "E005" || r.stdout != "" {
		t.Errorf("%s: exit %d, stdout %q, stderr %q", r, r.code, r.stdout, r.stderr)
	}
}

func TestBadArgumentsExit2OnStderr(t *testing.T) {
	w := readyWorld(t)
	for _, argv := range [][]string{{"frobnicate"}, {"start"}, {"new", "x", "--priority", "urgent"}, {"list", "--", "--x"}} {
		r := w.runOpen(argv...)
		if r.code != 2 || r.stdout != "" || r.stderr == "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", r, r.code, r.stdout, r.stderr)
		}
	}
}

// TestTablesFitIn80Columns checks the dashboard at 80 columns, with the tables beside it, on a busy day.
func TestTablesFitIn80Columns(t *testing.T) {
	w := homeWorld(t)
	w.ok("new", "fix-auth", "--priority", "high", "--due", "2026-12-20")
	w.ok("new", "market-scan")
	w.ok("new", "release-notes", "--priority", "high", "--due", "2026-12-21")
	w.ok("new", "docs-sweep")
	w.ok("new", "api-docs")
	w.ok("start", "fix-auth", "--no-open")
	w.ok("start", "market-scan", "--account", "fake:second", "--no-open")
	w.ok("start", "api-docs", "--no-open")
	w.ok("finish", "api-docs")
	w.writeUsage("work", 72, 45, "allowed")
	w.writeLimit("second")
	w.ok("accounts", "--refresh")
	for _, argv := range [][]string{{}, {"list", "--all"}, {"accounts"}} {
		r := w.runOpen(argv...)
		if r.code != 0 {
			t.Fatalf("%s: exit %d: %s", r, r.code, r.stderr)
		}
		if !strings.Contains(r.stdout, "fix-auth") && !strings.Contains(r.stdout, "fake:work") {
			t.Fatalf("%s: %q", r, r.stdout)
		}
		for _, line := range strings.Split(r.stdout, "\n") {
			if n := utf8.RuneCountInString(line); n > 80 {
				t.Errorf("%s: %d columns: %q", r, n, line)
			}
		}
	}
}

func TestDashboardFoldersUseTilde(t *testing.T) {
	w := homeWorld(t)
	w.ok("new", "fix-auth")
	if _, out, _ := w.run("start", "fix-auth", "--no-open"); !strings.Contains(out, " in ~/Tasks/in-progress/fix-auth ") {
		t.Fatal(out)
	}
	if _, out, _ := w.run(); !strings.Contains(out, "~/Tasks/in-progress/fix-auth") || strings.Contains(out, w.home) {
		t.Fatal(out)
	}
	if _, out, _ := w.run("show", "fix-auth"); !strings.Contains(out, "\nFolder    ~/Tasks/in-progress/fix-auth\n") || strings.Contains(out, w.home) {
		t.Fatal(out)
	}
}

func TestEveryStatusIsAWord(t *testing.T) {
	w := homeWorld(t)
	w.ok("new", "a-todo")
	w.ok("new", "b-going")
	w.ok("new", "c-done")
	w.ok("start", "b-going", "--no-open")
	w.ok("start", "c-done", "--no-open")
	w.ok("finish", "c-done")
	w.writeLimit("work")
	w.ok("accounts", "--refresh")
	_, list, _ := w.run("list", "--all")
	for _, want := range []string{`(?m)^a-todo +to do +medium`, `(?m)^b-going +in progress +medium`, `(?m)^c-done +done +medium`} {
		if !regexp.MustCompile(want).MatchString(list) {
			t.Errorf("list: no %q in %q", want, list)
		}
	}
	for name, status := range map[string]string{"a-todo": "to do", "b-going": "in progress", "c-done": "done"} {
		if _, out, _ := w.run("show", name); !strings.HasPrefix(out, "Task      "+name+"\nStatus    "+status+"\n") {
			t.Errorf("show %s: %q", name, out)
		}
	}
	_, accts, _ := w.run("accounts")
	if !regexp.MustCompile(`(?m)^fake:work +fake +yes +100% · \S+ \S+ +40% · \S+ \S+ +at limit$`).MatchString(accts) {
		t.Errorf("accounts: %q", accts)
	}
}

func TestEmptySectionsAreOneSentence(t *testing.T) {
	w := homeWorld(t)
	_, out, _ := w.run()
	for _, want := range []string{"In progress\n  Nothing in progress.\n\n", "To do\n  Nothing to do.\n\n", "Done\n  Nothing done yet.\n\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in %q", want, out)
		}
	}
}

// TestUnknownUsageReadsUnknown: usage that can't be read shows unknown, never 0 or a dash, in barn accounts
// and on the dashboard.
func TestUnknownUsageReadsUnknown(t *testing.T) {
	w := homeWorld(t)
	for argv, want := range map[string]string{"accounts": `(?m)^fake:work +fake +yes +unknown$`, "": `(?m)^  fake:work +yes +unknown$`} {
		_, out, _ := w.run(strings.Fields(argv)...)
		if !regexp.MustCompile(want).MatchString(out) {
			t.Errorf("barn %s: %q", argv, out)
		}
	}
}

// TestNoDashForAnEmptyValue: a missing Due, On or Since is blank.
func TestNoDashForAnEmptyValue(t *testing.T) {
	w := homeWorld(t)
	w.ok("new", "docs-sweep")
	w.ok("new", "fix-auth", "--due", "2026-12-20")
	w.ok("start", "fix-auth", "--no-open")
	w.writeUsage("work", 72, 45, "allowed")
	w.writeUsage("second", 10, 20, "allowed")
	w.ok("accounts", "--refresh")
	_, board, _ := w.run()
	if !regexp.MustCompile(`(?m)^  docs-sweep +medium$`).MatchString(board) {
		t.Errorf("dashboard: %q", board)
	}
	_, show, _ := w.run("show", "docs-sweep")
	if !strings.Contains(show, "\nAccount\n") {
		t.Errorf("show: %q", show)
	}
	for _, out := range []string{board, show} {
		if regexp.MustCompile(`(?m)(—| -)$|  —  |  -  `).MatchString(out) {
			t.Errorf("a dash: %q", out)
		}
	}
}

// TestAttachJSONPrintsTheArgv: barn attach --json prints one object with the task and the argv it would
// run, and doesn't attach.
func TestAttachJSONPrintsTheArgv(t *testing.T) {
	w := homeWorld(t)
	w.ok("new", "fix-auth")
	w.ok("start", "fix-auth", "--no-open")
	r := w.runOpen("attach", "fix-auth", "--json")
	if r.code != 0 || r.stderr != "" || strings.Count(r.stdout, "\n") != 1 {
		t.Fatalf("%s: exit %d, stdout %q, stderr %q", r, r.code, r.stdout, r.stderr)
	}
	data := loads(t, r.stdout)
	argv, _ := data["attach"].([]any)
	if data["api_version"] != 1.0 || obj(data["task"])["name"] != "fix-auth" || len(argv) == 0 {
		t.Fatalf("%q", r.stdout)
	}
	if !strings.HasPrefix(r.stdout, `{"api_version": 1, "task": {`) || !strings.Contains(r.stdout, `}, "attach": [`) {
		t.Errorf("key order: %q", r.stdout)
	}
	if got := w.execs(); len(got) != 0 {
		t.Errorf("it attached: %q", got)
	}
}

// TestAQueueRefusalIsOneLine: an E009 from a queue handler keeps the last line of its stderr.
func TestAQueueRefusalIsOneLine(t *testing.T) {
	w := homeWorld(t)
	w.ok("new", "fix-auth")
	w.writeConfig("[steps]\nqueue = { shell = 'echo too busy >&2; echo retry later >&2; exit 1' }\n")
	for _, withJSON := range []bool{false, true} {
		argv := []string{"start", "fix-auth", "--no-open"}
		if withJSON {
			argv = append(argv, "--json")
		}
		r := w.runOpen(argv...)
		if r.code != 1 || r.stderr != "barn: E009 step queue failed: retry later\n" {
			t.Errorf("%s: exit %d, stderr %q", r, r.code, r.stderr)
		}
	}
}

// TestWarningsReadWarning: every warning starts barn: warning:.
func TestWarningsReadWarning(t *testing.T) {
	w := homeWorld(t)
	w.write(filepath.Join(w.fake, "usage-work.json"), "{not json")
	r := w.runOpen("accounts", "--refresh")
	if r.code != 0 || !strings.HasPrefix(r.stderr, "barn: warning: fake:work: reading usage failed: ") {
		t.Errorf("%s: exit %d, stderr %q", r, r.code, r.stderr)
	}
	for _, line := range strings.Split(strings.TrimRight(r.stderr, "\n"), "\n") {
		if !strings.HasPrefix(line, "barn: warning: ") {
			t.Errorf("%q", line)
		}
	}
}
