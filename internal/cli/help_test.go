package cli

import (
	"slices"
	"strings"
	"testing"
)

// barn --help lists every command with its one-line summary.
func TestMainHelpListsTheCommands(t *testing.T) {
	code, out, _ := call("--help")
	if code != 0 || !strings.Contains(out, "\ntask commands:\n") {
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
		"  list                   lists the tasks to do and in progress\n",
		"  remove                 deletes a task\n",
		"  start                  starts a task\n",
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
		if code != 0 || !strings.HasSuffix(usage, " [-- <args>]") || !strings.Contains(out, "\n  -- <args>              arguments for the harness, passed as they are") {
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
		"cookbook rm x": "invalid choice: 'rm' (choose from add, update, remove, check)",
	} {
		code, _, errOut := call(strings.Fields(argv)...)
		if code != 2 || !strings.Contains(errOut, want) {
			t.Errorf("barn %s: %d %q", argv, code, errOut)
		}
	}
}

// A command's --help is plain text within 80 columns: its summary, its description without Markdown, its
// arguments and options, and for cookbook and recipe each action with its usage.
func TestCommandHelpIsPlainTextWithin80Columns(t *testing.T) {
	_, subs := buildParsers(nil)
	for _, p := range subs {
		code, out, _ := call(p.command(), "--help")
		if code != 0 {
			t.Fatalf("%s: %d", p.command(), code)
		}
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		for _, line := range lines[1:] {
			if n := len([]rune(line)); n > 80 {
				t.Errorf("%s: %d columns: %q", p.command(), n, line)
			}
			if strings.Contains(line, "`") || strings.Contains(line, "](") || mdEmphasis.MatchString(line) || strings.HasPrefix(line, "#") {
				t.Errorf("%s: Markdown in %q", p.command(), line)
			}
		}
		if !strings.Contains(out, "\n\n"+sentence(p.help)+"\n") {
			t.Errorf("%s: no summary %q in:\n%s", p.command(), sentence(p.help), out)
		}
		described := descriptions[p.command()]
		for _, ps := range p.pos {
			if cs := actions(ps); described == "" && len(cs) > 0 {
				described = descriptions[p.command()+" "+cs[0].value]
			}
		}
		first := strings.Fields(plainInline(described))
		if len(first) < 3 || !strings.Contains(strings.Join(strings.Fields(out), " "), strings.Join(first[:3], " ")) {
			t.Errorf("%s: no description in:\n%s", p.command(), out)
		}
		for _, ps := range p.pos {
			for _, c := range ps.choices {
				head := "\n    " + c.value + " " + c.usage
				if ps.name == "action" && !strings.Contains(out, head+" ") && !strings.Contains(out, head+"\n") {
					t.Errorf("%s: no action %s %s in:\n%s", p.command(), c.value, c.usage, out)
				}
			}
		}
	}
}

// The Markdown of a description becomes plain text: links keep their words, code and emphasis lose their marks,
// and lists and code blocks keep their shape.
func TestPlainTextFromMarkdown(t *testing.T) {
	got := strings.Join(wrapMarkdown("Runs the `check_launch` [step](../x.md#y), on *to do* tasks only, which matches `{ repo = \"*\" }` here.\n\n- one\n- `two`\n\n```sh\nbarn start x\n```\n\n### Usage columns\n\nA cell shows it.", 40), "\n")
	want := "Runs the check_launch step, on to do\ntasks only, which matches { repo = \"*\" }\nhere.\n\n  - one\n  - two\n\n    barn start x\n\nUsage columns:\n\nA cell shows it."
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// barn --help groups the commands like the CLI reference: its groups, in order, each command under its group.
func TestMainHelpGroupsTheCommandsLikeTheReference(t *testing.T) {
	_, out, _ := call("--help")
	start, end := strings.Index(out, "\nsetup commands:\n"), strings.Index(out, "\noptions:\n")
	if start < 0 || end < start {
		t.Fatalf("no command groups in:\n%s", out)
	}
	var got, want []string
	for _, line := range strings.Split(out[start:end], "\n") {
		switch {
		case strings.HasSuffix(line, ":"):
			got = append(got, line)
		case strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   "):
			got = append(got, strings.Fields(line)[0])
		}
	}
	for _, group := range cliGroups {
		want = append(want, strings.ToLower(group.title)+":")
		want = append(want, group.commands...)
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}
