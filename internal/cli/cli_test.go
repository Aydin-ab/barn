package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/commands"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/testutil"
)

func call(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := Main(args, strings.NewReader(""), &out, &errOut)
	return code, out.String(), errOut.String()
}

func emptyTasks(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	config := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(config, []byte(`tasks_dir = "`+filepath.Join(dir, "T")+"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BARN_CONFIG", config)
}

// replace swaps Commands[name] for f until the test ends.
func replace(t *testing.T, name string, f commands.Func) {
	t.Helper()
	old := Commands[name]
	Commands[name] = f
	t.Cleanup(func() { Commands[name] = old })
}

func jsonOf(t *testing.T, out string) *model.Dict {
	t.Helper()
	d, err := model.LoadsDict(out)
	if err != nil {
		t.Fatalf("not JSON: %q: %v", out, err)
	}
	return d
}

// test_cli_errors.py

func TestAnErrorWithoutJSONPrintsOnlyOnStderr(t *testing.T) {
	testutil.Isolated(t)
	emptyTasks(t)
	code, out, errOut := call("show", "nope")
	if code != 1 || out != "" || errOut != "barn: E001 no task named nope\n" {
		t.Errorf("got %d %q %q", code, out, errOut)
	}
}

func TestAnErrorUnderJSONPrintsOneObjectToo(t *testing.T) {
	testutil.Isolated(t)
	emptyTasks(t)
	for _, argv := range [][]string{{"show", "nope", "--json"}, {"--json", "show", "nope"}} {
		code, out, errOut := call(argv...)
		want := `{"api_version": 1, "error": {"code": "E001", "message": "no task named nope"}}` + "\n"
		if code != 1 || errOut != "barn: E001 no task named nope\n" || out != want {
			t.Errorf("%v: got %d %q %q", argv, code, out, errOut)
		}
	}
}

func TestAUsageErrorStaysAsItIs(t *testing.T) {
	testutil.Isolated(t)
	emptyTasks(t)
	code, out, _ := call("--json", "show")
	if code != 2 || out != "" {
		t.Errorf("got %d %q", code, out)
	}
	code, out, errOut := call("--json", "show", "x", "--", "y")
	if code != 2 || out != "" || !strings.Contains(errOut, "takes no args") {
		t.Errorf("got %d %q %q", code, out, errOut)
	}
}

func boom(t *testing.T) {
	testutil.Isolated(t)
	emptyTasks(t)
	replace(t, "show", func(*commands.Args) (int, error) { return 1, errors.New("disk on fire") })
}

func TestAnUnexpectedErrorIsOneLine(t *testing.T) {
	boom(t)
	code, out, errOut := call("show", "x")
	if code != 1 || out != "" || errOut != "barn: E000 unexpected error: disk on fire\n" {
		t.Errorf("got %d %q %q", code, out, errOut)
	}
}

func TestAnUnexpectedErrorUnderJSON(t *testing.T) {
	boom(t)
	code, out, errOut := call("show", "x", "--json")
	want := `{"api_version": 1, "error": {"code": "E000", "message": "unexpected error: disk on fire"}}` + "\n"
	if code != 1 || out != want || errOut != "barn: E000 unexpected error: disk on fire\n" {
		t.Errorf("got %d %q %q", code, out, errOut)
	}
}

func TestAPanicIsAnUnexpectedError(t *testing.T) {
	testutil.Isolated(t)
	emptyTasks(t)
	replace(t, "show", func(*commands.Args) (int, error) { panic("disk on fire") })
	code, out, errOut := call("show", "x")
	if code != 1 || out != "" || errOut != "barn: E000 unexpected error: panic: disk on fire\n" {
		t.Errorf("got %d %q %q", code, out, errOut)
	}
}

type closedPipe struct{}

func (closedPipe) Write([]byte) (int, error) { return 0, syscall.EPIPE }

func TestABrokenPipeExitsQuietly(t *testing.T) {
	testutil.Isolated(t)
	emptyTasks(t)
	replace(t, "show", func(a *commands.Args) (int, error) {
		commands.Reply(a, model.NewDict(), "first line")
		t.Error("kept going after the broken pipe")
		return 1, nil
	})
	var errOut bytes.Buffer
	if code := Main([]string{"show", "x"}, strings.NewReader(""), closedPipe{}, &errOut); code != 0 || errOut.String() != "" {
		t.Errorf("got %d %q", code, errOut.String())
	}
}

// test_skeleton.py

func TestEveryCommandParses(t *testing.T) {
	_, subs := buildParsers(&bytes.Buffer{})
	known := names(subs)
	for name := range Commands {
		if !contains(known, name) {
			t.Errorf("%s has no parser", name)
		}
	}
	for _, name := range []string{"new", "list", "show", "cd", "validate", "rm", "start", "attach", "switch",
		"finish", "reopen", "reset", "status", "accounts", "events", "watch", "init", "doctor", "config"} {
		if !contains(known, name) {
			t.Errorf("%s has no parser", name)
		}
	}
}

func TestUnbuiltCommandSaysSo(t *testing.T) {
	testutil.Isolated(t)
	emptyTasks(t)
	if code, _, _ := call("watch", "--once"); code != 0 && code != 1 {
		t.Errorf("got %d", code)
	}
}

func TestArgsAfterDoubleDashOnlyForLaunchingCommands(t *testing.T) {
	testutil.Isolated(t)
	if code, _, _ := call("list", "--", "--model", "opus"); code != 2 {
		t.Errorf("got %d", code)
	}
}

// The parser, against what Python's argparse gave for each command line.

func parsed(t *testing.T, argv ...string) (*commands.Args, int, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	a := &commands.Args{}
	code := -1
	done, bad := parse(a, argv, &out)
	switch {
	case done:
		code = 0
	case bad != nil:
		bad.print(&errOut)
		code = 2
	}
	return a, code, out.String() + errOut.String()
}

func TestVersion(t *testing.T) {
	for _, args := range [][]string{{"--version"}, {"--json", "--version"}, {"--config", "x.toml", "--version"}, {"--config=x", "--version", "list"}, {"--bogus", "--version"}} {
		code, out, errOut := call(args...)
		if code != 0 || out != "barn 0.1.0\n" || errOut != "" {
			t.Errorf("%v: got %d %q %q", args, code, out, errOut)
		}
	}
}

func TestUsageErrorsAreTwoLinesAndExit2(t *testing.T) {
	cases := []struct {
		want string
		argv []string
	}{
		{"barn: error: unrecognized arguments: --bogus", []string{"--bogus", "list"}},
		{"barn: error: unrecognized arguments: --bogus", []string{"new", "x", "a", "--bogus"}},
		{"barn show: error: the following arguments are required: task", []string{"--json", "show"}},
		{"barn: error: unrecognized arguments: y", []string{"show", "x", "y"}},
		{"barn list: error: argument --json: ignored explicit argument '1'", []string{"list", "--json=1"}},
		{"barn show: error: the following arguments are required: task", []string{"show", "-x"}},
		{"barn: error: argument <command>: invalid choice: 'xyz' (choose from new,", []string{"xyz"}},
		{"barn switch: error: the following arguments are required: task, account", []string{"switch"}},
		{"barn new: error: argument --priority: invalid choice: 'x' (choose from", []string{"new", "a", "--priority", "x"}},
		{"barn switch: error: the following arguments are required: account", []string{"switch", "x"}},
		{"barn events: error: argument --tail: invalid int value: 'x'", []string{"events", "--tail", "x"}},
		{"barn events: error: argument --tail: must be 0 or more", []string{"events", "--tail", "-1"}},
		{"barn events: error: argument --tail: must be 0 or more", []string{"events", "--tail=-3"}},
		{"barn events: error: argument --until: not allowed with argument --follow", []string{"events", "--follow", "--until", "2h"}},
		{"barn validate: error: argument --status: not allowed with argument task", []string{"validate", "x", "--status", "done"}},
		{"barn validate: error: argument --all: not allowed with argument task", []string{"validate", "--all", "x"}},
		{"barn validate: error: argument --status: invalid choice: 'later'", []string{"validate", "--status", "later"}},
		{"barn events: error: argument --kind: expected one argument", []string{"events", "--kind", "--follow"}},
		{"barn: error: argument --config: expected one argument", []string{"--config"}},
	}
	for _, c := range cases {
		want, argv := c.want, c.argv
		code, out, errOut := call(argv...)
		lines := strings.Split(strings.TrimSuffix(errOut, "\n"), "\n")
		if code != 2 || out != "" || len(lines) != 2 || !strings.HasPrefix(lines[0], "usage: barn") || !strings.HasPrefix(lines[1], want) {
			t.Errorf("%v: got %d %q %q", argv, code, out, errOut)
		}
	}
}

func TestNewUsageShowsTheFromMetavar(t *testing.T) {
	code, _, errOut := call("new", "--from")
	lines := strings.Split(strings.TrimSuffix(errOut, "\n"), "\n")
	if code != 2 || len(lines) != 2 || !strings.Contains(lines[0], " [--from LINK] ") ||
		lines[1] != "barn new: error: argument --from: expected one argument" {
		t.Fatalf("got %d %q", code, errOut)
	}
}

func TestOptionsGoBeforeOrAfterPositionals(t *testing.T) {
	cases := []struct {
		argv []string
		want commands.Args
	}{
		{[]string{"new", "x", "--type", "coding", "a b"}, commands.Args{Command: "new", Name: "x", Type: "coding", Text: "a b"}},
		{[]string{"new", "--type", "coding", "x", "a b"}, commands.Args{Command: "new", Name: "x", Type: "coding", Text: "a b"}},
		{[]string{"list", "--stat", "done"}, commands.Args{Command: "list", Status: "done"}},
		{[]string{"start", "x", "--no-o"}, commands.Args{Command: "start", Task: "x", NoOpen: true}},
		{[]string{"start", "x", "--recipe", "a", "--no-recipe=b", "--recipe", "c"}, commands.Args{Command: "start", Task: "x", Recipes: []string{"a", "c"}, NoRecipes: []string{"b"}}},
		{[]string{"finish", "--no-r", "a", "x"}, commands.Args{Command: "finish", Task: "x", NoRecipes: []string{"a"}}},
		{[]string{"start", "x", "--account", "h:a", "--folder=/w"}, commands.Args{Command: "start", Task: "x", Account: "h:a", Folder: "/w"}},
		{[]string{"switch", "x", "h:a", "--no-open"}, commands.Args{Command: "switch", Task: "x", Account: "h:a", NoOpen: true}},
		{[]string{"switch", "x", "--no-open", "h:a"}, commands.Args{Command: "switch", Task: "x", Account: "h:a", NoOpen: true}},
		{[]string{"events", "--tail", "5"}, commands.Args{Command: "events", Tail: ptr(5)}},
		{[]string{"events", "--tail=0"}, commands.Args{Command: "events", Tail: ptr(0)}},
		{[]string{"new", "x", "--due", "-3"}, commands.Args{Command: "new", Name: "x", Due: "-3"}},
		{[]string{"new", "x", "--due="}, commands.Args{Command: "new", Name: "x"}},
		{[]string{"validate"}, commands.Args{Command: "validate"}},
		{[]string{"validate", "--json", "ui"}, commands.Args{Command: "validate", JSON: true, Task: "ui"}},
		{[]string{"--js", "list", "--conf", "c"}, commands.Args{Command: "list", JSON: true, Config: "c"}},
		{[]string{"finish", "--f", "x"}, commands.Args{Command: "finish", Task: "x", Force: true}},
		{[]string{"show", "-1"}, commands.Args{Command: "show", Task: "-1"}},
		{[]string{"rm", "-f", "a"}, commands.Args{Command: "rm", Task: "a", Force: true}},
		{[]string{"ls", "--all"}, commands.Args{Command: "ls", All: true}},
		{[]string{"--json", "--config", "a", "cd", "x", "--config=b"}, commands.Args{Command: "cd", JSON: true, Config: "b", Task: "x"}},
		{[]string{}, commands.Args{}},
	}
	for _, c := range cases {
		got, code, msg := parsed(t, c.argv...)
		if code != -1 || !reflect.DeepEqual(*got, c.want) {
			t.Errorf("%v: got %d %q %+v, want %+v", c.argv, code, msg, *got, c.want)
		}
	}
}

func ptr(n int) *int { return &n }

const quoteText = `quote the text, as in barn new fix-login "Fix the login redirect"`

// Each renamed or removed option, and a text in several words, is a usage error that says what to write.
func TestOldFormsSayWhatToWrite(t *testing.T) {
	const useAccount, useFolder, useTail = "--on was renamed: use --account", "--in was renamed: use --folder", "-n was renamed: use --tail"
	const afterTask = "--to was removed: give the account after the task, as in barn switch fix-login codex:work"
	for _, c := range []struct {
		want string
		argv []string
	}{
		{useAccount, []string{"start", "x", "--on", "h:a"}},
		{useAccount, []string{"start", "--on=h:a", "x"}},
		{useAccount, []string{"start", "x", "--on"}},
		{useAccount, []string{"new", "x", "--start", "--on", "h:a"}},
		{useAccount, []string{"new", "x", "--on", "h:a"}},
		{useFolder, []string{"start", "x", "--in", "/w"}},
		{useFolder, []string{"new", "x", "--start", "--in", "/w"}},
		{afterTask, []string{"switch", "x", "--to", "h:a"}},
		{afterTask, []string{"switch", "--to=h:a", "x"}},
		{useTail, []string{"events", "-n", "5"}},
		{useTail, []string{"events", "-n5"}},
		{useTail, []string{"events", "-n=5", "--follow"}},
		{quoteText, []string{"new", "x", "fix", "the", "login"}},
		{quoteText, []string{"new", "x", "a", "--type", "coding", "b"}},
		{quoteText, []string{"new", "fix the", "login"}},
	} {
		code, out, errOut := call(c.argv...)
		want := "\nbarn " + c.argv[0] + ": error: " + c.want + "\n"
		if code != 2 || out != "" || !strings.HasPrefix(errOut, "usage: barn "+c.argv[0]+" ") || !strings.HasSuffix(errOut, want) {
			t.Errorf("%v: got %d %q %q", c.argv, code, out, errOut)
		}
	}
}

// The old options stay out of the usage line and the help, and no prefix reaches them.
func TestOldOptionsAreHidden(t *testing.T) {
	for command, old := range map[string][]string{"start": {"--on", "--in"}, "new": {"--on", "--in"}, "switch": {"--to"}, "events": {"-n"}} {
		_, out, _ := call(command, "--help")
		for _, name := range old {
			if strings.Contains(out, name+" ") {
				t.Errorf("%s shows %s:\n%s", command, name, out)
			}
		}
	}
	if code, _, errOut := call("start", "x", "--i", "/w"); code != 2 || !strings.Contains(errOut, "unrecognized arguments: --i") {
		t.Errorf("--i: %d %q", code, errOut)
	}
}

func TestWhen(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Skip(err)
	}
	now := time.Date(2026, 12, 20, 15, 0, 0, 0, paris)
	clock.Set(now)
	t.Cleanup(func() { clock.Set(time.Time{}) })
	for text, want := range map[string]time.Time{
		"45s":                              now.Add(-45 * time.Second),
		"30m":                              now.Add(-30 * time.Minute),
		"2h":                               now.Add(-2 * time.Hour),
		"3d":                               now.Add(-72 * time.Hour),
		"1.5D":                             now.Add(-36 * time.Hour),
		"2h40m50s":                         now.Add(-(2*time.Hour + 40*time.Minute + 50*time.Second)),
		"3h40":                             now.Add(-(3*time.Hour + 40*time.Minute)),
		"30":                               now.Add(-30 * time.Second),
		"2026-12-20T14:30:15":              time.Date(2026, 12, 20, 14, 30, 15, 0, paris),
		"2026-12-20 14:30":                 time.Date(2026, 12, 20, 14, 30, 0, 0, paris),
		"2026-12-20 14:30:15.5":            time.Date(2026, 12, 20, 14, 30, 15, 500000000, paris),
		"2026-12-20T16:14:30.807341+01:00": time.Date(2026, 12, 20, 15, 14, 30, 807341000, time.UTC),
		"2026-12-20T09:00:00-05:00":        time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC),
		"2026-12-20T14:30:15Z":             time.Date(2026, 12, 20, 14, 30, 15, 0, time.UTC),
		"2026-12-20":                       time.Date(2026, 12, 20, 0, 0, 0, 0, paris),
		"2026-12-20T14:30":                 time.Date(2026, 12, 20, 14, 30, 0, 0, paris),
		"2026-07-01T14:30":                 time.Date(2026, 7, 1, 14, 30, 0, 0, paris),
	} {
		if got, err := parseWhen(text); err != nil || !got.Equal(want) {
			t.Errorf("%s: got %v %v, want %v", text, got, err, want)
		}
	}
	if got, err := parseWhen("100000d"); err != nil || !got.Equal(now.Add(-100000*24*time.Hour)) {
		t.Errorf("a very long time ago: %v %v", got, err)
	}
	for _, bad := range []string{"", "d", "0h", "-2h", "99999999999d", "1e3", "30 m", "+5s", "3w", "2hd", "40m2h", "2026-13-01", "2026-02-30", "12-20-2026", "20-12-2026", "12/20/2026", "2026-12-20T", "2026-12-20T14", "2026-12-20T25:00", "2026-12-20+01:00", "yesterday"} {
		if got, err := parseWhen(bad); err == nil {
			t.Errorf("%q: got %v", bad, got)
		}
	}
	for text, want := range map[string]time.Duration{"999999999": 999999999 * time.Second, "1766358000s": 1766358000 * time.Second, "20000d6": 480006 * time.Hour} {
		if got, err := parseWhen(text); err != nil || !got.Equal(now.Add(-want)) {
			t.Errorf("%s: got %v %v", text, got, err)
		}
	}
	for _, epoch := range []string{"1000000000", "1766358000", "1766358000.5", "1766358000123"} {
		for _, flag := range []string{"--since", "--until"} {
			code, out, errOut := call("events", flag, epoch)
			want := "barn events: error: argument " + flag + ": " + epoch + " looks like an epoch time: give a date or timestamp, such as 2026-12-21T23:00:00Z, or a duration with a unit\n"
			if code != 2 || out != "" || !strings.HasSuffix(errOut, want) {
				t.Errorf("%s %s: got %d %q %q", flag, epoch, code, out, errOut)
			}
		}
	}
	code, _, errOut := call("events", "--since", "soon")
	if code != 2 || !strings.HasSuffix(errOut, "barn events: error: argument --since: invalid value: 'soon' (want "+whenForms+")\n") {
		t.Errorf("got %d %q", code, errOut)
	}
}

