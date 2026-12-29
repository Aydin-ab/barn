package commands_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/testutil"
)

// cleanCookbook is a cookbook folder named name with the recipe tidy, whose check_launch runs its check.sh, and
// the view focus, each with a README and a description.
func cleanCookbook(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	write(t, filepath.Join(dir, "recipes", "tidy", "recipe.toml"),
		"description = \"Tidies up\"\n[steps]\ncheck_launch = { shell = '\"$BARN_RECIPE/check.sh\"' }\n")
	script(t, filepath.Join(dir, "recipes", "tidy", "check.sh"))
	write(t, filepath.Join(dir, "recipes", "tidy", "README.md"), "# tidy\n")
	write(t, filepath.Join(dir, "views", "focus", "view.toml"), "description = \"Shows one task\"\nshell = '\"$BARN_VIEW/focus.sh\"'\n")
	script(t, filepath.Join(dir, "views", "focus", "focus.sh"))
	write(t, filepath.Join(dir, "views", "focus", "README.md"), "# focus\n")
	return dir
}

// barn cookbook check loads each recipe and view of a cookbook folder as a new user's Barn would, without
// installing it. It passes a clean cookbook, and fails one whose handler names a program that isn't there.
func TestCookbookCheckChecksEachRecipeAndView(t *testing.T) {
	b := tasksBarn(t, nil, "")
	dir := cleanCookbook(t, "mine")
	code, out, errOut := barn(t, "cookbook", "check", dir)
	if code != 0 || errOut != "" {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	for _, want := range []string{
		"ok   recipe mine/tidy: " + filepath.Join(dir, "recipes", "tidy", "recipe.toml") + "\n",
		"ok   recipe mine/tidy step check_launch: ",
		"ok   view mine/focus: " + filepath.Join(dir, "views", "focus", "view.toml") + "\n",
		"ok   view mine/focus shell: ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("lacks %q:\n%s", want, out)
		}
	}
	if exists(filepath.Join(b.Config.CookbooksDir, "mine")) {
		t.Error("check installed the cookbook")
	}

	write(t, filepath.Join(dir, "recipes", "broken", "recipe.toml"),
		"description = \"Breaks\"\n[steps]\ncheck_launch = { shell = '\"$BARN_RECIPE/nope.sh\"' }\n")
	write(t, filepath.Join(dir, "recipes", "broken", "README.md"), "# broken\n")
	code, out, _ = barn(t, "cookbook", "check", dir)
	if code != 1 || !strings.Contains(out, "\nfail recipe mine/broken step check_launch: ") {
		t.Fatalf("%d %q", code, out)
	}
}

// barn cookbook check checks the folder it's given, not an installed cookbook of the same name. It also ignores
// your config's inputs, so a required input left unset is fine, as for a new user.
func TestCookbookCheckIgnoresAnInstalledCopyAndYourInputs(t *testing.T) {
	b := tasksBarn(t, nil, "[recipe.\"mine/tidy\"]\nto = \"from your config\"\n")
	write(t, filepath.Join(b.Config.CookbooksDir, "mine", "recipes", "tidy", "recipe.toml"), "not toml [[[\n")
	dir := cleanCookbook(t, "mine")
	write(t, filepath.Join(dir, "recipes", "tidy", "recipe.toml"),
		"description = \"Tidies up\"\n[inputs]\nto = { description = \"where to\" }\n[steps]\ncheck_launch = { shell = '\"$BARN_RECIPE/check.sh\" \"$BARN_INPUT_TO\"' }\n")
	code, out, _ := barn(t, "cookbook", "check", dir)
	if code != 0 || strings.Contains(out, b.Config.CookbooksDir) || !strings.Contains(out, "ok   recipe mine/tidy: "+dir) {
		t.Fatalf("%d %q", code, out)
	}
}

