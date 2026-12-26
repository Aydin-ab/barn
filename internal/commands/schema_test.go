package commands_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/Aydin-ab/barn/internal/commands"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/testutil"
)

// barn config --schema and barn recipe schema print the schemas as they are, even when the config is bad or
// missing; --json gives each as an object.
func TestSchemasPrint(t *testing.T) {
	path, _ := configFile(t)
	write(t, path, "not toml")
	for _, c := range []struct {
		argv []string
		want string
	}{
		{[]string{"config", "--schema"}, config.Schema},
		{[]string{"recipe", "schema"}, config.RecipeSchema},
		{[]string{"config", "--schema", "--config", filepath.Join(t.TempDir(), "none.toml")}, config.Schema},
	} {
		if code, out, errOut := barn(t, c.argv...); code != 0 || out != c.want || errOut != "" {
			t.Errorf("%v: %d %q\n%s", c.argv, code, errOut, out)
		}
		want, err := model.LoadsDict(c.want)
		if err != nil {
			t.Fatal(err)
		}
		if code, data := runJSON(t, c.argv...); code != 0 || model.Dumps(data.Get("schema")) != model.Dumps(want) {
			t.Errorf("%v --json: %d %s", c.argv, code, model.Dumps(data))
		}
	}
}

func TestRecipeArguments(t *testing.T) {
	configFile(t)
	for want, argv := range map[string][]string{
		"the following arguments are required: name":        {"recipe", "show"},
		"argument name: not allowed with action schema":     {"recipe", "schema", "worktree"},
		"invalid choice: 'list' (choose from show, schema)": {"recipe", "list"},
	} {
		if code, out, errOut := barn(t, argv...); code != 2 || out != "" || !strings.Contains(errOut, want) {
			t.Errorf("%v: %d %q %q", argv, code, out, errOut)
		}
	}
}

// fits checks that text, a config, loads and that schema takes it.
func fits(t *testing.T, schema, text string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	write(t, path, text)
	loadConfig(t, path)
	check, err := testutil.Schema(schema)
	if err != nil {
		t.Fatal(err)
	}
	var values map[string]any
	if _, err := toml.Decode(text, &values); err != nil {
		t.Fatal(err)
	}
	if err := check(model.Dumps(dict(values))); err != nil {
		t.Errorf("%v\n%s", err, text)
	}
}

func dict(v any) any {
	switch v := v.(type) {
	case map[string]any:
		out := model.NewDict()
		for k, x := range v {
			out.Set(k, dict(x))
		}
		return out
	case []any:
		for i := range v {
			v[i] = dict(v[i])
		}
	}
	return v
}

var commented = regexp.MustCompile(`(?m)^# (\[|"|[a-z_]+ = )`)

// barn init writes both schemas next to the config, whose first line names the config's. The starter config, with
// its examples uncommented too, and what barn config prints from it fit the schema that init wrote.
func TestInitWritesTheSchemasAndPointsAtThem(t *testing.T) {
	path, _ := configFile(t)
	commands.SetWhich(t, func(string) string { return "/usr/local/bin/claude" })
	stale := filepath.Join(filepath.Dir(path), config.RecipeSchemaFile)
	write(t, stale, "old")
	if code, _, errOut := barn(t, "init"); code != 0 {
		t.Fatalf("%d %q", code, errOut)
	}
	starter, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	first, _, _ := strings.Cut(string(starter), "\n")
	name, ok := strings.CutPrefix(first, "#:schema ")
	if !ok {
		t.Fatalf("starts with %q", first)
	}
	schema, err := os.ReadFile(filepath.Join(filepath.Dir(path), name))
	if err != nil || string(schema) != config.Schema {
		t.Errorf("%s: %v\n%s", name, err, schema)
	}
	if recipe, err := os.ReadFile(stale); err != nil || string(recipe) != config.RecipeSchema {
		t.Errorf("recipe schema: %v\n%s", err, recipe)
	}
	fits(t, string(schema), string(starter))
	all := commented.ReplaceAllString(string(starter), "$1")
	all = strings.Replace(all, "claude-code:second", "claude-code:default", 1) // the example's second account isn't there
	if !strings.Contains(all, "\n[steps]\n") || !strings.Contains(all, "\n\"task.finished\"") {
		t.Fatalf("still commented:\n%s", all)
	}
	fits(t, string(schema), all)

	write(t, path, all+"\n[watch]\ninterval = \"30d\"\n[harness.codex]\nusage_interval = 900\nargs = [\"--x\"]\n")
	code, printed, errOut := barn(t, "config")
	if code != 0 {
		t.Fatalf("%d %q", code, errOut)
	}
	fits(t, string(schema), printed)
	if !strings.Contains(printed, "\nwatch.interval = \"2592000s\"\n") {
		t.Errorf("30d prints as:\n%s", printed)
	}
}

// barn doctor warns about each schema file next to the config that isn't the binary's, whether the config loads or
// not, and barn init refreshes them without touching the config.
func TestDoctorWarnsAboutAStaleSchemaAndInitRefreshesIt(t *testing.T) {
	path, _ := configFile(t)
	noClaude(t)
	if code, _, errOut := barn(t, "init"); code != 0 {
		t.Fatalf("%d %q", code, errOut)
	}
	dir := filepath.Dir(path)
	schema, recipe := filepath.Join(dir, config.SchemaFile), filepath.Join(dir, config.RecipeSchemaFile)
	warning := func(file string) string {
		return "barn: warning: schema file " + file + " isn't the one this Barn writes, so an editor may check by old rules; run barn init\n"
	}
	doctor := func(want string) {
		t.Helper()
		if _, _, errOut := barn(t, "doctor"); errOut != want {
			t.Errorf("doctor: %q\nwant %q", errOut, want)
		}
	}
	doctor("")
	write(t, schema, "{}")
	doctor(warning(schema))
	write(t, recipe, "{}")
	const mine = "recent_done = 9\n"
	for _, text := range []string{"recent_done = \"9\"\n", mine} {
		write(t, path, text)
		doctor(warning(schema) + warning(recipe))
	}

	if code, _, errOut := barn(t, "init"); code != 0 {
		t.Errorf("init: %d %q", code, errOut)
	}
	for file, want := range map[string]string{path: mine, schema: config.Schema, recipe: config.RecipeSchema} {
		if text, err := os.ReadFile(file); err != nil || string(text) != want {
			t.Errorf("%s: %v\n%s", file, err, text)
		}
	}
	doctor("")

	for _, file := range []string{schema, recipe} {
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
	}
	doctor("")
}
