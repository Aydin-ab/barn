package run

import (
	"os"
	"regexp"
	"strings"
)

// valueNames are the values a run has, each under one name: a shell handler gets it as a variable, and every
// other field fills it in. A --var is BARN_VAR_<KEY>; a recipe adds BARN_RECIPE and BARN_INPUT_<NAME>.
var valueNames = []string{"BARN_TASK", "BARN_TASK_PATH", "BARN_ACCOUNT", "BARN_SESSION", "BARN_TEXT", "BARN_LINK",
	"BARN_TYPE", "BARN_PRIORITY", "BARN_DUE", "BARN_COMMAND", "BARN_ATTACH", "BARN_EVENT", "BARN_STEP"}

var (
	varName   = regexp.MustCompile(`^BARN_VAR_[A-Z0-9_]+$`)
	inputName = regexp.MustCompile(`^BARN_INPUT_[A-Z0-9_]+$`)
)

// IsRecipeValue reports whether name is a recipe's own: BARN_RECIPE or BARN_INPUT_<NAME>.
func IsRecipeValue(name string) bool { return name == "BARN_RECIPE" || inputName.MatchString(name) }

// IsValue reports whether name is one of Barn's values, a recipe's own included when inRecipe.
func IsValue(name string, inRecipe bool) bool {
	for _, known := range valueNames {
		if name == known {
			return true
		}
	}
	return varName.MatchString(name) || inRecipe && IsRecipeValue(name)
}

// ValueList names Barn's values, for messages.
func ValueList(inRecipe bool) string {
	names := append(append([]string{}, valueNames...), "BARN_VAR_<KEY>")
	if inRecipe {
		names = append(names, "BARN_RECIPE", "BARN_INPUT_<NAME>")
	}
	return "$" + strings.Join(names, ", $")
}

// ref is $NAME, ${NAME}, or $$, which is a literal $.
var ref = regexp.MustCompile(`\$\$|\$\{([A-Za-z_][A-Za-z0-9_]*)\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

// Expand replaces each $NAME and ${NAME} in s by fill(NAME), leaving it as written when fill says false, and
// $$ by $. It reads s once, so a filled value is never expanded, and nothing else in s is special.
func Expand(s string, fill func(name string) (string, bool)) string { return expand(s, "$", fill) }

// Preview is s with values filled in and everything else as written, for showing a field before it runs: a $
// in a value shows as $$, since it won't be expanded.
func Preview(s string, values map[string]string) string {
	return expand(s, "$$", func(name string) (string, bool) {
		v, ok := values[name]
		return strings.ReplaceAll(v, "$", "$$"), ok
	})
}

func expand(s, dollar string, fill func(name string) (string, bool)) string {
	return ref.ReplaceAllStringFunc(s, func(m string) string {
		if m == "$$" {
			return dollar
		}
		if v, ok := fill(strings.Trim(m, "${}")); ok {
			return v
		}
		return m
	})
}

// Names are the names s refers to, in order.
func Names(s string) []string {
	var out []string
	for _, m := range ref.FindAllStringSubmatch(s, -1) {
		if name := m[1] + m[2]; name != "" {
			out = append(out, name)
		}
	}
	return out
}

// ExpandArgs expands each of args, each item staying one argument: from values (a launch's BARN_TASK,
// BARN_TASK_PATH and BARN_ACCOUNT, and in a recipe its own), else from Barn's environment. Args show in the process list, so Barn's other
// values, BARN_VAR_<KEY> among them, stay as written, and so does a name that's unset.
func ExpandArgs(args []string, values map[string]string) []string {
	out := make([]string, len(args))
	for i, arg := range args {
		out[i] = Expand(arg, func(name string) (string, bool) {
			if v, ok := values[name]; ok {
				return v, true
			}
			if isRunValue(name) {
				return "", false
			}
			return os.LookupEnv(name)
		})
	}
	return out
}