// barn cookbook check warns about a recipe or view with no README or no description, which its users need, and
// still passes.
func TestCookbookCheckWarnsAboutAMissingReadmeOrDescription(t *testing.T) {
	tasksBarn(t, nil, "")
	dir := cleanCookbook(t, "mine")
	write(t, filepath.Join(dir, "recipes", "bare", "recipe.toml"), "")
	code, _, errOut := barn(t, "cookbook", "check", dir)
	for _, want := range []string{
		"barn: warning: recipe mine/bare has no README.md, which says what it does and needs\n",
		"barn: warning: recipe mine/bare has no description, which barn recipe list shows\n",
	} {
		if !strings.Contains(errOut, want) {
			t.Errorf("lacks %q:\n%s", want, errOut)
		}
	}
	if code != 0 {
		t.Errorf("exit %d", code)
	}
}

// Without a folder, barn cookbook check checks the current one, named after it. A name after the folder replaces
// that name.
func TestCookbookCheckDefaultsToTheCurrentFolder(t *testing.T) {
	tasksBarn(t, nil, "")
	dir := cleanCookbook(t, "mine")
	t.Chdir(dir)
	if code, out, _ := barn(t, "cookbook", "check"); code != 0 || !strings.Contains(out, "ok   recipe mine/tidy: ") {
		t.Fatalf("%d %q", code, out)
	}
	if code, out, _ := barn(t, "cookbook", "check", ".", "team"); code != 0 || !strings.Contains(out, "ok   recipe team/tidy: ") {
		t.Fatalf("%d %q", code, out)
	}
}

// barn cookbook check refuses a folder that isn't there, one with no recipes or views folder, and a folder whose
// name can't name a cookbook unless a name is given.
func TestCookbookCheckRefusesAFolderThatIsntACookbook(t *testing.T) {
	tasksBarn(t, nil, "")
	empty := filepath.Join(t.TempDir(), "empty")
	write(t, filepath.Join(empty, "README.md"), "# empty\n")
	odd := cleanCookbook(t, "My_Book")
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{filepath.Join(empty, "nope")}, "E018 cookbook nope: no folder " + filepath.Join(empty, "nope")},
		{[]string{empty}, "E018 cookbook empty: has no recipes or views folder"},
		{[]string{odd}, "E018 cookbook My_Book: isn't a cookbook name"},
	} {
		if code, _, errOut := barn(t, append([]string{"cookbook", "check"}, c.args...)...); code != 1 || !strings.Contains(errOut, c.want) {
			t.Errorf("%v: %d %q", c.args, code, errOut)
		}
	}
	if code, out, _ := barn(t, "cookbook", "check", odd, "my-book"); code != 0 || !strings.Contains(out, "ok   recipe my-book/tidy: ") {
		t.Errorf("with a name: %d %q", code, out)
	}
}

// barn cookbook check finds your installed cookbooks, so an include of one resolves, and when it's done it removes
// only its links to them: the cookbook folder and each installed cookbook keep their files. A failed include names
// the recipe, not your config.
func TestCookbookCheckFindsYourCookbooksAndLeavesThemAlone(t *testing.T) {
	b := tasksBarn(t, nil, "")
	alice := filepath.Join(b.Config.CookbooksDir, "alice", "recipes", "fmt", "recipe.toml")
	write(t, alice, "description = \"Formats\"\n")
	dir := cleanCookbook(t, "mine")
	toml := filepath.Join(dir, "recipes", "tidy", "recipe.toml")
	write(t, toml, "description = \"Tidies up\"\nincludes = [\"alice/fmt\"]\n[steps]\ncheck_launch = { shell = '\"$BARN_RECIPE/check.sh\"' }\n")
	code, out, _ := barn(t, "cookbook", "check", dir)
	if code != 0 || !strings.Contains(out, "ok   recipe mine/tidy includes: alice/fmt\n") {
		t.Fatalf("%d %q", code, out)
	}
	for _, kept := range []string{alice, filepath.Join(dir, "recipes", "tidy", "check.sh"), filepath.Join(dir, "views", "focus", "view.toml")} {
		if !exists(kept) {
			t.Errorf("%s is gone", kept)
		}
	}
	write(t, toml, "description = \"Tidies up\"\nincludes = [\"alice/nope\"]\n")
	code, out, _ = barn(t, "cookbook", "check", dir)
	if code != 1 || !strings.Contains(out, "fail recipe mine/tidy includes: ") || strings.Contains(out, b.Config.Path) {
		t.Errorf("%d %q", code, out)
	}
}

