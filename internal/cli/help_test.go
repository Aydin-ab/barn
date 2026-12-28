package cli

import (
	"strings"
	"testing"
)

// barn --help lists every command with its one-line summary.
func TestMainHelpListsTheCommands(t *testing.T) {
	code, out, _ := call("--help")
	if code != 0 || !strings.Contains(out, "\ncommands:\n") {
		t.Fatalf("%d %q", code, out)
	}
	_, subs := buildParsers(nil)
	if len(subs) != len(Commands) {
		t.Fatalf("%d parsers, %d commands", len(subs), len(Commands))
	}
	for _, p := range subs {
		name := strings.TrimPrefix(p.prog, "barn ")
		if p.help == "" {
			t.Errorf("%s has no summary", name)
		}
		head := name
		if len(p.aliases) > 0 {
			head += " (" + strings.Join(p.aliases, ", ") + ")"
		}
		if !strings.Contains(out, "\n  "+head+strings.Repeat(" ", 23-len(head))+p.help+"\n") {
			t.Errorf("%s missing from:\n%s", name, out)
		}
	}
	for _, want := range []string{
		"  list                   lists to do and in progress; --all adds done\n",
		"  remove                 deletes a task from to do or done\n",
		"  start                  to do → in progress: steps choose_account, check_launch, setup_folder, start_message; launches; then open_session\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("want %q in:\n%s", want, out)
		}
	}
}

// The commands that take harness args say that args after -- go to the harness.
func TestHelpShowsArgsAfterDoubleDash(t *testing.T) {
	for _, name := range []string{"start", "switch", "reopen", "new"} {
		code, out, _ := call(name, "--help")
		usage, _, _ := strings.Cut(out, "\n")
		if code != 0 || !strings.HasSuffix(usage, " [-- <args>]") || !strings.Contains(out, "\n  -- <args>              args passed to the harness as they are") {
			t.Errorf("%s: %d\n%s", name, code, out)
		}
	}
	for _, name := range []string{"finish", "show", "status"} {
		if _, out, _ := call(name, "--help"); strings.Contains(out, "-- <args>") {
			t.Errorf("%s:\n%s", name, out)
		}
	}
}

// Barn's commands are whole words: rm, ls and cookbook rm are gone, and Barn lists the real names instead.
func TestShortCommandNamesAreGone(t *testing.T) {
	for argv, want := range map[string]string{
		"rm x":          "invalid choice: 'rm'",
		"ls":            "invalid choice: 'ls'",
		"cookbook rm x": "invalid choice: 'rm' (choose from add, update, remove)",
	} {
		code, _, errOut := call(strings.Fields(argv)...)
		if code != 2 || !strings.Contains(errOut, want) {
			t.Errorf("barn %s: %d %q", argv, code, errOut)
		}
	}
}
