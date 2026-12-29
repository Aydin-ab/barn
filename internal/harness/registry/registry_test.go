package registry

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/harness/claudecode"
	"github.com/Aydin-ab/barn/internal/harness/codex"
	"github.com/Aydin-ab/barn/internal/harness/fake"
	"github.com/Aydin-ab/barn/internal/harness/grok"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

func TestBuiltinHarnesses(t *testing.T) {
	names := HarnessNames()
	for name := range Builtins {
		if !slices.Contains(names, name) {
			t.Fatalf("%s missing from %v", name, names)
		}
	}
	if !slices.Equal(names, []string{"claude-code", "codex", "grok"}) {
		t.Fatal("a build users get has exactly the real harnesses:", names)
	}
}

// withFake registers the fake harness for one test, as a test build or one tagged fake does.
func withFake(t *testing.T) {
	t.Helper()
	Register("fake", fake.New, fake.SettingKeys)
	t.Cleanup(func() { delete(Builtins, "fake"); delete(settings, "fake") })
}

func TestGetHarnessBuildsTheAdapterInItsStateFolder(t *testing.T) {
	testutil.Isolated(t)
	withFake(t)
	state := t.TempDir()
	h, err := GetHarness("fake", map[string]any{}, &run.ScriptedRunner{Lenient: true}, state)
	if err != nil {
		t.Fatal(err)
	}
	f, ok := h.(*fake.FakeHarness)
	if !ok || h.Name() != "fake" {
		t.Fatalf("%T", h)
	}
	if f.Folder() != filepath.Join(state, "harness", "fake") {
		t.Fatal(f.Folder())
	}
	h, err = GetHarness("claude-code", map[string]any{}, &run.ScriptedRunner{Lenient: true}, state)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := h.(*claudecode.ClaudeCode); !ok {
		t.Fatalf("%T", h)
	}
	h, err = GetHarness("codex", map[string]any{}, &run.ScriptedRunner{Lenient: true}, state)
	if err != nil {
		t.Fatal(err)
	}
	if c, ok := h.(*codex.Codex); !ok || c.CacheDir != filepath.Join(state, "harness", "codex") {
		t.Fatalf("%T", h)
	}
	h, err = GetHarness("grok", map[string]any{}, &run.ScriptedRunner{Lenient: true}, state)
	if err != nil {
		t.Fatal(err)
	}
	if g, ok := h.(*grok.Grok); !ok || g.CacheDir != filepath.Join(state, "harness", "grok") {
		t.Fatalf("%T", h)
	}
}

func TestUnknownHarnessIsE006(t *testing.T) {
	_, err := GetHarness("nope", nil, &run.ScriptedRunner{Lenient: true}, t.TempDir())
	e, ok := err.(*errs.Error)
	if !ok || e.Code != "E006" || e.Message != "no harness named nope" {
		t.Fatal(err)
	}
}

