package config

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/harness/registry"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/testutil"
)

func compiled(schema string) func(string) error {
	check, err := testutil.Schema(schema)
	if err != nil {
		panic(err)
	}
	return check
}

var (
	configSchema = compiled(Schema)
	recipeSchema = compiled(RecipeSchema)
)

// valueReason is a refusal that only the loader can give: about a name inside a text, an account that isn't
// defined, a flag that an adapter reserves, a usage_interval under 5m, or a file that isn't TOML.
var valueReason = regexp.MustCompile(`unknown \$|takes no \$|which it doesn't declare|bad TOML|can't read it|no account .* under \[accounts\]|is set by Barn; remove it|is under 5m, and each read runs the harness`)

// filledReason is a refusal of a field once an input's value is in it, which the schema can't see.
var filledReason = regexp.MustCompile(`skill must start with /|no account .* in config`)

// inStep fails when the schema and the loader, whose answer is loaded, disagree on text.
func inStep(t *testing.T, check func(string) error, text string, loaded error) {
	t.Helper()
	raw, err := decodeTOML(text)
	if err != nil {
		return
	}
	refused := check(model.Dumps(raw))
	switch {
	case loaded == nil && refused != nil:
		t.Errorf("this loads, but the schema refuses it:\n%s\n%v", text, refused)
	case loaded == nil || refused != nil || valueReason.MatchString(loaded.Error()):
	case strings.Contains(text, "BARN_INPUT_") && filledReason.MatchString(loaded.Error()):
	default:
		t.Errorf("the schema takes this:\n%s\nbut the loader doesn't: %v", text, loaded)
	}
}

func configInStep(t *testing.T, path, text string) error {
	t.Helper()
	_, err := LoadConfig(path, nil)
	inStep(t, configSchema, text, err)
	return err
}

func recipeInStep(t *testing.T, folder, text string) error {
	t.Helper()
	_, err := readRecipe(filepath.Base(folder), folder, nil, nil)
	inStep(t, recipeSchema, text, err)
	return err
}

type example struct {
	where, text  string
	recipe, view bool
}

var (
	tomlBlock  = regexp.MustCompile("(?ms)^```toml\n(.*?)^```$")
	tryConfig  = regexp.MustCompile(`(?ms)^cat >"\$BARN_CONFIG" <<EOF\n(.*?)^EOF$`)
	recipeOnly = regexp.MustCompile(`(?m)^(description|match|includes) = |^\[(inputs|match)\]|BARN_RECIPE|BARN_INPUT_|recipe\.schema\.json`)
	viewOnly   = regexp.MustCompile(`(?m)^shell = `)
)

