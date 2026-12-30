package cli

import (
	"regexp"
	"strings"

	"github.com/Aydin-ab/barn/internal/docgen"
)

// cliGroup is one group of commands: its name in the docs sidebar, its heading in barn --help, its intro on the
// reference's overview, and its commands in order.
type cliGroup struct {
	name, title, intro string
	commands           []string
}

// commandGroup is one group's commands, as barn --help lists them.
type commandGroup struct {
	title string
	subs  []*parser
}

// commandGroups splits commands by their group, in the groups' order, so barn --help and the reference always
// group them alike.
func commandGroups(subs []*parser) []commandGroup {
	byName := map[string]*parser{}
	for _, sub := range subs {
		byName[sub.command()] = sub
	}
	var groups []commandGroup
	for _, g := range cliGroups {
		group := commandGroup{title: strings.ToLower(g.title)}
		for _, word := range g.commands {
			if sub, ok := byName[word]; ok {
				group.subs = append(group.subs, sub)
			}
		}
		if len(group.subs) > 0 {
			groups = append(groups, group)
		}
	}
	return groups
}

var cliGroups = []cliGroup{
	{"Setup", "Setup commands", "", []string{"init", "doctor", "config", "completion"}},
	{"Tasks", "Task commands", "A [task](../../concepts/tasks.md) is a folder in your [tasks folder](../files.md#tasks-folder) that holds a `TASK.md`.",
		[]string{"new", "list", "show", "edit", "cd", "remove"}},
	{"Sessions", "Session commands", "A [session](../../concepts/sessions.md) is one run of an agent on a task, in a harness.",
		[]string{"start", "attach", "switch", "restart", "finish", "reopen", "restore", "reset"}},
	{"Status and usage", "Status and usage commands", "", []string{"status", "accounts", "events", "watch"}},
	{"Recipes and cookbooks", "Recipe and cookbook commands", "A [recipe](../../concepts/recipes.md) is a folder with a `recipe.toml`. A [cookbook](../../cookbooks.md) is a git repository of recipes and views.",
		[]string{"recipe", "cookbook"}},
}

const generatedNote = "<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->\n\n"

const cliConventions = `## Picking from a list

Leave out a required ` + "`<task>`" + ` and Barn lets you pick it from a list with [fzf](https://github.com/junegunn/fzf). The account for ` + "`barn switch`" + ` and the name for ` + "`barn recipe show`" + ` work the same way.

The list holds only what fits the command, such as the tasks *in progress* for ` + "`barn finish`" + `. Each task's ` + "`barn show`" + ` output appears beside it.

The picker needs ` + "`fzf`" + ` and a terminal. It works inside ` + "`cd \"$(barn cd)\"`" + ` but never opens with ` + "`--json`" + `.

## Output styling

Barn drops bold and dim text when output doesn't go to a terminal. ` + "`--json`" + `, ` + "`TERM=dumb`" + ` and the ` + "`NO_COLOR`" + ` [variable](https://no-color.org) drop it too.

## Exit codes

`

// cliSection is one command, or one action such as cookbook add, as the reference shows it.
type cliSection struct {
	command, title, summary, synopsis, body, sections string
	args, opts                                        [][]string
}

// referencePages renders docs/pages/reference/cli from the parsers: the summaries, descriptions, arguments and
// options that --help prints.
func referencePages() map[string]string {
	main, subs := buildParsers(nil)
	pages := map[string]string{}
	var commands strings.Builder
	for _, group := range cliGroups {
		commands.WriteString("### " + group.name + "\n\n")
		if group.intro != "" {
			commands.WriteString(group.intro + "\n\n")
		}
		rows := [][]string{{"Command", "Does"}}
		for _, word := range group.commands {
			for _, s := range commandSections(find(subs, word)) {
				rows = append(rows, []string{"[" + s.title + "](" + s.file() + ")", cell(s.summary)})
				pages[s.file()] = generatedNote + s.markdown()
			}
		}
		commands.WriteString(docgen.Table(rows) + "\n")
	}
	globals := [][]string{{"Option", "Does"}}
	for _, o := range main.opts {
		globals = append(globals, optionRow(o))
	}
	pages["index.md"] = generatedNote + "# CLI\n\n" +
		"`barn <command> --help` prints the same details as these pages.\n\n" +
		"## Commands\n\n" + commands.String() +
		"## Global options\n\n" + docgen.Table(globals) + "\n" +
		"`--json` and `--config` go before or after the command.\n\n" + cliConventions +
		docgen.Table([][]string{
			{"Code", "Meaning"},
			{"0", "Success"},
			{"1", "An [error](../errors.md), printed on stderr as `barn: E### <message>`"},
			{"2", "Bad arguments"},
			{"130", "Escape or Ctrl-C in the [picker](#picking-from-a-list)"},
		})
	return pages
}

