package config

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/testutil"
)

const specExample = `
tasks_dir = "~/Tasks"
default_account = "claude-code:work"

[accounts.claude-code]
work = "~/.claude"
second = "~/.config/claude-second"

[harness.claude-code]
usage = "probe"
usage_interval = "15m"
args = []

[steps]
write_task   = { text = "/create-task $BARN_TEXT", account = "claude-code:work", session = "new" }
setup_folder = { shell = "~/.config/barn/setup.sh" }
on_limit     = { switch_to = "claude-code:second" }
open_session = { shell = 'tmux new-window "$BARN_ATTACH"' }

[events]
"task.finished" = [{ shell = "~/.config/barn/log-done.sh" }]
"*" = [{ shell = "python3 -m mymod" }]

[watch]
interval = "60s"
`

// write writes a config, and checks that its schema and the loader agree on it.
func write(t *testing.T, dir, text string) string {
	t.Helper()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	configInStep(t, path, text)
	return path
}

func code(t *testing.T, err error) *errs.Error {
	t.Helper()
	var e *errs.Error
	if !errors.As(err, &e) {
		t.Fatalf("want a *errs.Error, got %v", err)
	}
	return e
}

func TestPathsExpandVarsAsExpandvarsDoes(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	path := write(t, dir, `tasks_dir = "$ROOT/Tasks"
state_dir = "${ROOT}/state"
cache_dir = "${ROOT}/cache"
recipes_dir = "$ROOT/recipes"

[accounts.claude-code]
work = "$NOPE/acc"
`)
	cfg, err := LoadConfig(path, map[string]string{"HOME": dir, "ROOT": "/data/r"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TasksDir != "/data/r/Tasks" || cfg.StateDir != "/data/r/state" || cfg.CacheDir != "/data/r/cache" || cfg.RecipesDir != "/data/r/recipes" {
		t.Fatalf("%s %s %s %s", cfg.TasksDir, cfg.StateDir, cfg.CacheDir, cfg.RecipesDir)
	}
	account, err := cfg.Account("claude-code:work")
	if err != nil {
		t.Fatal(err)
	}
	if account.ConfigDir != "$NOPE/acc" {
		t.Fatalf("an unset variable changed: %s", account.ConfigDir)
	}
}

func mustLoad(t *testing.T, path string) *Config {
	t.Helper()
	cfg, err := LoadConfig(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestConfigPathOrder(t *testing.T) {
	cases := []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"BARN_CONFIG": "/x/c.toml", "XDG_CONFIG_HOME": "/xdg"}, "/x/c.toml"},
		{map[string]string{"XDG_CONFIG_HOME": "/xdg", "HOME": "/h"}, "/xdg/barn/config.toml"},
		{map[string]string{"HOME": "/h"}, "/h/.config/barn/config.toml"},
	}
	for _, c := range cases {
		if got := ConfigPath(c.env); got != c.want {
			t.Errorf("ConfigPath(%v) = %q, want %q", c.env, got, c.want)
		}
	}
}

func TestConfigPathReadsTheEnvironment(t *testing.T) {
	home := testutil.Isolated(t)
	if got, want := ConfigPath(nil), filepath.Join(home, ".config", "barn", "config.toml"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestStateDir(t *testing.T) {
	if got := StateDir(map[string]string{"XDG_STATE_HOME": "/s", "HOME": "/h"}); got != "/s/barn" {
		t.Error(got)
	}
	if got := StateDir(map[string]string{"HOME": "/h"}); got != "/h/.local/state/barn" {
		t.Error(got)
	}
}

func TestCacheDir(t *testing.T) {
	if got := CacheDir(map[string]string{"XDG_CACHE_HOME": "/c", "HOME": "/h"}); got != "/c/barn" {
		t.Error(got)
	}
	if got := CacheDir(map[string]string{"HOME": "/h"}); got != "/h/.cache/barn" {
		t.Error(got)
	}
}

func TestParseDuration(t *testing.T) {
	cases := []struct {
		text    any
		seconds float64
	}{
		{"30s", 30}, {"15m", 900}, {"2h", 7200}, {"45", 45}, {90, 90}, {1.5, 1.5}, {"0.5h", 1800},
		{"20s", 20}, {"3d", 259200}, {"1.5d", 129600}, {"2H", 7200}, {"2.", 2}, {".5h", 1800},
		{"2h40m50s", 9650}, {"1d6h", 108000}, {"1d30s", 86430}, {"1D2H", 93600}, {"0h30m", 1800},
		{"1d6", 108000}, {"3h40", 13200}, {"5m30", 330}, {"2h40m50", 9650}, {"1d2h3m4", 93784},
	}
	for _, c := range cases {
		got, err := ParseDuration(c.text)
		if err != nil || got != c.seconds {
			t.Errorf("ParseDuration(%#v) = %v, %v; want %v", c.text, got, err, c.seconds)
		}
	}
}

func TestWatchIntervalTakesTheSameDurations(t *testing.T) {
	testutil.Isolated(t)
	for text, want := range map[string]float64{"'1d6h'": 108000, "'2h40'": 9600, "'1.5h'": 5400, "90": 90} {
		if cfg := mustLoad(t, write(t, t.TempDir(), "[watch]\ninterval = "+text+"\n")); cfg.WatchInterval != want {
			t.Errorf("%s: %v, want %v", text, cfg.WatchInterval, want)
		}
	}
}

func TestParseDurationRefuses(t *testing.T) {
	inf := math.Inf(1)
	for _, text := range []any{"", "m", "15x", "fast", "-3s", true, "inf", "1e999", "nan", "infs", "0", "0s", 0, -1, inf,
		"40m2h", "2h2h", "2h30m5m", "30s5", "2h40m50s5", "1.5h30m", "2h1.5m", "2h 40m", "h40", "2h40x", "2h-5m", "3w", "0h0m", nil, "2026-12-20",
		"30 m", " 30m", "30m ", " 2h40m ", "30\n", "1_000", "1_000s", "+5s", "+5", "-5", "1e3", "1e3s", "1e400", "0x10", "infinity", ".", ".s", "٣s",
		"99999999999d", "106752d", "99999999999d1h", 1e10, int64(math.MaxInt64)} {
		if got, err := ParseDuration(text); err == nil {
			t.Errorf("ParseDuration(%#v) = %v, want an error", text, got)
		} else if !strings.HasPrefix(err.Error(), "not a duration: ") || !strings.Contains(err.Error(), "write 20s, 30m, 2h, 3d, 2h40m50s, or a number of seconds)") {
			t.Errorf("ParseDuration(%#v): %v", text, err)
		}
	}
}

func TestParseHandlerForms(t *testing.T) {
	cases := []struct {
		value any
		want  HandlerSpec
	}{
		{model.NewDict("shell", "echo hi"), HandlerSpec{Kind: "shell", Value: "echo hi"}},
		{model.NewDict("text", "do $BARN_TEXT", "session", "new"), HandlerSpec{Kind: "text", Value: "do $BARN_TEXT", Session: "new"}},
		{model.NewDict("text", "p", "account", "fake:a", "session", "new"), HandlerSpec{Kind: "text", Value: "p", On: "fake:a", Session: "new"}},
		{model.NewDict("switch_to", "claude-code:second"), HandlerSpec{Kind: "switch_to", Value: "claude-code:second"}},
	}
	for _, c := range cases {
		got, err := ParseHandler(c.value)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("ParseHandler(%v) = %v, %v; want %v", c.value, got, err, c.want)
		}
	}
}

func TestParseHandlerRefuses(t *testing.T) {
	testutil.Isolated(t)
	values := []any{
		3,
		nil,
		"echo hi",
		[]any{"echo"},
		&model.Dict{},
		model.NewDict("shell", "a", "agent", "b"),
		model.NewDict("shell", 3),
		model.NewDict("agent", "p"),
		model.NewDict("text", "p"),
		model.NewDict("text", "p", "account", "nocolon", "session", "new"),
		model.NewDict("text", "p", "extra", 1, "session", "new"),
		model.NewDict("python", "mod:fn"),
		model.NewDict("python", "nocolon"),
		model.NewDict("switch_to", "nocolon"),
		model.NewDict("run", "x"),
	}
	for _, v := range values {
		_, err := ParseHandler(v)
		if e := code(t, err); e.Code != "E005" {
			t.Errorf("ParseHandler(%v): %v", v, err)
		}
	}
}

func TestPythonHandlersWereRemoved(t *testing.T) {
	home := testutil.Isolated(t)
	_, err := ParseHandler(model.NewDict("python", "m:f"))
	want := `config: bad handler {python = "m:f"}: python handlers were removed; run it as a shell handler, ` +
		`such as { shell = "python3 -m m" } (in ` + filepath.Join(home, ".config", "barn", "config.toml") + ")"
	if e := code(t, err); e.Code != "E005" || e.Message != want {
		t.Fatalf("got %v\nwant %s", err, want)
	}
	dir := t.TempDir()
	path := write(t, dir, "[events]\n\"*\" = [{ python = \"mymod:on_event\" }]\n")
	_, err = LoadConfig(path, nil)
	want = `config: bad handler {python = "mymod:on_event"}: python handlers were removed; run it as a shell ` +
		`handler, such as { shell = "python3 -m mymod" } (in ` + path + ")"
	if e := code(t, err); e.Code != "E005" || e.Message != want {
		t.Fatalf("got %v\nwant %s", err, want)
	}
}

func TestMissingFileAtTheDefaultPathGivesDefaults(t *testing.T) {
	home := testutil.Isolated(t)
	cfg := mustLoad(t, "")
	if cfg.Path != filepath.Join(home, ".config", "barn", "config.toml") {
		t.Error(cfg.Path)
	}
	if cfg.TasksDir != filepath.Join(home, "barn-tasks") {
		t.Error(cfg.TasksDir)
	}
	if cfg.StateDir != filepath.Join(home, ".local", "state", "barn") {
		t.Error(cfg.StateDir)
	}
	if cfg.CacheDir != filepath.Join(home, ".cache", "barn") {
		t.Error(cfg.CacheDir)
	}
	if cfg.DefaultOn != "" || cfg.WatchInterval != 60.0 {
		t.Error(cfg.DefaultOn, cfg.WatchInterval)
	}
	if cfg.Accounts.Len() != 0 || cfg.Steps.Len() != 0 || cfg.Events.Len() != 0 || cfg.Raw.Len() != 0 {
		t.Error("want empty tables")
	}
}

func TestMissingNamedFileIsE005(t *testing.T) {
	testutil.Isolated(t)
	missing := filepath.Join(t.TempDir(), "nope.toml")
	_, err := LoadConfig(missing, nil)
	if e := code(t, err); e.Code != "E005" || e.Message != "config: no such file (in "+missing+")" {
		t.Errorf("--config: got %v", err)
	}
	t.Setenv("BARN_CONFIG", missing)
	_, err = LoadConfig("", nil)
	if e := code(t, err); e.Code != "E005" || e.Message != "config: no such file (in "+missing+")" {
		t.Errorf("BARN_CONFIG: got %v", err)
	}
}

func TestStateDirKeyOverridesXDG(t *testing.T) {
	home := testutil.Isolated(t)
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "xdg"))
	if got := mustLoad(t, write(t, dir, "state_dir = \"~/barn-state\"\n")).StateDir; got != filepath.Join(home, "barn-state") {
		t.Error(got)
	}
	if got := mustLoad(t, write(t, dir, "state_dir = \""+dir+"/s\"\n")).StateDir; got != filepath.Join(dir, "s") {
		t.Error(got)
	}
	if got := mustLoad(t, write(t, dir, "")).StateDir; got != filepath.Join(dir, "xdg", "barn") {
		t.Error(got)
	}
}

