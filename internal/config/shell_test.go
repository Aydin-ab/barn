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

// Braces pass as written: JSON, a shell's ${...} and brace expansion, and any {name}, such as {task}.
func TestBracesPassAsWritten(t *testing.T) {
	testutil.Isolated(t)
	for _, text := range []string{`{"text": {"path": 1}}`, `${task} {a,b}`, `{print $1}`, `{Task} { text } {var} {input.} {nope} {} }{`,
		`{task} {path} {on} {session} {text} {link} {attach} {recipe} {var.a_1} {input.a_1}`, `${var.budget} ${input.price}`} {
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
	known := "; the names are $BARN_TASK, $BARN_TASK_PATH, $BARN_ACCOUNT, $BARN_SESSION, $BARN_TEXT, $BARN_LINK, $BARN_TYPE, $BARN_PRIORITY, $BARN_DUE, $BARN_COMMAND, $BARN_ATTACH, $BARN_EVENT, $BARN_STEP, $BARN_VAR_<KEY>"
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

// $BARN_ON is a name Barn doesn't set: a shell command reads it as the shell does, and any other field refuses it.
func TestBarnOnIsAnUnknownName(t *testing.T) {
	testutil.Isolated(t)
	for form, toml := range fieldForms {
		filled := strings.ReplaceAll(toml, "%s", "x $BARN_ON")
		if strings.HasPrefix(form, "shell") {
			mustLoad(t, write(t, t.TempDir(), filled))
			continue
		}
		refused(t, filled, "unknown $BARN_ON; the names are")
	}
}

// default_on and a prompt handler's on are keys Barn doesn't know.
func TestOldAccountKeysAreUnknown(t *testing.T) {
	testutil.Isolated(t)
	refused(t, "default_on = 'fake:a'\n", `unknown key "default_on"`)
	for _, table := range []string{"[steps]\nopen", "[events]\n\"*\""} {
		refused(t, table+" = { prompt = 'p', on = 'fake:a' }\n", "bad handler")
	}
}

// barn new's flags are values an intake prompt can use.
func TestTheNewFlagsAreValues(t *testing.T) {
	testutil.Isolated(t)
	mustLoad(t, write(t, t.TempDir(), "[steps]\nintake = { prompt = 'Write it: $BARN_TEXT, a $BARN_TYPE task, $BARN_PRIORITY, due $BARN_DUE' }\n"))
}
