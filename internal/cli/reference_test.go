package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/docgen"
	"github.com/Aydin-ab/barn/internal/testutil"
)

const cliReference = "../../docs/pages/reference/cli"

// The CLI reference is generated from the parser, so it says what --help says. make docs rewrites it.
func TestCLIReferenceMatchesTheParser(t *testing.T) {
	pages := referencePages()
	for name, want := range pages {
		testutil.Golden(t, filepath.Join(cliReference, name), want)
	}
	entries, err := os.ReadDir(cliReference)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if _, ok := pages[e.Name()]; !ok {
			t.Errorf("%s isn't generated: delete it, or add its command to cliGroups", e.Name())
		}
	}
}

// Each command and action has a page of its own, named and titled after it, so the sidebar can list them all.
func TestEachCommandHasAPageOfItsOwn(t *testing.T) {
	_, subs := buildParsers(nil)
	pages := referencePages()
	n := 0
	for _, p := range subs {
		for _, s := range commandSections(p) {
			n++
			words := strings.Fields(strings.ReplaceAll(strings.TrimSuffix(s.title, " (`barn`)"), "`", ""))
			name := strings.Join(words[1:], "-") + ".md"
			if !strings.HasPrefix(strings.TrimPrefix(pages[name], generatedNote), "# "+s.title+"\n") {
				t.Errorf("%s has no page %s titled after it", s.title, name)
			}
		}
	}
	if len(pages) != n+1 {
		t.Errorf("%d pages for %d commands and the overview", len(pages), n)
	}
}

const mkdocsFile = "../../docs/mkdocs.yml"

// The docs sidebar lists each command's page under its group, in the reference's order. make docs writes it into
// mkdocs.yml.
func TestTheSidebarListsEveryReferencePage(t *testing.T) {
	nav := sidebar()
	for name := range referencePages() {
		if !strings.Contains(nav, ": reference/cli/"+name+"\n") {
			t.Errorf("the sidebar doesn't list reference/cli/%s", name)
		}
	}
	page, err := os.ReadFile(mkdocsFile)
	if err != nil {
		t.Fatal(err)
	}
	want, err := docgen.YAMLRegion(string(page), "cli-nav", nav)
	if err != nil {
		t.Fatal(err)
	}
	testutil.Golden(t, mkdocsFile, want)
}

// Every command, action, argument and option says what it does, for --help and the reference.
func TestEveryCommandAndOptionSaysWhatItDoes(t *testing.T) {
	main, subs := buildParsers(nil)
	for _, p := range append([]*parser{main}, subs...) {
		if p.help == "" {
			t.Errorf("%s has no summary", p.prog)
		}
		takesAction := false
		for _, ps := range p.pos {
			takesAction = takesAction || len(actions(ps)) > 0
		}
		if p != main && !takesAction && descriptions[p.command()] == "" {
			t.Errorf("%s has no description", p.prog)
		}
		for _, o := range p.opts {
			if o.help == "" {
				t.Errorf("%s %s has no help", p.prog, o.name())
			}
		}
		for _, ps := range p.pos {
			if ps.help == "" {
				t.Errorf("%s %s has no help", p.prog, ps.name)
			}
			for _, c := range ps.choices {
				if c.help == "" || ps.name == "action" && (c.usage == "" || descriptions[p.command()+" "+c.value] == "") {
					t.Errorf("%s %s %s needs a help line, and as an action a usage and a description", p.prog, ps.name, c.value)
				}
			}
		}
	}
	for key := range descriptions {
		word, action, _ := strings.Cut(key, " ")
		p := find(subs, word)
		if p == nil || action != "" && !hasAction(p, action) {
			t.Errorf("descriptions[%q] describes no command", key)
		}
	}
}

func hasAction(p *parser, action string) bool {
	for _, ps := range p.pos {
		for _, c := range ps.choices {
			if ps.name == "action" && c.value == action {
				return true
			}
		}
	}
	return false
}

// Every command is in exactly one group.
func TestEveryCommandIsInOneReferenceGroup(t *testing.T) {
	_, subs := buildParsers(nil)
	seen := map[string]int{}
	for _, group := range cliGroups {
		for _, word := range group.commands {
			seen[word]++
		}
	}
	for _, p := range subs {
		if seen[p.command()] != 1 {
			t.Errorf("%s is in %d groups", p.command(), seen[p.command()])
		}
		delete(seen, p.command())
	}
	for word := range seen {
		t.Errorf("cliGroups lists %s, which isn't a command", word)
	}
}