func TestCacheDirKeyOverridesXDG(t *testing.T) {
	home := testutil.Isolated(t)
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "xdg"))
	if got := mustLoad(t, write(t, dir, "cache_dir = \"~/barn-cache\"\n")).CacheDir; got != filepath.Join(home, "barn-cache") {
		t.Error(got)
	}
	if got := mustLoad(t, write(t, dir, "cache_dir = \""+dir+"/c\"\n")).CacheDir; got != filepath.Join(dir, "c") {
		t.Error(got)
	}
	if got := mustLoad(t, write(t, dir, "state_dir = \""+dir+"/s\"\n")).CacheDir; got != filepath.Join(dir, "xdg", "barn") {
		t.Error(got)
	}
}

func TestLoadUsesBarnConfig(t *testing.T) {
	testutil.Isolated(t)
	path := write(t, t.TempDir(), "tasks_dir = \"/t\"\n")
	t.Setenv("BARN_CONFIG", path)
	if got := mustLoad(t, "").TasksDir; got != "/t" {
		t.Error(got)
	}
}

func TestTheSpecExampleLoads(t *testing.T) {
	home := testutil.Isolated(t)
	cfg := mustLoad(t, write(t, t.TempDir(), specExample))
	if cfg.TasksDir != filepath.Join(home, "Tasks") || cfg.DefaultOn != "claude-code:work" {
		t.Error(cfg.TasksDir, cfg.DefaultOn)
	}
	for on, dir := range map[string]string{
		"claude-code:work":   filepath.Join(home, ".claude"),
		"claude-code:second": filepath.Join(home, ".config", "claude-second"),
	} {
		a, err := cfg.Account(on)
		if err != nil || a.ConfigDir != dir {
			t.Error(on, a, err)
		}
	}
	settings := cfg.HarnessSettings("claude-code")
	if !reflect.DeepEqual(settings, map[string]any{"usage": "probe", "usage_interval": "15m", "args": []any{}}) {
		t.Errorf("%#v", settings)
	}
	if got := cfg.Steps.Get("write_task"); !reflect.DeepEqual(got, RecipeStep{Handlers: []HandlerSpec{{Kind: "text", Value: "/create-task $BARN_TEXT", On: "claude-code:work", Session: "new"}}}) {
		t.Error(got)
	}
	if got := cfg.Steps.Get("on_limit"); !reflect.DeepEqual(got, RecipeStep{Handlers: []HandlerSpec{{Kind: "switch_to", Value: "claude-code:second"}}}) {
		t.Error(got)
	}
	if got := cfg.Events.Get("task.finished"); !reflect.DeepEqual(got, []HandlerSpec{{Kind: "shell", Value: "~/.config/barn/log-done.sh"}}) {
		t.Error(got)
	}
	if got := cfg.Events.Get("*"); !reflect.DeepEqual(got, []HandlerSpec{{Kind: "shell", Value: "python3 -m mymod"}}) {
		t.Error(got)
	}
	if cfg.WatchInterval != 60.0 {
		t.Error(cfg.WatchInterval)
	}
	if got := cfg.Raw.Get("watch"); !model.Equal(got, model.NewDict("interval", "60s")) {
		t.Error(got)
	}
	var keys []string
	for _, k := range cfg.Steps.Keys() {
		keys = append(keys, k.(string))
	}
	if strings.Join(keys, " ") != "write_task setup_folder on_limit open_session" {
		t.Error("steps keep the file's order:", keys)
	}
}

