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

// A bad args, or a harness key a recipe can't set, is E005, in the config and in a recipe.
func TestBadHarnessSettingsAreE005(t *testing.T) {
	testutil.Isolated(t)
	for text, want := range map[string]string{
		"[harness.fake]\nargs = \"--x\"\n":                            "harness.fake.args must be a list of strings",
		"[harness.fake]\nargs = [\"--x\", 1]\n":                       "harness.fake.args must be a list of strings",
		"[steps]\nsetup_folder = { shell = \"x\", args = [\"a\"] }\n": "bad handler",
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

// A sent message takes args, a list of strings. Any other args, or args on any other handler form, make a bad handler.
func TestAgentArgs(t *testing.T) {
	testutil.Isolated(t)
	spec, err := ParseHandler(handlerValue(t, `h = { text = "p", account = "fake:a", args = ["--model", "haiku"], session = "new" }`))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(spec, HandlerSpec{Kind: "text", Value: "p", On: "fake:a", Args: []string{"--model", "haiku"}, Session: "new"}) {
		t.Errorf("%#v", spec)
	}
	for _, text := range []string{
		`h = { text = "p", args = "--x", session = "new" }`,
		`h = { text = "p", args = [1], session = "new" }`,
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
	recipe(t, dir, "r", "[events]\n\"task.finished\" = { text = \"wrap up\", args = [\"--x\"], session = \"new\" }\n")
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

// options is a key and a step Barn doesn't know, in the config and in a recipe.
func TestOptionsIsUnknown(t *testing.T) {
	testutil.Isolated(t)
	for text, want := range map[string]string{
		"[harness.fake]\noptions = [\"--x\"]\n": `unknown key "options" in [harness.fake]`,
		"[steps]\noptions = false\n":            `unknown step "options"`,
	} {
		if _, err := LoadConfig(write(t, t.TempDir(), text), nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", text, err)
		}
	}
	for text, want := range map[string]string{
		"[harness.fake]\noptions = [\"--x\"]\n": "recipe r: harness.fake.options: a recipe's [harness.fake] takes only args",
		"[steps]\noptions = false\n":            `recipe r: unknown step "options"`,
	} {
		dir := t.TempDir()
		recipe(t, dir, "r", text)
		if _, err := mustLoad(t, write(t, dir, "")).LoadRecipe("r", "--recipe"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("recipe %q: %v", text, err)
		}
	}
}
