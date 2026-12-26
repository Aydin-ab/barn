package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/testutil"
)

// view writes text as the view.toml of the view name under views/ in dir, and returns its folder.
func view(t *testing.T, dir, name, text string) string {
	t.Helper()
	folder := filepath.Join(dir, "views", name)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, ViewFile), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return folder
}

func TestLoadViewReadsItsFile(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	folder := view(t, dir, "focus", "description = \"What's next\"\n"+
		"shell = '\"$BARN_VIEW/focus.sh\" \"$BARN_INPUT_OWNER\"'\n"+
		"interval = \"10s\"\n\n[inputs]\nowner = { description = \"whose tasks\", default = \"me\" }\n")
	v, err := mustLoad(t, write(t, dir, "")).LoadView("focus", "--view")
	if err != nil {
		t.Fatal(err)
	}
	if v.Name != "focus" || v.Dir != folder || v.Description != "What's next" || v.Interval != 10 ||
		v.Shell != `"$BARN_VIEW/focus.sh" "$BARN_INPUT_OWNER"` {
		t.Errorf("%+v", v)
	}
	if !slices.Equal(v.Inputs, []RecipeInput{{"owner", "whose tasks", "me", "default"}}) {
		t.Errorf("%+v", v.Inputs)
	}
}

func TestAViewRedrawsEveryThirtySecondsUnlessItSaysOtherwise(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	view(t, dir, "plain", "shell = \"cat\"\n")
	view(t, dir, "slow", "shell = \"cat\"\ninterval = \"2m\"\n")
	cfg := mustLoad(t, write(t, dir, ""))
	for name, want := range map[string]float64{"plain": 30, "slow": 120} {
		if v, err := cfg.LoadView(name, "--view"); err != nil || v.Interval != want {
			t.Errorf("%s: %v %+v", name, err, v)
		}
	}
}

func TestViewsDir(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	for text, want := range map[string]string{
		"":                         filepath.Join(dir, "views"),
		"views_dir = \"dash\"\n":   filepath.Join(dir, "dash"),
		"views_dir = \"~/dash\"\n": filepath.Join(os.Getenv("HOME"), "dash"),
	} {
		if got := mustLoad(t, write(t, dir, text)).ViewsDir; got != want {
			t.Errorf("%q: %s, want %s", text, got, want)
		}
	}
}

func TestACookbooksViewsAreInItsViewsFolder(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	folder := view(t, filepath.Join(dir, "cookbooks", "team"), "board", "description = \"The team's board\"\nshell = \"cat\"\n")
	v, err := mustLoad(t, write(t, dir, "")).LoadView("team/board", "default_view")
	if err != nil || v.Name != "team/board" || v.Dir != folder || v.Description != "The team's board" {
		t.Fatalf("%v %+v", err, v)
	}
}