// barn cookbook check fails a recipe or view whose folder name Barn can't use, since Barn would skip it. A folder with
// no recipe.toml or view.toml isn't a recipe or view, so it's left alone.
func TestCookbookCheckFailsARecipeBarnWouldSkip(t *testing.T) {
	tasksBarn(t, nil, "")
	dir := cleanCookbook(t, "mine")
	write(t, filepath.Join(dir, "recipes", "My_Recipe", "recipe.toml"), "description = \"Odd\"\n")
	write(t, filepath.Join(dir, "views", "Big View", "view.toml"), "description = \"Odd\"\nshell = \"true\"\n")
	write(t, filepath.Join(dir, "recipes", "shared", "lib.sh"), "")
	code, out, _ := barn(t, "cookbook", "check", dir)
	for _, want := range []string{
		"\nfail recipe mine/My_Recipe: isn't a recipe name (lowercase letters, digits and -), so it's skipped\n",
		"\nfail view mine/Big View: isn't a view name (lowercase letters, digits and -), so it's skipped\n",
	} {
		if !strings.Contains("\n"+out, want) {
			t.Errorf("lacks %q:\n%s", want, out)
		}
	}
	if code != 1 || strings.Contains(out, "shared") {
		t.Errorf("%d %q", code, out)
	}
}

// barn cookbook check finds your installed cookbooks with a relative config path too.
func TestCookbookCheckWorksWithARelativeConfig(t *testing.T) {
	testutil.Isolated(t)
	dir := t.TempDir()
	write(t, filepath.Join(dir, "config.toml"), "")
	write(t, filepath.Join(dir, "cookbooks", "alice", "recipes", "fmt", "recipe.toml"), "description = \"Formats\"\n")
	book := cleanCookbook(t, "mine")
	write(t, filepath.Join(book, "recipes", "tidy", "recipe.toml"),
		"description = \"Tidies up\"\nincludes = [\"alice/fmt\"]\n[steps]\ncheck_launch = { shell = '\"$BARN_RECIPE/check.sh\"' }\n")
	t.Chdir(dir)
	code, out, _ := barn(t, "--config", "config.toml", "cookbook", "check", book)
	if code != 0 || !strings.Contains(out, "ok   recipe mine/tidy includes: alice/fmt\n") {
		t.Errorf("%d\n%s", code, out)
	}
}

// A failure in an installed cookbook names its real file, even when that cookbook's name starts with the checked one's.
func TestCookbookCheckNamesTheRightFileInAnInstalledCookbook(t *testing.T) {
	b := tasksBarn(t, nil, "")
	lint := filepath.Join(b.Config.CookbooksDir, "mine-tools", "recipes", "lint", "recipe.toml")
	write(t, lint, "not toml [[[\n")
	dir := cleanCookbook(t, "mine")
	write(t, filepath.Join(dir, "recipes", "tidy", "recipe.toml"), "description = \"Tidies up\"\nincludes = [\"mine-tools/lint\"]\n")
	code, out, _ := barn(t, "cookbook", "check", dir)
	if code != 1 || !strings.Contains(out, lint) {
		t.Errorf("%d, want %s in:\n%s", code, lint, out)
	}
}

// A view whose program comes from a required input passes with the input unset, as a recipe's step does.
func TestCookbookCheckPassesAViewProgramFromAnUnsetInput(t *testing.T) {
	tasksBarn(t, nil, "")
	dir := cleanCookbook(t, "mine")
	write(t, filepath.Join(dir, "views", "focus", "view.toml"),
		"description = \"Shows one task\"\nshell = '\"$BARN_INPUT_RENDERER\" --board'\n[inputs]\nrenderer = { description = \"what draws it\" }\n")
	if code, out, _ := barn(t, "cookbook", "check", dir); code != 0 || !strings.Contains(out, "ok   view mine/focus shell: $BARN_INPUT_RENDERER is set when it runs, not checked\n") {
		t.Errorf("%d\n%s", code, out)
	}
}
