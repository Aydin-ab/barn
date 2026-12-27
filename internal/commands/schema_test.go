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

func TestRecipeArguments(t *testing.T) {
	configFile(t)
	for want, argv := range map[string][]string{
		"the following arguments are required: name":  {"recipe", "show"},
		"invalid choice: 'list' (choose from show)":   {"recipe", "list"},
		"invalid choice: 'schema' (choose from show)": {"recipe", "schema"},
		"unrecognized arguments: --schema":            {"config", "--schema"},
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

// barn init writes no schema file: the config's first line names the newest release's schema. The starter config,
// with its examples uncommented too, and what barn config prints from it fit that schema.
func TestInitPointsAtTheReleasedSchema(t *testing.T) {
	path, _ := configFile(t)
	commands.SetWhich(t, func(string) string { return "/usr/local/bin/claude" })
	if code, _, errOut := barn(t, "init"); code != 0 {
		t.Fatalf("%d %q", code, errOut)
	}
	starter, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if first, _, _ := strings.Cut(string(starter), "\n"); first != "#:schema "+config.SchemaURL {
		t.Fatalf("starts with %q", first)
	}
	if got := entries(t, filepath.Dir(path)); len(got) != 1 || got[0] != "config.toml" {
		t.Errorf("wrote %v", got)
	}
	schema := []byte(config.Schema)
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
