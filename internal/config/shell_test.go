package config

import (
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/testutil"
)

// fieldForms are every field that takes values, as TOML holding %s in single quotes.
var fieldForms = map[string]string{
	"shell step":   "[steps]\nopen = { shell = '%s' }\n",
	"shell text":   "[steps]\nprompt = { shell = '%s' }\n",
	"shell event":  "[events]\n\"task.created\" = [{ shell = 'a' }, { shell = '%s' }]\n",
	"prompt":       "[steps]\nopen = { prompt = '%s' }\n",
	"event prompt": "[events]\n\"*\" = { prompt = '%s' }\n",
	"account":      "[steps]\nopen = { prompt = 'p', account = 'fake:%s' }\n",
	"prompt args":  "[steps]\nopen = { prompt = 'p', args = ['a', '%s'] }\n",
	"skill":        "[steps]\nprompt = { skill = '/s %s' }\n",
	"text":         "[steps]\nhandoff = { text = '%s' }\n",
	"file":         "[steps]\nprompt = { file = 'x/%s' }\n",
	"switch_to":    "[steps]\non_limit = { switch_to = 'fake:%s' }\n",
	"harness args": "[harness.fake]\nargs = ['%s']\n",
}

// Each old placeholder is refused in every field, in the config and in a recipe, with the name to write.
func TestOldPlaceholdersAreRefused(t *testing.T) {
	testutil.Isolated(t)
	for field, name := range map[string]string{
		"{task}": "BARN_TASK", "{path}": "BARN_TASK_PATH", "{on}": "BARN_ACCOUNT", "{session}": "BARN_SESSION",
		"{text}": "BARN_TEXT", "{link}": "BARN_LINK", "{attach}": "BARN_ATTACH", "{var.a_1}": "BARN_VAR_A_1",
		"{recipe}": "BARN_RECIPE", "{input.a_1}": "BARN_INPUT_A_1",
	} {
		for _, form := range fieldForms {
			refused(t, strings.ReplaceAll(form, "%s", "x "+field), field+" was renamed: write $"+name)
		}
	}
}

// Other braces pass as written: JSON, a shell's ${...} and brace expansion, and any other {name}.
func TestOtherBracesPass(t *testing.T) {
	testutil.Isolated(t)
	for _, text := range []string{`{"text": {"path": 1}}`, `${task} {a,b}`, `{print $1}`, `{Task} { text } {var} {input.} {nope} {} }{`} {
		for form, toml := range fieldForms {
			if form == "skill" && strings.Contains(text, "${task}") {
				continue
			}
			toml = strings.ReplaceAll(toml, "%s", text)
			account := "[accounts.fake]\n'" + text + "' = '~/fake'\n"
			dir := t.TempDir()
			recipe(t, dir, "r", toml)
			if _, err := LoadConfig(write(t, dir, account+toml), nil); err != nil {
				t.Errorf("%s: %s: %v", form, text, err)
			}
			if _, err := mustLoad(t, write(t, dir, account)).LoadRecipe("r", "--recipe"); err != nil {
				t.Errorf("recipe %s: %s: %v", form, text, err)
			}
		}
	}
}

// A $BARN_ name Barn doesn't know is refused in every field Barn fills, listing the ones it does; a recipe's
// own are known only in a recipe. A shell command's names are the shell's.
func TestUnknownNamesAreRefused(t *testing.T) {
	testutil.Isolated(t)
	known := "; the names are $BARN_TASK, $BARN_TASK_PATH, $BARN_ACCOUNT, $BARN_SESSION, $BARN_TEXT, $BARN_LINK, $BARN_ATTACH, $BARN_EVENT, $BARN_STEP, $BARN_VAR_<KEY>"
	for form, toml := range fieldForms {
		for _, name := range []string{"BARN_TSK", "BARN_TASKS", "BARN_VAR_", "BARN_VAR_x"} {
			text := strings.ReplaceAll(toml, "%s", "a ${"+name+"}")
			if strings.HasPrefix(form, "shell") {
				mustLoad(t, write(t, t.TempDir(), text))
				continue
			}
			refused(t, text, "unknown $"+name+known)
		}
		if strings.HasPrefix(form, "shell") {
			continue
		}
		for _, name := range []string{"BARN_RECIPE", "BARN_INPUT_X"} {
			_, err := LoadConfig(write(t, t.TempDir(), strings.ReplaceAll(toml, "%s", "$"+name)), nil)
			if err == nil || !strings.Contains(err.Error(), "unknown $"+name+known+" (in ") {
				t.Errorf("%s: %v", form, err)
			}
		}
	}
	dir := t.TempDir()
	recipe(t, dir, "r", "[steps]\nprompt = { text = \"$BARN_TSK\" }\n")
	if _, err := mustLoad(t, write(t, dir, "")).LoadRecipe("r", "--recipe"); err == nil || !strings.Contains(err.Error(), known+", $BARN_RECIPE, $BARN_INPUT_<NAME> (in ") {
		t.Error(err)
	}
}