// examples are the configs and recipes in the repo: every toml block in the docs, the config that
// scripts/try.sh writes, and every config.toml and recipe.toml.
func examples(t *testing.T) []example {
	t.Helper()
	const root = "../.."
	var out []example
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			if slices.Contains([]string{".git", ".claude", "bin", "dist", filepath.Join("docs", "site"), filepath.Join("docs", "spec")}, rel) {
				return fs.SkipDir
			}
			return nil
		}
		var blocks *regexp.Regexp
		switch {
		case filepath.Ext(rel) == ".md":
			blocks = tomlBlock
		case rel == filepath.Join("scripts", "try.sh"):
			blocks = tryConfig
		case d.Name() != "config.toml" && d.Name() != RecipeFile:
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if blocks == nil {
			out = append(out, example{rel, string(data), d.Name() == RecipeFile, false})
			return nil
		}
		for _, m := range blocks.FindAllStringSubmatch(string(data), -1) {
			isView := viewOnly.MatchString(m[1])
			out = append(out, example{rel, m[1], !isView && recipeOnly.MatchString(m[1]), isView})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Every example config and recipe in the repo loads, and its schema takes it.
func TestEveryExampleLoadsAndFitsItsSchema(t *testing.T) {
	testutil.Isolated(t)
	configs, recipes, views, try := 0, 0, 0, 0
	for _, e := range examples(t) {
		var err error
		if e.view {
			views++
			dir := t.TempDir()
			view(t, dir, "v", e.text)
			_, err = mustLoad(t, write(t, dir, "")).LoadView("v", e.where)
		} else if e.recipe {
			recipes++
			dir := t.TempDir()
			err = recipeInStep(t, recipe(t, dir, "r", e.text), e.text)
		} else {
			configs++
			if !strings.Contains(e.text, "[accounts") {
				e.text += "\n[accounts.claude-code]\nwork = \"~/.claude\"\npersonal = \"~/.claude-personal\"\n"
			}
			err = configInStep(t, write(t, t.TempDir(), e.text), e.text)
		}
		if err != nil {
			t.Errorf("%s: %v\n%s", e.where, err, e.text)
		}
		if strings.HasSuffix(e.where, "try.sh") {
			try++
		}
	}
	if configs < 10 || recipes < 5 || views < 2 || try != 1 {
		t.Errorf("found %d configs, %d recipes, %d views, %d in try.sh", configs, recipes, views, try)
	}
}

// handlerProblems are bad steps and events, refused in a config and in a recipe.
var handlerProblems = []string{
	"steps = 1",
	"events = []",
	"[steps]\ncolour = false",
	"[steps]\noptions = false",
	"[steps]\nopen_session = true",
	"[steps]\nopen_session = \"cmd\"",
	"[steps]\nopen_session = {}",
	"[steps]\nopen_session = [\"cmd\"]",
	"[steps]\nopen_session = [false]",
	"[steps]\nopen_session = [{ switch_to = \"a:b\" }]",
	"[steps]\nopen_session = { shell = 1 }",
	"[steps]\nopen_session = { shell = \"x\", args = [] }",
	"[steps]\nopen_session = { shell = \"x\", agent = \"y\" }",
	"[steps]\nopen_session = { python = \"m:f\" }",
	"[events]\n\"task.finished\" = { text = 1, session = 'new' }",
	"[steps]\nopen_session = { account = \"a:b\" }",
	"[events]\n\"task.finished\" = { text = \"x\", on = \"a:b\", session = \"new\" }",
	"[events]\n\"task.finished\" = { text = \"x\", account = \"work\", session = \"new\" }",
	"[events]\n\"task.finished\" = { text = \"x\", account = 1, session = \"new\" }",
	"[events]\n\"task.finished\" = { text = \"x\", args = \"--y\", session = \"new\" }",
	"[events]\n\"task.finished\" = { text = \"x\", args = [1], session = \"new\" }",
	"[events]\n\"task.finished\" = { text = \"x\", colour = 1, session = \"new\" }",
	"[events]\n\"task.finished\" = { text = \"x\", session = \"other\" }",
	"[events]\n\"task.finished\" = { text = \"x\", session = \"fork\" }",
	"[events]\n\"task.finished\" = { text = \"x\", session = 1 }",
	"[steps]\nopen_session = { shell = \"x\", session = \"new\" }",
	"[events]\n\"task.finished\" = { text = \"x\", session = \"task\", account = \"a:b\" }",
	"[events]\n\"task.finished\" = { text = \"x\", session = \"fork\", account = \"a:b\" }",
	"[steps]\nwrite_task = { text = \"x\", session = \"task\" }",
	"[events]\n\"harness.limit\" = { text = \"x\", session = \"task\" }",
	"[events]\n\"task.created\" = [{ text = \"x\", session = \"fork\" }]",
	"[events]\n\"task.removed\" = { text = \"x\", session = \"fork\" }",
	"[events]\n\"harness.limit\" = \"cmd\"",
	"[steps]\nopen_session = { text = \"x\" }",
	"[steps]\nwrite_task = [{ shell = \"x\" }]",
	"[steps]\nwrite_task = { switch_to = \"a:b\" }",
	"[steps]\nopen_session = { text = \"x\", session = \"new\" }",
	"[steps]\nopen_session = [{ shell = \"x\" }, { text = \"y\", session = \"new\" }]",
	"[steps]\non_limit = { text = \"x\", session = \"new\" }",
	"[steps]\ncheck_launch = { text = \"x\", session = \"new\" }",
	"[steps]\ncheck_launch = [{ text = \"x\", session = \"new\" }]",
	"[steps]\nchoose_account = { text = \"x\", session = \"new\" }",
	"[steps]\nchoose_account = [{ shell = \"x\" }]",
	"[steps]\nsetup_folder = { text = \"x\", session = \"new\" }",
	"[steps]\nsetup_folder = [{ shell = \"x\" }]",
	"[steps]\ncheck_finish = { text = \"x\", session = \"new\" }",
	"[steps]\ncheck_finish = { switch_to = \"a:b\" }",
	"[steps]\non_limit = { switch_to = \"work\" }",
	"[steps]\non_limit = { switch_to = 1 }",
	"[steps]\non_limit = { switch_to = \"a:b\", args = [] }",
	"[steps]\non_limit = [{ switch_to = \"a:b\" }]",
	"[steps]\nstart_message = \"x\"",
	"[steps]\nstart_message = {}",
	"[steps]\nstart_message = true",
	"[steps]\nstart_message = [{ text = \"x\" }]",
	"[steps]\nstart_message = { text = \"x\", session = \"new\" }",
	"[steps]\nstart_message = { switch_to = \"a:b\" }",
	"[steps]\nstart_message = { skill = \"work\" }",
	"[steps]\nstart_message = { skill = 1 }",
	"[steps]\nstart_message = { text = 1 }",
	"[steps]\nstart_message = { file = \"\" }",
	"[steps]\nstart_message = { text = \"x\", colour = 1 }",
	"[steps]\ncontinue_message = { text = \"x\", file = \"y\" }",
	"[steps]\ncontinue_message = { text = \"x\", shell = \"y\" }",
	"[steps]\ncontinue_message = { file = \"x\", shell = \"y\" }",
	"[steps]\nstart_message = { skill = \"/s\", shell = \"y\" }",
	"[steps]\nwrite_task = { shell = \"y\", session = \"new\" }",
	"[events]\n\"task.created\" = \"cmd\"",
	"[events]\n\"task.created\" = false",
	"[events]\n\"task.created\" = [\"cmd\"]",
	"[events]\n\"task.created\" = { switch_to = \"a:b\" }",
	"[events]\n\"task.created\" = { skill = \"/x\" }",
	"[events]\n\"task.finsihed\" = { shell = \"x\" }",
	"[events]\n\"task.\" = { shell = \"x\" }",
	"[events]\n\"barn.started\" = { shell = \"x\" }",
}

func refusedByBoth(t *testing.T, check func(string) error, text string, loaded error) {
	t.Helper()
	raw, err := decodeTOML(text)
	switch {
	case err != nil:
		t.Errorf("%v:\n%s", err, text)
	case loaded == nil || valueReason.MatchString(loaded.Error()):
		t.Errorf("the loader says %v:\n%s", loaded, text)
	case check(model.Dumps(raw)) == nil:
		t.Errorf("the schema takes:\n%s", text)
	}
}

// What the loader refuses for a key or a type, the schema refuses too.
func TestTheSchemasRefuseWhatTheLoaderRefuses(t *testing.T) {
	testutil.Isolated(t)
	for _, text := range append([]string{
		"taks_dir = \"~/Tasks\"",
		"default_on = \"a:b\"",
		"tasks_dir = 1",
		"tasks_dir = \"\"",
		"state_dir = \"\"",
		"cache_dir = \"\"",
		"recipes_dir = \"\"",
		"cookbooks_dir = false",
		"default_account = 1",
		"default_account = \"work\"",
		"default_account = \":work\"",
		"default_account = \"codex:\"",
		"recent_done = 5",
		"recipes = \"a\"",
		"recipes = [1]",
		"recipes = [\"A b\"]",
		"recipes = [\"a/b/c\"]",
		"accounts = 1",
		"[accounts]\ncodex = \"~/.codex\"",
		"[accounts.nope]\nwork = \"~/x\"",
		"[accounts.codex]\nwork = 1",
		"[accounts.codex]\nwork = \"\"",
		"[accounts.codex]\n\"\" = \"~/x\"",
		"[accounts.codex]\n\".\" = \"~/x\"",
		"[accounts.codex]\n\"..\" = \"~/x\"",
		"[accounts.codex]\n\"a/b\" = \"~/x\"",
		"[accounts.codex]\n'a\\b' = \"~/x\"",
		"[accounts.codex]\n\"a\\u0000b\" = \"~/x\"",
		"harness = 1",
		"[harness]\ncodex = 1",
		"[harness.nope]\nusage = \"off\"",
		"[harness.codex]\nusage = \"on\"",
		"[harness.codex]\nusage = false",
		"[harness.codex]\nusage_interval = \"soon\"",
		"[harness.codex]\nusage_interval = 0",
		"[harness.codex]\nusage_interval = true",
		"[harness.codex]\nargs = \"--x\"",
		"[harness.codex]\nargs = [1]",
		"[harness.codex]\noptions = []",
		"[harness.fake]\nusage = \"on\"",
		"[harness.fake]\noptions = []",
		"[harness.fake]\ndir = 5",
		"[harness.fake]\ncolour = 1",
		"[harness.codex]\nusage_intreval = \"15m\"",
		"[harness.claude-code]\ndir = \"x\"",
		"[harness.grok]\nsigned_out = []",
		"[harness.codex]\nusage_interval = \"30 m\"",
		"[harness.codex]\nusage_interval = \"1_000\"",
		"[harness.codex]\nusage_interval = \"+5s\"",
		"[harness.codex]\nusage_interval = \"-5s\"",
		"[harness.codex]\nusage_interval = \"1e3s\"",
		"[harness.codex]\nusage_interval = \"1E3\"",
		"[harness.codex]\nusage_interval = \" 5s \"",
		"[harness.codex]\nusage_interval = \"99999999999s\"",
		"[harness.codex]\nusage_interval = 9223372037",
		"[watch]\nevrey = \"60s\"",
		"[watch]\ninterval = \"1000000d\"",
		"recipe = 1",
		"[recipe]\na = \"x\"",
		"[recipe.a]\nroot = 1",
		"watch = 60",
		"[watch]\ninterval = \"0s\"",
		"[watch]\nauto = \"no\"",
		"[watch]\nauto = 0",
		"[watch]\ninterval = -5",
		"[watch]\ninterval = [60]",
	}, handlerProblems...) {
		_, err := LoadConfig(write(t, t.TempDir(), text), nil)
		refusedByBoth(t, configSchema, text, err)
	}
	for _, text := range append([]string{
		"tasks_dir = \"~/Tasks\"",
		"description = 1",
		"match = \"*\"",
		"[match]\nrepo = true",
		"[match]\nrepo = [1]",
		"includes = \"a\"",
		"includes = [1]",
		"includes = [\"A\"]",
		"inputs = 1",
		"[inputs]\nto = \"x\"",
		"[inputs]\nto = {}",
		"[inputs]\nto = { default = \"x\" }",
		"[inputs]\nto = { description = 1 }",
		"[inputs]\nto = { description = \"x\", default = 1 }",
		"[inputs]\nto = { description = \"x\", colour = \"y\" }",
		"[inputs]\nTo = { description = \"x\" }",
		"harness = 1",
		"[harness]\ncodex = 1",
		"[harness.nope]\nargs = []",
		"[harness.codex]\nusage = \"off\"",
		"[harness.codex]\noptions = []",
		"[harness.codex]\nargs = [1]",
	}, handlerProblems...) {
		_, err := readRecipe("r", recipe(t, t.TempDir(), "r", text), nil, nil)
		refusedByBoth(t, recipeSchema, text, err)
	}
}

// The schema takes a duration exactly when ParseDuration does: every text of up to five of these characters,
// longer ones with several units, and ones about as long as a duration gets.
func TestTheSchemaTakesTheLoadersDurations(t *testing.T) {
	schema, err := model.LoadsDict(Schema)
	if err != nil {
		t.Fatal(err)
	}
	check := compiled(model.Dumps(schema.Get("$defs").(*model.Dict).Get("duration")))
	same := func(value any) bool {
		_, loader := ParseDuration(value)
		if schema := check(model.Dumps(value)); (schema == nil) != (loader == nil) {
			t.Fatalf("%#v: the loader says %v, the schema %v", value, loader, schema)
		}
		return loader == nil
	}
	for _, value := range []any{"1d2h3m4s", "1d2h3m4", "2h40m50s", "2h40m50", "1D6H", "1d30s", "1d2h3h", "1h2d3m", "1s2s",
		"1d2h3m4s5", "0d0h0m0s", "0d0h1", "1.5h30m", "1h1.5m", "1e+06s", "2.5e-3h", "20 weeks", "1 h 30 m", "0000000000000005s",
		"9223372036", "9223372036s", "153722867m", "2562047h", "106751d", "106751.5d", "2562047.5h", "99999999999", "99999999999s",
		"9999999999m", "99999999h", "9999999d", "1d99999999h", "1d99999999", "1h9999999999m", "1m99999999999s",
		0, -1, 90, 0.5, 1.5, -0.5, 9223372036, 9223372037, 1e300} {
		same(value)
	}
	taken, level := 0, []string{""}
	for range 5 {
		var next []string
		for _, prefix := range level {
			for _, c := range "01.dhmsH-+_ eE" {
				text := prefix + string(c)
				if same(text) {
					taken++
				}
				next = append(next, text)
			}
		}
		level = next
	}
	if taken < 900 {
		t.Errorf("only %d durations taken", taken)
	}
}

// A text within a digit of the longest duration is past what a pattern can add up: the schema takes it, and only
// the loader refuses it.
func TestOnlyTheLoaderAddsUpALongDuration(t *testing.T) {
	testutil.Isolated(t)
	for _, text := range []string{"9223372037s", "106752d", "106751d24h"} {
		config := "[watch]\ninterval = \"" + text + "\"\n"
		raw, err := decodeTOML(config)
		if err != nil {
			t.Fatal(err)
		}
		if err := configSchema(model.Dumps(raw)); err != nil {
			t.Errorf("%s: %v", text, err)
		}
		if _, err := ParseDuration(text); err == nil {
			t.Errorf("%s: the loader takes it", text)
		}
	}
}

func propertyNames(t *testing.T, schema *model.Dict, path ...string) []string {
	t.Helper()
	for _, key := range path {
		schema, _ = schema.Get(key).(*model.Dict)
	}
	properties, _ := schema.Get("properties").(*model.Dict)
	var out []string
	for _, k := range properties.Keys() {
		out = append(out, k.(string))
	}
	slices.Sort(out)
	return out
}

func ownKindsIn(t *testing.T, schema *model.Dict) []string {
	t.Helper()
	events := schema.Get("$defs").(*model.Dict).Get("events").(*model.Dict)
	named := events.Get("propertyNames").(*model.Dict).Get("anyOf").([]any)[0].(*model.Dict)
	var out []string
	for _, kind := range named.Get("enum").([]any) {
		out = append(out, kind.(string))
	}
	slices.Sort(out)
	return out
}

// The schemas name the loader's keys, steps and harnesses, and define what they share the same way, but for a
// recipe's own values.
func TestTheSchemasNameWhatTheLoaderKnows(t *testing.T) {
	config, err := model.LoadsDict(Schema)
	if err != nil {
		t.Fatal(err)
	}
	recipe, err := model.LoadsDict(RecipeSchema)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		what      string
		got, want []string
	}{
		{"config keys", propertyNames(t, config), keys},
		{"config steps", propertyNames(t, config, "$defs", "steps"), Steps},
		{"recipe steps", propertyNames(t, recipe, "$defs", "steps"), Steps},
		{"config messages", propertyNames(t, config, "$defs", "message"), append([]string{"skill"}, messageSources...)},
		{"config harnesses", propertyNames(t, config, "properties", "harness"), registry.HarnessNames()},
		{"config accounts", propertyNames(t, config, "properties", "accounts"), registry.HarnessNames()},
		{"claude-code settings", propertyNames(t, config, "$defs", "harness"), registry.SettingKeys("claude-code")},
		{"codex settings", propertyNames(t, config, "$defs", "harness"), registry.SettingKeys("codex")},
		{"grok settings", propertyNames(t, config, "$defs", "harness"), registry.SettingKeys("grok")},
		{"fake settings", propertyNames(t, config, "$defs", "fakeHarness"), registry.SettingKeys("fake")},
		{"config event kinds", ownKindsIn(t, config), ownKinds},
		{"recipe keys", propertyNames(t, recipe), recipeKeys},
		{"recipe harnesses", propertyNames(t, recipe, "properties", "harness"), registry.HarnessNames()},
	} {
		if want := slices.Sorted(slices.Values(c.want)); !slices.Equal(c.got, want) {
			t.Errorf("%s: %v, want %v", c.what, c.got, want)
		}
	}
	shared := 0
	theirs := recipe.Get("$defs").(*model.Dict)
	for _, it := range config.Get("$defs").(*model.Dict).Items() {
		name := it.Key.(string)
		if !theirs.Has(name) || slices.Contains([]string{"account", "message", "sentMessage", "harness"}, name) {
			continue
		}
		shared++
		if got, want := model.Dumps(theirs.Get(name)), model.Dumps(it.Value); got != want {
			t.Errorf("%s differs:\n%s\n%s", name, got, want)
		}
	}
	if shared < 8 {
		t.Errorf("only %d shared definitions", shared)
	}
}