func TestAnEventHandlerAloneIsAListOfOne(t *testing.T) {
	testutil.Isolated(t)
	cfg := mustLoad(t, write(t, t.TempDir(), "[events]\n\"task.created\" = { shell = \"echo hi\" }\n"))
	if cfg.Events.Len() != 1 || !reflect.DeepEqual(cfg.Events.Get("task.created"), []HandlerSpec{{Kind: "shell", Value: "echo hi"}}) {
		t.Error(cfg.Events.Items())
	}
}

func TestAllAccountsSortedByOn(t *testing.T) {
	testutil.Isolated(t)
	cfg := mustLoad(t, write(t, t.TempDir(), "[accounts.fake]\nz = \"/z\"\na = \"/a\"\n[accounts.claude-code]\nw = \"/w\"\n"))
	var got []string
	for _, a := range cfg.AllAccounts() {
		got = append(got, a.On())
	}
	if strings.Join(got, " ") != "claude-code:w fake:a fake:z" {
		t.Error(got)
	}
}

func TestAccountUnknownIsE007(t *testing.T) {
	testutil.Isolated(t)
	cfg := mustLoad(t, write(t, t.TempDir(), "[accounts.fake]\na = \"/a\"\n"))
	for _, on := range []string{"fake:b", "codex:a", "fake"} {
		_, err := cfg.Account(on)
		if e := code(t, err); e.Code != "E007" {
			t.Error(on, err)
		}
	}
}

