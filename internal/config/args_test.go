package config

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/testutil"
)

func TestHarnessArgsLoad(t *testing.T) {
	testutil.Isolated(t)
	cfg := mustLoad(t, write(t, t.TempDir(), "[harness.fake]\nargs = [\"--model\", \"$HOME\"]\n[harness.codex]\nusage = \"off\"\n"))
	if got := cfg.HarnessArgs("fake"); !reflect.DeepEqual(got, []string{"--model", "$HOME"}) {
		t.Error(got)
	}
	if got := cfg.HarnessArgs("codex"); got != nil {
		t.Error(got)
	}
	if got := cfg.HarnessArgs("grok"); got != nil {
		t.Error(got)
	}
}

// options under [harness.<h>] was renamed to args, and the options step is gone: both are E005 with what to
// write, in the config and in a recipe. A bad args is E005 too.
func TestOptionsRenameAndRemovalAreE005(t *testing.T) {
	testutil.Isolated(t)
	for text, want := range map[string]string{
		"[harness.fake]\noptions = [\"--x\"]\n":                 "harness.fake.options was renamed: write args",
		"[harness.claude-code]\noptions = []\n":                 "harness.claude-code.options was renamed: write args",
		"[steps]\noptions = \"opts\"\n":                         "steps.options was removed: put the arguments in args under [harness.<h>]",
		"[steps]\noptions = false\n":                            "steps.options was removed: put the arguments in args under [harness.<h>]",
		"[harness.fake]\nargs = \"--x\"\n":                      "harness.fake.args must be a list of strings",
		"[harness.fake]\nargs = [\"--x\", 1]\n":                 "harness.fake.args must be a list of strings",
		"[steps]\nintake = { shell = \"x\", args = [\"a\"] }\n": "bad handler",
	} {
		path := write(t, t.TempDir(), text)
		_, err := LoadConfig(path, nil)
		if err == nil {
			t.Errorf("%q loaded", text)
			continue
		}
		if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, want) || !strings.Contains(e.Message, path) {
			t.Errorf("%q: %s %s", text, e.Code, e.Message)
		}
	}
	for text, want := range map[string]string{
		"[steps]\noptions = \"opts\"\n":            "recipe r: steps.options was removed: put the arguments in args under [harness.<h>]",
		"[harness.fake]\noptions = [\"--x\"]\n":    "recipe r: harness.fake.options was renamed: write args",
		"[harness.fake]\nusage = \"off\"\n":        "recipe r: harness.fake.usage: a recipe's [harness.fake] takes only args",
		"[harness.fake]\nargs = []\ndir = \"x\"\n": "recipe r: harness.fake.dir: a recipe's [harness.fake] takes only args",
		"[harness.nope]\nargs = []\n":              "recipe r: unknown harness \"nope\" in [harness.nope]",
		"harness = 1\n":                            "recipe r: harness must be a table",
		"[harness]\nfake = 1\n":                    "recipe r: harness.fake must be a table",
		"[harness.fake]\nargs = [true]\n":          "recipe r: harness.fake.args must be a list of strings",
	} {
		dir := t.TempDir()
		recipe(t, dir, "r", text)
		cfg := mustLoad(t, write(t, dir, ""))
		_, err := cfg.LoadRecipe("r", "--recipe")
		if err == nil {
			t.Errorf("recipe %q loaded", text)
			continue
		}
		if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, want) ||
			!strings.Contains(e.Message, filepath.Join(dir, "recipes", "r", RecipeFile)) {
			t.Errorf("recipe %q: %s %s", text, e.Code, e.Message)
		}
	}
}

func TestRecipeHarnessArgsLoad(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	recipe(t, dir, "r", "[harness.fake]\nargs = [\"--a\", \"$BARN_TASK\"]\n[harness.codex]\nargs = []\n[harness.grok]\n")
	cfg := mustLoad(t, write(t, dir, ""))
	r, err := cfg.LoadRecipe("r", "--recipe")
	if err != nil {
		t.Fatal(err)
	}
	want := model.NewDict("fake", []string{"--a", "$BARN_TASK"}, "codex", []string{}, "grok", []string{})
	if !reflect.DeepEqual(r.Args, want) {
		t.Errorf("%#v", r.Args.Items())
	}
}

// A prompt handler takes args, a list of strings; on any other handler form, or not a list of strings,
// args is a bad handler.
func TestPromptHandlerArgs(t *testing.T) {
	testutil.Isolated(t)
	spec, err := ParseHandler(handlerValue(t, `h = { prompt = "p", account = "fake:a", args = ["--model", "haiku"] }`))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(spec, HandlerSpec{Kind: "prompt", Value: "p", On: "fake:a", Args: []string{"--model", "haiku"}}) {
		t.Errorf("%#v", spec)
	}
	for _, text := range []string{
		`h = { prompt = "p", args = "--x" }`,
		`h = { prompt = "p", args = [1] }`,
		`h = { shell = "x", args = ["--x"] }`,
		`h = { switch_to = "fake:a", args = ["--x"] }`,
		`h = { args = ["--x"] }`,
	} {
		_, err := ParseHandler(handlerValue(t, text))
		if err == nil {
			t.Errorf("%s parsed", text)
		} else if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, "bad handler") {
			t.Errorf("%s: %s %s", text, e.Code, e.Message)
		}
	}

	dir := t.TempDir()
	recipe(t, dir, "r", "[events]\n\"task.finished\" = { prompt = \"wrap up\", args = [\"--x\"] }\n")
	cfg := mustLoad(t, write(t, dir, ""))
	r, err := cfg.LoadRecipe("r", "--recipe")
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Events.Get("task.finished").([]HandlerSpec)[0].Args; !reflect.DeepEqual(got, []string{"--x"}) {
		t.Error(got)
	}
}

func handlerValue(t *testing.T, text string) any {
	t.Helper()
	d, err := decodeTOML(text)
	if err != nil {
		t.Fatal(err)
	}
	return d.Get("h")
}