// sidebar is the CLI reference's part of the docs nav: the overview, then each group's command pages.
func sidebar() string {
	_, subs := buildParsers(nil)
	lines := []string{"- Overview: reference/cli/index.md"}
	for _, group := range cliGroups {
		lines = append(lines, "- "+group.name+":")
		for _, word := range group.commands {
			for _, s := range commandSections(find(subs, word)) {
				lines = append(lines, "    - barn "+s.command+": reference/cli/"+s.file())
			}
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

func commandSections(p *parser) []cliSection {
	common := func(o *option) bool { return o.flags[0] == "-h" || o.flags[0] == "--json" || o.flags[0] == "--config" }
	for _, ps := range p.pos {
		if len(actions(ps)) == 0 {
			continue
		}
		var out []cliSection
		for _, c := range actions(ps) {
			s := cliSection{command: p.command() + " " + c.value, title: "`barn " + p.command() + " " + c.value + "`", summary: c.help}
			parts := []string{"barn " + p.command() + " " + c.value, c.usage}
			for _, o := range p.opts {
				if !common(o) && (len(o.only) == 0 || contains(o.only, c.value)) {
					parts = append(parts, synopsisOption(o))
					s.opts = append(s.opts, optionRow(o))
				}
			}
			s.synopsis = strings.Join(parts, " ")
			s.body, s.sections = splitSections(descriptions[p.command()+" "+c.value])
			out = append(out, s)
		}
		return out
	}
	s := cliSection{command: p.command(), title: "`barn " + p.command() + "`", summary: p.help}
	if p.command() == defaultCommand {
		s.title += " (`barn`)"
	}
	parts := []string{"barn " + p.command()}
	for _, ps := range p.pos {
		arg := "<" + ps.name + ">"
		switch ps.nargs {
		case "?":
			parts = append(parts, "["+arg+"]")
		case "*":
			parts = append(parts, "["+arg+"...]")
		default:
			parts = append(parts, arg)
		}
		s.args = append(s.args, []string{"`" + arg + "`", cell(ps.help)})
	}
	for _, o := range p.opts {
		if !common(o) {
			parts = append(parts, synopsisOption(o))
			s.opts = append(s.opts, optionRow(o))
		}
	}
	if p.harness != "" {
		parts = append(parts, "[-- <args>]")
		s.args = append(s.args, []string{"`-- <args>`", cell(p.harness)})
	}
	s.synopsis = strings.Join(parts, " ")
	s.body, s.sections = splitSections(descriptions[p.command()])
	return []cliSection{s}
}

// file is the section's page in the reference: its command's words, joined by -.
func (s cliSection) file() string { return strings.ReplaceAll(s.command, " ", "-") + ".md" }

// subheading is a description's ### heading, which moves up a level on the command's own page.
var subheading = regexp.MustCompile(`(?m)^#(#{2,}) `)

func (s cliSection) markdown() string {
	var b strings.Builder
	b.WriteString("# " + s.title + "\n\n" + docgen.Code(sentence(s.summary)) + "\n\n```text\n" + s.synopsis + "\n```\n\n")
	if s.body != "" {
		b.WriteString(s.body + "\n\n")
	}
	if len(s.args) > 0 {
		b.WriteString(docgen.Table(append([][]string{{"Argument", "Description"}}, s.args...)) + "\n")
	}
	if len(s.opts) > 0 {
		b.WriteString(docgen.Table(append([][]string{{"Option", "Description"}}, s.opts...)) + "\n")
	}
	if s.sections != "" {
		b.WriteString(subheading.ReplaceAllString(s.sections, "$1 ") + "\n\n")
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

func synopsisOption(o *option) string {
	if !o.value {
		return "[" + o.flags[0] + "]"
	}
	meta := o.meta()
	if len(o.choices) > 0 {
		meta = strings.Join(o.choices, "|")
	}
	return "[" + o.flags[0] + " " + meta + "]"
}

// optionRow is an option's row in a table. A table cell can't hold a choice's |, so the choices go in its help.
func optionRow(o *option) []string {
	heads := make([]string, len(o.flags))
	for i, f := range o.flags {
		heads[i] = "`" + f + "`"
	}
	help := cell(o.help)
	if o.value {
		meta := o.meta()
		if len(o.choices) > 0 {
			meta = strings.ToUpper(strings.TrimLeft(o.flags[len(o.flags)-1], "-"))
			quoted := make([]string, len(o.choices))
			for i, c := range o.choices {
				quoted[i] = "`" + c + "`"
			}
			help += ": " + strings.Join(quoted[:len(quoted)-1], ", ") + " or " + quoted[len(quoted)-1]
		}
		heads[len(heads)-1] = "`" + o.flags[len(o.flags)-1] + " " + meta + "`"
	}
	return []string{strings.Join(heads, ", "), help}
}

// cell is a help line as a table cell: a capital first letter, code in code, no full stop.
func cell(help string) string { return strings.TrimSuffix(docgen.Code(sentence(help)), ".") }