// Every folder in views_dir is a view, so doctor can say what's wrong with one; a cookbook's views are the
// folders in its views/ that hold a view.toml.
func TestFoundViews(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	view(t, dir, "zeta", "shell = \"cat\"\n")
	view(t, dir, "alpha", "shell = \"cat\"\n")
	book := filepath.Join(dir, "cookbooks", "team")
	view(t, book, "board", "shell = \"cat\"\n")
	for _, folder := range []string{filepath.Join(dir, "views", "draft"), filepath.Join(book, "views", "empty"), filepath.Join(book, "recipes", "quick")} {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cfg := mustLoad(t, write(t, dir, ""))
	if got := cfg.FoundViews(); !slices.Equal(got, []string{"alpha", "draft", "zeta", "team/board"}) {
		t.Errorf("%q", got)
	}
	if got := cfg.CookbookViews("team"); !slices.Equal(got, []string{"board"}) {
		t.Errorf("%q", got)
	}
}

func TestAnUnknownViewSaysWhereItsNameCameFrom(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	view(t, dir, "focus", "shell = \"cat\"\n")
	if err := os.MkdirAll(filepath.Join(dir, "views", "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := mustLoad(t, write(t, dir, ""))
	for _, c := range []struct{ name, from, want string }{
		{"fcus", "--view", `unknown view "fcus" (did you mean "focus"?) in --view: no folder ` + filepath.Join(dir, "views", "fcus")},
		{"team/board", "default_view", `unknown view "team/board" in default_view: no folder ` + filepath.Join(dir, "cookbooks", "team", "views", "board")},
		{"Focus!", "default_view", `"Focus!" isn't a view name (lowercase letters, digits and -), in default_view`},
		{"empty", "--view", "view empty has no view.toml"},
	} {
		_, err := cfg.LoadView(c.name, c.from)
		if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, c.want) {
			t.Errorf("%s: %s %q", c.name, e.Code, e.Message)
		}
	}
}

func TestBadViewFiles(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	for text, want := range map[string]string{
		"":                                       "view v: shell must be the command that prints the view",
		"shell = 1\n":                            "view v: shell must be the command that prints the view",
		"shell = \"\"\n":                         "view v: shell must be the command that prints the view",
		"shell = \"cat\"\nshel = 1\n":            `view v: unknown key "shel" (did you mean "shell"?); a view has description, shell, interval and inputs`,
		"shell = \"cat\"\ndescription = 1\n":     "view v: description must be a string",
		"shell = \"cat\"\ninterval = \"soon\"\n": `view v: interval: not a duration: "soon"`,
		"shell = \"cat\"\ninterval = 0\n":        "view v: interval: not a duration",
		"shell = \"cat\"\n[inputs]\nowner = 1\n": `view v: inputs.owner must be { description = "…" }, with an optional default`,
		"shell = 'echo \"$BARN_INPUT_OWNR\"'\n[inputs]\nowner = { description = \"x\" }\n": `view v uses $BARN_INPUT_OWNR, which it doesn't declare under [inputs] (did you mean "$BARN_INPUT_OWNER"?)`,
		"shell = [\n": "bad TOML",
	} {
		view(t, dir, "v", text)
		_, err := mustLoad(t, write(t, dir, "")).LoadView("v", "--view")
		if e := code(t, err); e.Code != "E005" || !strings.Contains(e.Message, want) {
			t.Errorf("%q: %s %q, want %q", text, e.Code, e.Message, want)
		}
	}
}

func TestAViewsInputsComeFromTheConfig(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	view(t, dir, "focus", "shell = 'echo \"$BARN_INPUT_OWNER\" \"$BARN_INPUT_TEAM\"'\n[inputs]\n"+
		"owner = { description = \"whose tasks\" }\nteam = { description = \"which team\", default = \"core\" }\n")
	cfg := mustLoad(t, write(t, dir, "[view.focus]\nowner = \"sam\"\n"))
	v, err := cfg.LoadView("focus", "--view")
	if err != nil {
		t.Fatal(err)
	}
	want := []RecipeInput{{"owner", "whose tasks", "sam", "yours"}, {"team", "which team", "core", "default"}}
	if !slices.Equal(v.Inputs, want) || cfg.MissingViewInput(v) != nil {
		t.Errorf("%+v %v", v.Inputs, cfg.MissingViewInput(v))
	}
	cfg = mustLoad(t, write(t, dir, ""))
	v, err = cfg.LoadView("focus", "--view")
	if err != nil {
		t.Fatal(err)
	}
	e := code(t, cfg.MissingViewInput(v))
	if !strings.Contains(e.Message, `view focus needs input "owner" (whose tasks): add  owner = "…"  under [view."focus"] in your config`) {
		t.Errorf("%q", e.Message)
	}
	cfg = mustLoad(t, write(t, dir, "[view.focus]\nownr = \"sam\"\n"))
	_, err = cfg.LoadView("focus", "--view")
	if e := code(t, err); !strings.Contains(e.Message, `[view."focus"] sets "ownr" (did you mean "owner"?), which view focus doesn't declare in [inputs]; its inputs are owner, team`) {
		t.Errorf("%q", e.Message)
	}
}

func TestDefaultView(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	for text, want := range map[string]string{"": "", "default_view = \"focus\"\n": "focus", "default_view = \"team/board\"\n": "team/board"} {
		if got := mustLoad(t, write(t, dir, text)).DefaultView; got != want {
			t.Errorf("%q: %q", text, got)
		}
	}
	for text, want := range map[string]string{
		"default_view = 3\n":         `default_view must be a view name, such as "focus"`,
		"default_view = \"Focus\"\n": `default_view: "Focus" isn't a view name (lowercase letters, digits and -)`,
		"views_dir = 3\n":            "views_dir must be a folder path",
		"view = \"focus\"\n":         `view must be a table of view inputs, such as [view."focus"]; default_view picks the view barn shows`,
		"view = { focus = 1 }\n":     `view.focus must be a table of input = "value"`,
		"[view.focus]\nowner = 1\n":  "view.focus.owner must be a string",
	} {
		_, err := LoadConfig(write(t, dir, text), nil)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", text, err, want)
		}
	}
}