// account and switch_to are filled when the config loads, so they take no value of a run.
func TestAccountAndSwitchToTakeNoRunValue(t *testing.T) {
	testutil.Isolated(t)
	for _, key := range []string{"account", "switch_to"} {
		refused(t, strings.ReplaceAll(fieldForms[key], "%s", "$BARN_TASK"),
			key+" takes no $BARN_TASK: only a recipe's $BARN_RECIPE and $BARN_INPUT_<NAME>")
	}
}

// An old var or input placeholder after a $ is refused in every field Barn fills, but not in a shell command,
// where ${…} is the shell's; one with no dot is a shell variable everywhere.
func TestOldPlaceholdersAfterADollarAreRefused(t *testing.T) {
	testutil.Isolated(t)
	for form, toml := range fieldForms {
		for _, text := range []string{"${var.budget}", "x $${var.budget}"} {
			filled := strings.ReplaceAll(toml, "%s", text)
			if strings.HasPrefix(form, "shell") {
				mustLoad(t, write(t, t.TempDir(), filled))
				continue
			}
			refused(t, filled, "${var.budget} was renamed: write $BARN_VAR_BUDGET; put $$ before it for a literal $")
		}
	}
	dir := t.TempDir()
	toml := "[steps]\nprompt = { text = \"Budget ${input.price}.\" }\n"
	recipe(t, dir, "r", "[inputs]\nprice = { description = \"p\", default = \"50\" }\n"+toml)
	if _, err := mustLoad(t, write(t, dir, "")).LoadRecipe("r", "--recipe"); err == nil || !strings.Contains(err.Error(), "${input.price} was renamed: write $BARN_INPUT_PRICE; put $$ before it for a literal $ (in ") {
		t.Error(err)
	}
	if _, err := LoadConfig(write(t, dir, toml), nil); err == nil || !strings.Contains(err.Error(), "write $BARN_INPUT_PRICE, which works only in a recipe; put $$ before it for a literal $ (in ") {
		t.Error(err)
	}
}

// Outside a recipe, the message for a recipe's own placeholder says where its new name works.
func TestARecipesPlaceholderInTheConfigSaysWhereItWorks(t *testing.T) {
	testutil.Isolated(t)
	for field, name := range map[string]string{"{recipe}": "BARN_RECIPE", "{input.x}": "BARN_INPUT_X"} {
		for form, toml := range fieldForms {
			dir := t.TempDir()
			toml = strings.ReplaceAll(toml, "%s", field)
			if _, err := LoadConfig(write(t, dir, toml), nil); err == nil || !strings.Contains(err.Error(), field+" was renamed: write $"+name+", which works only in a recipe (in ") {
				t.Errorf("%s: %v", form, err)
			}
			recipe(t, dir, "r", toml)
			if _, err := mustLoad(t, write(t, dir, "")).LoadRecipe("r", "--recipe"); err == nil || !strings.Contains(err.Error(), "write $"+name+" (in ") {
				t.Errorf("recipe %s: %v", form, err)
			}
		}
	}
}

// $BARN_ON is refused in every field, shell commands included, in the config and in a recipe.
func TestTheOldAccountVariableIsRefused(t *testing.T) {
	testutil.Isolated(t)
	const want = "$BARN_ON was renamed: write $BARN_ACCOUNT"
	for form, toml := range fieldForms {
		forms := []string{"x $BARN_ON", "x ${BARN_ON}", "$$$BARN_ON"}
		if strings.HasPrefix(form, "shell") {
			forms = append(forms, `echo "${BARN_ON%%:*}"`, `echo ${#BARN_ON}`)
		}
		for _, text := range forms {
			refused(t, strings.ReplaceAll(toml, "%s", text), want)
		}
		for _, text := range []string{"$$BARN_ON", "BARN_ON"} {
			mustLoad(t, write(t, t.TempDir(), "[accounts.fake]\n'$BARN_ON' = '~/a'\nBARN_ON = '~/b'\n"+strings.ReplaceAll(toml, "%s", text)))
		}
	}
	mustLoad(t, write(t, t.TempDir(), "[steps]\nopen = { shell = 'echo $BARN_ONCE' }\n"))
}

func TestTheOldAccountKeysAreRefused(t *testing.T) {
	testutil.Isolated(t)
	if _, err := LoadConfig(write(t, t.TempDir(), "default_on = 'fake:a'\n"), nil); err == nil ||
		!strings.Contains(err.Error(), "E005 config: default_on was renamed: write default_account (in ") {
		t.Error(err)
	}
	for _, table := range []string{"[steps]\nopen", "[events]\n\"*\""} {
		refused(t, table+" = { prompt = 'p', on = 'fake:a' }\n", "a prompt handler's on was renamed: write account")
	}
}