// Every flag an adapter puts in a session's launch, resume and attach commands is reserved, so a new one can't be
// forgotten.
func TestReservedArgsHoldEveryFlagOfASessionsCommands(t *testing.T) {
	testutil.Isolated(t)
	withFake(t)
	const uuid = "46457969-e64c-45cb-a2f5-9edf1f6d64d9"
	for name, id := range map[string]string{"claude-code": "46457969", "codex": uuid, "grok": uuid, "fake": "f0001"} {
		runner := &run.ScriptedRunner{Lenient: true}
		h, err := GetHarness(name, map[string]any{}, runner, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		account := model.Account{Harness: name, Name: "a", ConfigDir: "~/a"}
		spec := model.LaunchSpec{Account: account, Folder: t.TempDir(), Prompt: "p", Name: "x"}
		ref := model.SessionRef{Harness: name, Account: "a", ID: id, Extra: model.NewDict("session_id", uuid)}
		_, _ = h.Launch(spec)
		_, _ = h.(harness.Resumer).Resume(ref, spec)
		commands := [][]string{h.AttachArgv(ref)}
		for _, c := range runner.Calls {
			commands = append(commands, c.Argv)
		}
		if name != "fake" && len(commands) < 3 {
			t.Fatalf("%s: %v", name, commands)
		}
		for _, argv := range commands {
			for len(argv) > 0 && !slices.Contains([]string{"claude", "codex", "grok"}, argv[0]) {
				argv = argv[1:]
			}
			// The list of live sessions, which attach checks first, takes no args from the user.
			if slices.Equal(argv, []string{"claude", "agents", "--json"}) {
				continue
			}
			for _, arg := range argv {
				if strings.HasPrefix(arg, "-") && arg != "-" && ReservedArg(name, []string{arg}) != arg {
					t.Errorf("%s sets %s in %v, which isn't reserved", name, arg, argv)
				}
			}
		}
	}
}

func TestReservedArg(t *testing.T) {
	for _, c := range []struct {
		harness, want string
		args          []string
	}{
		{"claude-code", "--resume", []string{"--model", "opus", "--resume=x"}},
		{"claude-code", "-p", []string{"-p", "--resume"}},
		{"claude-code", "", []string{"--model", "opus", "--", "--resume"}},
		{"codex", "", []string{"--resume"}},
		{"fake", "", []string{"--resume"}},
		{"nope", "", []string{"--resume"}},
	} {
		if got := ReservedArg(c.harness, c.args); got != c.want {
			t.Errorf("%s %v: %q, want %q", c.harness, c.args, got, c.want)
		}
	}
}

func TestEventKindsAreTheOnesTheAdaptersRaise(t *testing.T) {
	testutil.Isolated(t)
	var raised []string
	for _, name := range HarnessNames() {
		h, err := GetHarness(name, map[string]any{}, &run.ScriptedRunner{Lenient: true}, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		probe, err := h.Probe(model.Account{Harness: name, Name: "a", ConfigDir: "~/a"})
		if err != nil {
			t.Fatal(err)
		}
		for kind := range probe.EventKinds {
			raised = append(raised, kind)
		}
	}
	slices.Sort(raised)
	if got := slices.Compact(raised); !slices.Equal(got, slices.Sorted(slices.Values(EventKinds))) {
		t.Errorf("the adapters raise %v, EventKinds is %v", got, EventKinds)
	}
}

// The supported harnesses page names every built-in harness, and each row's capabilities and each section's
// reserved flags match the adapter, so a new or changed harness can't leave the page behind.
func TestTheHarnessesPageMatchesTheAdapters(t *testing.T) {
	testutil.Isolated(t)
	data, err := os.ReadFile("../../../docs/pages/reference/harnesses.md")
	if err != nil {
		t.Fatal(err)
	}
	page := string(data)
	guide, err := os.ReadFile("../../../.github/CONTRIBUTING.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range HarnessNames() {
		// fake runs no agent: it's for tests, so the contributor guide covers it instead of the user docs.
		doc, where := page, "the harnesses page"
		if name == "fake" {
			doc, where = string(guide), "CONTRIBUTING.md"
		}
		if !strings.Contains(doc, "`"+name+"`") {
			t.Errorf("%s doesn't name %s", where, name)
		}
	}
	row := regexp.MustCompile("(?m)^\\| *([^|]+?) *\\| *`([a-z-]+)` *\\|[^|]*\\| *(✅|❌) *\\| *(✅|❌) *\\| *(✅|❌) *\\| *(✅|❌) *\\|$")
	flag := regexp.MustCompile("`(-[^`]+)`")
	rows := row.FindAllStringSubmatch(page, -1)
	if len(rows) < 3 {
		t.Fatalf("found %d harness rows on the harnesses page", len(rows))
	}
	for _, m := range rows {
		display, name := m[1], m[2]
		h, err := GetHarness(name, map[string]any{}, &run.ScriptedRunner{Lenient: true}, t.TempDir())
		if err != nil {
			t.Fatal(name, err)
		}
		caps := map[string]bool{"stop": true, "resume": true, "send": m[3] == "✅", "usage": m[4] == "✅", "status": m[5] == "✅"}
		for capability, can := range caps {
			if harness.Can(h, capability, nil) != can {
				t.Errorf("the harnesses page says %s %s: %v", name, capability, can)
			}
		}
		if _, keeps := h.(harness.ArgsKeeper); keeps == (m[6] == "✅") {
			t.Errorf("the harnesses page says %s takes new args on resume: %v", name, m[6] == "✅")
		}
		var flags []string
		for _, line := range strings.Split(page, "\n") {
			cells := strings.Split(strings.Trim(line, "| "), "|")
			if len(cells) < 2 || strings.TrimSpace(cells[0]) != display || row.MatchString(line) {
				continue
			}
			for _, f := range flag.FindAllStringSubmatch(cells[len(cells)-1], -1) {
				flags = append(flags, f[1])
			}
		}
		if got, want := slices.Sorted(slices.Values(flags)), slices.Sorted(slices.Values(reserved[name])); !slices.Equal(got, want) {
			t.Errorf("the harnesses page gives %s the flags %v; the adapter reserves %v", name, got, want)
		}
	}
}

// Every harness but fake names its command and default sign-in folder, so barn init can find it.
func TestEveryHarnessButFakeHasAProgram(t *testing.T) {
	var got, want []string
	for _, p := range Programs() {
		if p.Command == "" || !strings.HasPrefix(p.Home, "~/") {
			t.Errorf("%s: command %q, home %q", p.Harness, p.Command, p.Home)
		}
		got = append(got, p.Harness)
	}
	for _, name := range HarnessNames() {
		if name != "fake" {
			want = append(want, name)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("programs for %v, want %v", got, want)
	}
}
