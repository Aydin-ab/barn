package cli

import (
	goflag "flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = goflag.Bool("update", false, "rewrite the generated reference pages")

const cliReference = "../../docs/pages/reference/cli"

// The CLI reference is generated from the parser, so it says what --help says. make docs rewrites it.
func TestCLIReferenceMatchesTheParser(t *testing.T) {
	pages := referencePages()
	if len(pages) != len(cliPages)+1 {
		t.Fatalf("%d pages for %d groups", len(pages), len(cliPages))
	}
	for name, want := range pages {
		path := filepath.Join(cliReference, name)
		if *update {
			if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Errorf("%s is out of date: run make docs", path)
		}
	}
	entries, err := os.ReadDir(cliReference)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if _, ok := pages[e.Name()]; !ok {
			t.Errorf("%s isn't generated: delete it, or give its commands a page in cliPages", e.Name())
		}
	}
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

// Every command is on exactly one reference page.
func TestEveryCommandIsOnOneReferencePage(t *testing.T) {
	_, subs := buildParsers(nil)
	seen := map[string]int{}
	for _, page := range cliPages {
		for _, word := range page.commands {
			seen[word]++
		}
	}
	for _, p := range subs {
		if seen[p.command()] != 1 {
			t.Errorf("%s is on %d pages", p.command(), seen[p.command()])
		}
		delete(seen, p.command())
	}
	for word := range seen {
		t.Errorf("cliPages lists %s, which isn't a command", word)
	}
}
