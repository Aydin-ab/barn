package commands_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/render"
)

// barn recipe list prints every recipe there is with its description: your own, then each cookbook's. It marks
// your default recipes, and says why a recipe can't load.
func TestRecipeListPrintsEachRecipeWithItsDescription(t *testing.T) {
	b := tasksBarn(t, nil, "recipes = [\"mine\"]\n")
	own, books := b.Config.RecipesDir, b.Config.CookbooksDir
	write(t, filepath.Join(own, "mine", "recipe.toml"), "description = \"Sets up my day\"\n")
	write(t, filepath.Join(own, "odd", "recipe.toml"), "descriptin = \"a typo\"\n")
	write(t, filepath.Join(books, "alice", "recipes", "notify", "recipe.toml"), "description = \"Pings you when a task finishes\"\n")
	write(t, filepath.Join(books, "alice", "recipes", "plain", "recipe.toml"), "")
	code, out, errOut := barn(t, "recipe", "list")
	got := lines(out)
	if code != 0 || errOut != "" || len(got) != 4 {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	for i, want := range []string{
		"mine          Sets up my day (default)",
		"odd           can't load it: ",
		"alice/notify  Pings you when a task finishes",
		"alice/plain",
	} {
		if !strings.HasPrefix(got[i], want) || i != 1 && got[i] != want {
			t.Errorf("line %d: got %q, want %q", i, got[i], want)
		}
	}
	if !strings.Contains(got[1], "descriptin") {
		t.Errorf("odd's line doesn't say why: %q", got[1])
	}

	code, data := runJSON(t, "recipe", "list")
	recipes := data.Get("recipes").([]any)
	mine := recipes[0].(*model.Dict)
	if code != 0 || len(recipes) != 4 || mine.Get("name") != "mine" || mine.Get("description") != "Sets up my day" ||
		mine.Get("default") != true || mine.Get("error") != nil {
		t.Fatalf("%d %v", code, data)
	}
	if odd := recipes[1].(*model.Dict); odd.Get("default") != false || odd.Get("error") == nil {
		t.Errorf("odd: %v", odd)
	}

	if code, out, _ := barn(t, "recipe", "list", "alice"); code != 0 || out != "alice/notify  Pings you when a task finishes\nalice/plain\n" {
		t.Errorf("one cookbook: %d %q", code, out)
	}
	if code, _, errOut := barn(t, "recipe", "list", "alic"); code != 1 || !strings.Contains(errOut, "E018 cookbook alic: no such cookbook") {
		t.Errorf("no such cookbook: %d %q", code, errOut)
	}
}

func TestRecipeListSaysWhenThereAreNone(t *testing.T) {
	tasksBarn(t, nil, "")
	if code, out, errOut := barn(t, "recipe", "list"); code != 0 || out != "No recipes.\n" || errOut != "" {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
}

// barn recipe new makes a recipe in your recipes folder that Barn loads at once: a recipe.toml whose check_launch
// runs an executable check.sh, and a README with a title, Requirements and Usage.
func TestRecipeNewMakesARecipeThatLoads(t *testing.T) {
	b := tasksBarn(t, nil, "")
	code, out, errOut := barn(t, "recipe", "new", "tidy")
	dir := filepath.Join(b.Config.RecipesDir, "tidy")
	if code != 0 || out != "Created tidy in "+render.Tilde(dir)+".\n" || errOut != "" {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	info, err := os.Stat(filepath.Join(dir, "check.sh"))
	if err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Fatalf("check.sh isn't executable: %v %v", info, err)
	}
	readme, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# tidy\n", "\n## Requirements\n", "\n## Usage\n", `recipes = ["tidy"]`} {
		if !strings.Contains(string(readme), want) {
			t.Errorf("README.md lacks %q:\n%s", want, readme)
		}
	}
	if !strings.HasPrefix(string(readme), "# tidy\n") {
		t.Errorf("README.md doesn't start with its title:\n%s", readme)
	}
	if code, _, errOut := barn(t, "recipe", "show", "tidy"); code != 0 {
		t.Fatalf("recipe show: %d %q", code, errOut)
	}
	_, doctor, _ := barn(t, "doctor")
	for _, want := range []string{"ok   recipe tidy: ", "ok   recipe tidy step check_launch: "} {
		if !strings.Contains(doctor, "\n"+want) {
			t.Errorf("doctor lacks %q:\n%s", want, doctor)
		}
	}
}

// With --dir, barn recipe new makes the recipe in that folder. When the folder is a cookbook's recipes folder, the
// README names the recipe as that cookbook's.
func TestRecipeNewWithDirMakesItInACookbook(t *testing.T) {
	tasksBarn(t, nil, "")
	recipes := filepath.Join(t.TempDir(), "my-cookbook", "recipes")
	code, out, errOut := barn(t, "recipe", "new", "tidy", "--dir", recipes)
	dir := filepath.Join(recipes, "tidy")
	if code != 0 || out != "Created tidy in "+render.Tilde(dir)+".\n" || errOut != "" {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	readme, err := os.ReadFile(filepath.Join(dir, "README.md"))
	if err != nil || !strings.Contains(string(readme), `recipes = ["my-cookbook/tidy"]`) {
		t.Fatalf("%v:\n%s", err, readme)
	}
}

// barn recipe new refuses a name Barn can't use, and a recipe that's already there, without touching its files.
func TestRecipeNewRefusesABadNameOrOneThatExists(t *testing.T) {
	b := tasksBarn(t, nil, "")
	if code, _, errOut := barn(t, "recipe", "new", "My_Recipe"); code != 1 ||
		!strings.Contains(errOut, "E021 recipe My_Recipe: isn't a recipe name") {
		t.Fatalf("%d %q", code, errOut)
	}
	barn(t, "recipe", "new", "tidy")
	toml := filepath.Join(b.Config.RecipesDir, "tidy", "recipe.toml")
	write(t, toml, "description = \"mine now\"\n")
	if code, _, errOut := barn(t, "recipe", "new", "tidy"); code != 1 || !strings.Contains(errOut, "E021 recipe tidy: exists already") {
		t.Fatalf("%d %q", code, errOut)
	}
	if got, _ := os.ReadFile(toml); string(got) != "description = \"mine now\"\n" {
		t.Errorf("recipe.toml changed: %q", got)
	}
	if code, _, errOut := barn(t, "recipe", "new"); code != 2 || !strings.Contains(errOut, "required: name") {
		t.Errorf("no name: %d %q", code, errOut)
	}
	if code, _, errOut := barn(t, "recipe", "show", "tidy", "--dir", "x"); code != 2 ||
		!strings.Contains(errOut, "argument --dir: not allowed with action show") {
		t.Errorf("--dir with show: %d %q", code, errOut)
	}
}

// With --dir naming your own recipes folder, the recipe is yours, not a cookbook's named after the config's folder.
func TestRecipeNewInYourOwnRecipesFolderIsYours(t *testing.T) {
	path, _ := configFile(t)
	write(t, path, "")
	own := filepath.Join(filepath.Dir(path), "recipes")
	code, data := runJSON(t, "recipe", "new", "chore", "--dir", own)
	readme, _ := os.ReadFile(filepath.Join(own, "chore", "README.md"))
	if code != 0 || data.Get("name") != "chore" || !strings.Contains(string(readme), `recipes = ["chore"]`) {
		t.Errorf("%d name=%v\n%s", code, data.Get("name"), readme)
	}
}