func TestBadConfigIsE005NamingPathAndProblem(t *testing.T) {
	testutil.Isolated(t)
	cases := []struct{ text, problem string }{
		{"tasks_dir = = 3", "bad TOML"},
		{"[steps]\nstart = 'echo'\n", `unknown step "start"`},
		{"[steps]\nsetup_folder = 3\n", "bad handler"},
		{"[events]\n'*' = [3]\n", "bad handler"},
		{"[watch]\ninterval = 'soon'\n", "not a duration"},
		{"[watch]\nauto = 'no'\n", `watch.auto = "no": write true or false`},
		{"[watch]\nauto = 1\n", "watch.auto = 1: write true or false"},
		{"[watch]\ninterval = 'inf'\n", "not a duration"},
		{"[watch]\ninterval = 0\n", "not a duration"},
		{"[watch]\ninterval = '40m2h'\n", `not a duration: "40m2h" (write 20s, 30m, 2h, 3d, 2h40m50s, or a number of seconds)`},
		{"[harness.fake]\nusage_interval = 'soon'\n", `harness.fake.usage_interval: not a duration: "soon" (write 20s, 30m, 2h, 3d, 2h40m50s, or a number of seconds)`},
		{"[harness.fake]\nusage_interval = 0\n", "harness.fake.usage_interval: not a duration"},
		{"[harness.fake]\nusage_interval = '4m'\n", `harness.fake.usage_interval = "4m" is under 5m, and each read runs the harness; write 5m or more`},
		{"[harness.fake]\nusage_interval = 299\n", `harness.fake.usage_interval = 299 is under 5m, and each read runs the harness; write 5m or more`},
		{"recent_done = 5\n", `unknown key "recent_done"`},
		{"tasks_dir = 3\n", "tasks_dir"},
		{"state_dir = 3\n", "state_dir"},
		{"state_dir = ''\n", "state_dir"},
		{"cache_dir = 3\n", "cache_dir"},
		{"cache_dir = ''\n", "cache_dir"},
		{"default_account = 'nocolon'\n", "no account nocolon"},
		{"accounts = 3\n", "accounts must be a table"},
		{"[accounts.fake]\na = 3\n", "accounts.fake.a"},
	}
	for _, c := range cases {
		path := write(t, t.TempDir(), c.text)
		_, err := LoadConfig(path, nil)
		e := code(t, err)
		if e.Code != "E005" || !strings.Contains(e.Message, c.problem) || !strings.Contains(e.Message, path) {
			t.Errorf("%q: %v", c.text, err)
		}
	}
}

