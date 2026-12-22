package registry

import (
	"path/filepath"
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
	if !slices.Equal(names, []string{"claude-code", "codex", "fake", "grok"}) {
		t.Fatal(names)
	}
}

func TestGetHarnessBuildsTheAdapterInItsStateFolder(t *testing.T) {
	testutil.Isolated(t)
	state := t.TempDir()
	h, err := GetHarness("fake", map[string]any{}, &run.ScriptedRunner{}, state)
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
	h, err = GetHarness("claude-code", map[string]any{}, &run.ScriptedRunner{}, state)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := h.(*claudecode.ClaudeCode); !ok {
		t.Fatalf("%T", h)
	}
	h, err = GetHarness("codex", map[string]any{}, &run.ScriptedRunner{}, state)
	if err != nil {
		t.Fatal(err)
	}
	if c, ok := h.(*codex.Codex); !ok || c.StateDir != filepath.Join(state, "harness", "codex") {
		t.Fatalf("%T", h)
	}
	h, err = GetHarness("grok", map[string]any{}, &run.ScriptedRunner{}, state)
	if err != nil {
		t.Fatal(err)
	}
	if g, ok := h.(*grok.Grok); !ok || g.StateDir != filepath.Join(state, "harness", "grok") {
		t.Fatalf("%T", h)
	}
}

func TestUnknownHarnessIsE006(t *testing.T) {
	_, err := GetHarness("nope", nil, &run.ScriptedRunner{}, t.TempDir())
	e, ok := err.(*errs.Error)
	if !ok || e.Code != "E006" || e.Message != "no harness named nope" {
		t.Fatal(err)
	}
}

// Every flag an adapter puts in a session's launch, resume and attach commands is reserved, so a new one can't be
// forgotten.
func TestReservedArgsHoldEveryFlagOfASessionsCommands(t *testing.T) {
	testutil.Isolated(t)
	const uuid = "46457969-e64c-45cb-a2f5-9edf1f6d64d9"
	for name, id := range map[string]string{"claude-code": "46457969", "codex": uuid, "grok": uuid, "fake": "f0001"} {
		runner := &run.ScriptedRunner{}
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
		h, err := GetHarness(name, map[string]any{}, &run.ScriptedRunner{}, t.TempDir())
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
