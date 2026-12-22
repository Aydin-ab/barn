package run

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/testutil"
)

func TestExpandArgs(t *testing.T) {
	testutil.Isolated(t)
	t.Setenv("ARGS_TEST_ONE", "one")
	t.Setenv("ARGS_TEST_EMPTY", "")
	t.Setenv("ARGS_TEST_SPACE", "a b *")
	t.Setenv("BARN_TASK", "outer-task")
	t.Setenv("BARN_SESSION", "outer-session")
	t.Setenv("BARN_VAR_TICKET", "secret")
	t.Setenv("BARN_INPUT_ROOT", "/root")
	values := map[string]string{"BARN_TASK": "fix-auth", "BARN_TASK_PATH": "/t/fix auth", "BARN_ACCOUNT": "fake:work"}
	for in, want := range map[string]string{
		"$BARN_TASK":                    "fix-auth",
		"${BARN_TASK}":                  "fix-auth",
		"--path=${BARN_TASK_PATH}/x":    "--path=/t/fix auth/x",
		"$BARN_ACCOUNT:$BARN_TASK":      "fake:work:fix-auth",
		"$ARGS_TEST_ONE":                "one",
		"${ARGS_TEST_ONE}two":           "onetwo",
		"$ARGS_TEST_ONEtwo":             "$ARGS_TEST_ONEtwo",
		"x$ARGS_TEST_EMPTY.y":           "x.y",
		"$ARGS_TEST_SPACE":              "a b *",
		"$ARGS_TEST_UNSET_X":            "$ARGS_TEST_UNSET_X",
		"${ARGS_TEST_UNSET_X}":          "${ARGS_TEST_UNSET_X}",
		"$BARN_VAR_TICKET":              "$BARN_VAR_TICKET",
		"${BARN_VAR_TICKET}":            "${BARN_VAR_TICKET}",
		"$BARN_VAR_NEVER_SET":           "$BARN_VAR_NEVER_SET",
		"$BARN_SESSION":                 "$BARN_SESSION",
		"$BARN_INPUT_ROOT":              "$BARN_INPUT_ROOT",
		"$(touch x)":                    "$(touch x)",
		"`touch x`":                     "`touch x`",
		"a; rm b":                       "a; rm b",
		"a b":                           "a b",
		"*":                             "*",
		"'quoted' \"too\"":              "'quoted' \"too\"",
		"~/x":                           "~/x",
		"~":                             "~",
		"$":                             "$",
		"$$":                            "$",
		"$$BARN_TASK":                   "$BARN_TASK",
		"$${BARN_TASK}":                 "${BARN_TASK}",
		"$$$BARN_TASK":                  "$fix-auth",
		`{"a": {"b": "$BARN_ACCOUNT"}}`: `{"a": {"b": "fake:work"}}`,
		"$1":                            "$1",
		"${bad":                         "${bad",
		"${1x}":                         "${1x}",
		"${ARGS_TEST_ONE:-default}":     "${ARGS_TEST_ONE:-default}",
		"$ARGS_TEST_ONE$ARGS_TEST_ONE":  "oneone",
		"":                              "",
	} {
		got := ExpandArgs([]string{in}, values)
		if len(got) != 1 || got[0] != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

// A value filled in is never read again, so a variable holding $NAME stays as it is.
func TestExpandArgsFillsOnce(t *testing.T) {
	testutil.Isolated(t)
	t.Setenv("ARGS_TEST_REF", "$BARN_TASK")
	got := ExpandArgs([]string{"$ARGS_TEST_REF"}, map[string]string{"BARN_TASK": "x"})
	if !reflect.DeepEqual(got, []string{"$BARN_TASK"}) {
		t.Fatal(got)
	}
}

// Hostile items reach a real process as one argument each, exactly as written, and none of them runs.
func TestExpandedArgsReachAProcessAsOneArgumentEach(t *testing.T) {
	testutil.Isolated(t)
	work := t.TempDir()
	args := []string{"$(touch x)", "`touch y`", "a; rm b", "a b", "*", "$BARN_TASK", "> z"}
	if err := os.WriteFile(filepath.Join(work, "b"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	argv := append([]string{"sh", "-c", `for a; do printf '[%s]\n' "$a"; done`, "sh"},
		ExpandArgs(args, map[string]string{"BARN_TASK": "t; rm b"})...)
	done := SubprocessRunner{}.Run(argv, Options{Cwd: work})
	want := "[$(touch x)]\n[`touch y`]\n[a; rm b]\n[a b]\n[*]\n[t; rm b]\n[> z]\n"
	if done.Returncode != 0 || done.Stdout != want {
		t.Fatalf("%d %q %q", done.Returncode, done.Stdout, done.Stderr)
	}
	entries, _ := os.ReadDir(work)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if strings.Join(names, " ") != "b" {
		t.Fatal(names)
	}
}