func TestReprIsTOML(t *testing.T) {
	cases := map[string]any{
		`"a\"b"`:                                `a"b`,
		`{shell = "x", "a b" = [1, 2.5, true]}`: model.NewDict("shell", "x", "a b", []any{1, 2.5, true}),
		`inf`:                                   math.Inf(1),
	}
	for want, v := range cases {
		if got := Repr(v); got != want {
			t.Errorf("Repr(%#v) = %s, want %s", v, got, want)
		}
	}
}

func TestAnAccountNameUnsafeInAPathIsRefused(t *testing.T) {
	testutil.Isolated(t)
	for _, c := range []struct{ key, shown string }{
		{`""`, `""`},
		{`"."`, `"."`},
		{`".."`, `".."`},
		{`"a/b"`, `"a/b"`},
		{`"/a"`, `"/a"`},
		{`"x/../../../../Tasks/todo/t/.barn"`, `"x/../../../../Tasks/todo/t/.barn"`},
		{`'a\b'`, `"a\\b"`},
		{`"a\u0000b"`, `"a\u0000b"`},
	} {
		for _, harness := range []string{"claude-code", "codex", "grok", "fake"} {
			_, err := LoadConfig(write(t, t.TempDir(), "[accounts."+harness+"]\n"+c.key+" = \"~/x\"\n"), nil)
			e := code(t, err)
			if want := "accounts." + harness + ": " + c.shown + " isn't an account name"; e.Code != "E005" || !strings.Contains(e.Message, want) {
				t.Errorf("%s: %s %q, want E005 with %q", c.key, e.Code, e.Message, want)
			}
		}
	}
}

func TestWatchAutoIsOnUnlessFalse(t *testing.T) {
	for text, want := range map[string]bool{"": true, "[watch]\nauto = true\n": true, "[watch]\nauto = false\n": false} {
		if cfg := mustLoad(t, write(t, t.TempDir(), text)); cfg.WatchAuto != want {
			t.Errorf("%q: got %v", text, cfg.WatchAuto)
		}
	}
}

// A usage read runs the harness, and on Claude Code it's a request on the account, so usage_interval is at least 5m,
// unless the reads are off.
func TestUsageIntervalIsAtLeastFiveMinutes(t *testing.T) {
	testutil.Isolated(t)
	for _, text := range []string{"[harness.fake]\nusage_interval = '5m'\n", "[harness.fake]\nusage_interval = 300\n", "[harness.fake]\nusage = 'off'\nusage_interval = '1m'\n"} {
		if _, err := LoadConfig(write(t, t.TempDir(), text), nil); err != nil {
			t.Errorf("%q: %v", text, err)
		}
	}
}
