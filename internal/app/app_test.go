package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/harness/fake"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

func TestLoadBuildsEveryPart(t *testing.T) {
	home := testutil.Isolated(t)
	path := filepath.Join(home, "config.toml")
	text := "tasks_dir = \"" + filepath.Join(home, "T") + "\"\n[accounts.fake]\nwork = \"" + filepath.Join(home, "w") + "\"\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	runner := &run.ScriptedRunner{}
	b, err := Load(path, runner)
	if err != nil {
		t.Fatal(err)
	}
	if b.Store.Root != filepath.Join(home, "T") || b.Log.Path != filepath.Join(b.Config.StateDir, "events.jsonl") {
		t.Fatalf("%s %s", b.Store.Root, b.Log.Path)
	}
	if b.Runner != runner || b.Hooks == nil || b.Hooks.Config != b.Config {
		t.Fatal("parts not wired")
	}
	h, err := b.Harness("fake")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := h.(*fake.FakeHarness).Folder(), filepath.Join(home, ".cache", "barn", "harness", "fake"); got != want {
		t.Fatalf("the adapter's folder is %s, want %s", got, want)
	}
	a, err := b.Account("fake:work")
	if err != nil || a.ConfigDir != filepath.Join(home, "w") {
		t.Fatal(a, err)
	}
	if _, ok := FromConfig(b.Config, nil).Runner.(run.SubprocessRunner); !ok {
		t.Fatal("a nil runner should be a SubprocessRunner")
	}
}

func TestHarnessIsBuiltOnceAndUnknownIsE006(t *testing.T) {
	home := testutil.Isolated(t)
	path := filepath.Join(home, "config.toml")
	if err := os.WriteFile(path, []byte("tasks_dir = \""+filepath.Join(home, "T")+"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := Load(path, &run.ScriptedRunner{})
	if err != nil {
		t.Fatal(err)
	}
	h1, err := b.Harness("fake")
	if err != nil {
		t.Fatal(err)
	}
	h2, _ := b.Harness("fake")
	if h1 != h2 {
		t.Fatal("harness built twice")
	}
	_, err = b.Harness("nope")
	if e, ok := err.(*errs.Error); !ok || e.Code != "E006" {
		t.Fatal(err)
	}
}

func TestPicksAndDropsApplyInCommandOrder(t *testing.T) {
	for _, c := range []struct {
		name                          string
		kept, keptDrops, picks, drops []string
		wantPicks, wantDrops          string
	}{
		{"a later drop removes a pick", []string{"quick"}, nil, nil, []string{"quick"}, "", "quick"},
		{"a later pick removes a drop", nil, []string{"base"}, []string{"base"}, nil, "base", ""},
		{"pick and drop in one command keeps the pick", []string{"a"}, nil, []string{"x"}, []string{"x"}, "a x", ""},
		{"a remembered pick and drop keeps the pick", []string{"x"}, []string{"x", "y"}, nil, nil, "x", "y"},
		{"others are kept in order", []string{"a", "b"}, []string{"c"}, []string{"d"}, []string{"a", "e"}, "b d", "c a e"},
	} {
		b := &Barn{RecipePicks: c.picks, RecipeDrops: c.drops}
		picks, drops := b.ordered(model.TaskState{Recipes: c.kept, NoRecipes: c.keptDrops})
		if strings.Join(picks, " ") != c.wantPicks || strings.Join(drops, " ") != c.wantDrops {
			t.Errorf("%s: %v %v", c.name, picks, drops)
		}
	}
}

// Barn's store takes each session's sign-in folder from the folders the config lists for its harness.
func TestTheStoreTakesSignInFoldersFromConfig(t *testing.T) {
	home := testutil.Isolated(t)
	path := filepath.Join(home, "config.toml")
	text := "tasks_dir = \"" + filepath.Join(home, "T") + "\"\n[accounts.fake]\nwork = \"" + filepath.Join(home, "w") + "\"\nsecond = \"" + filepath.Join(home, "s") + "\"\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := Load(path, &run.ScriptedRunner{})
	if err != nil {
		t.Fatal(err)
	}
	if b.Store.SignIn == nil {
		t.Fatal("no SignIn")
	}
	if got := b.Store.SignIn("fake"); len(got) != 2 || got["work"] != filepath.Join(home, "w") || got["second"] != filepath.Join(home, "s") {
		t.Errorf("fake: %q", got)
	}
	if got := b.Store.SignIn("codex"); len(got) != 0 {
		t.Errorf("codex: %q", got)
	}
}