func TestEveryIsNilUnlessGiven(t *testing.T) {
	a, _, _ := parsed(t, "watch", "--once")
	if a.Every != nil {
		t.Errorf("got %v", *a.Every)
	}
	a, _, _ = parsed(t, "watch", "--every", "2m")
	if a.Every == nil || *a.Every != "2m" {
		t.Errorf("got %v", a.Every)
	}
}

func TestAmbiguousPrefix(t *testing.T) {
	_, code, msg := parsed(t, "start", "x", "--n")
	if code != 2 || !strings.Contains(msg, "--n could match --no-open, --no-recipe") {
		t.Errorf("--n is --no-open or --no-recipe: %d %q", code, msg)
	}
	_, code, msg = parsed(t, "finish", "x", "--k", "--fo")
	if code != -1 {
		t.Errorf("got %d %q", code, msg)
	}
	_, code, msg = parsed(t, "doctor", "--c", "x", "--j")
	if code != -1 {
		t.Errorf("got %d %q", code, msg)
	}
}

func TestHelpExitsZero(t *testing.T) {
	for _, argv := range [][]string{{"-h"}, {"--help"}, {"show", "--help"}, {"new", "-h"}} {
		code, out, errOut := call(argv...)
		if code != 0 || !strings.HasPrefix(out, "usage: barn") || errOut != "" {
			t.Errorf("%v: got %d %q %q", argv, code, out, errOut)
		}
	}
}

func TestDoubleDashSplitsOffHarnessArgs(t *testing.T) {
	testutil.Isolated(t)
	emptyTasks(t)
	var got []string
	replace(t, "start", func(a *commands.Args) (int, error) { got = a.HarnessArgs; return 0, nil })
	if code, _, errOut := call("start", "x", "--", "--model", "opus", "--"); code != 0 || !reflect.DeepEqual(got, []string{"--model", "opus", "--"}) {
		t.Errorf("got %d %q %v", code, errOut, got)
	}
	code, _, errOut := call("--", "x")
	if code != 2 || errOut != "usage: barn status [-h] [--json] [--config CONFIG]\nbarn status: error: takes no args after --\n" {
		t.Errorf("got %d %q", code, errOut)
	}
}
