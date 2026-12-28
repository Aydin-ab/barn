package cli

import (
	"strings"

	"github.com/Aydin-ab/barn/internal/docgen"
)

// cliPage is one page of the CLI reference: its file, title and intro, then its commands in order.
type cliPage struct {
	file, title, intro string
	commands           []string
}

// commandGroup is one page's commands, as barn --help lists them.
type commandGroup struct {
	title string
	subs  []*parser
}

// commandGroups splits commands by their reference page, in the pages' order, so barn --help and the
// reference always group them alike.
func commandGroups(subs []*parser) []commandGroup {
	byName := map[string]*parser{}
	for _, sub := range subs {
		byName[sub.command()] = sub
	}
	var groups []commandGroup
	for _, page := range cliPages {
		group := commandGroup{title: strings.ToLower(page.title)}
		for _, word := range page.commands {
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

var cliPages = []cliPage{
	{"setup.md", "Setup commands", "", []string{"init", "doctor", "config", "completion"}},
	{"tasks.md", "Task commands", "A [task](../../concepts/tasks.md) is a folder in your [tasks folder](../files.md#tasks-folder) that holds a `TASK.md`.",
		[]string{"new", "list", "show", "edit", "cd", "remove"}},
	{"sessions.md", "Session commands", "A [session](../../concepts/sessions.md) is one run of an agent on a task, in a harness.",
		[]string{"start", "attach", "switch", "restart", "finish", "reopen", "restore", "reset"}},
	{"status.md", "Status and usage commands", "", []string{"status", "accounts", "events", "watch"}},
	{"recipes.md", "Recipe and cookbook commands", "A [recipe](../../concepts/recipes.md) is a folder with a `recipe.toml`. A [cookbook](../../cookbooks.md) is a git repository of recipes and views.",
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
	title, summary, synopsis, body, sections string
	args, opts                               [][]string
}

// referencePages renders docs/pages/reference/cli from the parsers: the summaries, descriptions, arguments and
// options that --help prints.
func referencePages() map[string]string {
	main, subs := buildParsers(nil)
	pages := map[string]string{}
	commands := [][]string{{"Command", "Does"}}
	for _, page := range cliPages {
		var b strings.Builder
		b.WriteString(generatedNote + "# " + page.title + "\n\n")
		if page.intro != "" {
			b.WriteString(page.intro + "\n\n")
		}
		for _, word := range page.commands {
			for _, s := range commandSections(find(subs, word)) {
				commands = append(commands, []string{"[" + s.title + "](" + page.file + "#" + docgen.Anchor(s.title) + ")", cell(s.summary)})
				b.WriteString(s.markdown())
			}
		}
		pages[page.file] = strings.TrimRight(b.String(), "\n") + "\n"
	}
	globals := [][]string{{"Option", "Does"}}
	for _, o := range main.opts {
		globals = append(globals, optionRow(o))
	}
	pages["index.md"] = generatedNote + "# CLI\n\n" +
		"`barn <command> --help` prints the same details as these pages.\n\n" +
		"## Commands\n\n" + docgen.Table(commands) + "\n" +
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

func commandSections(p *parser) []cliSection {
	common := func(o *option) bool { return o.flags[0] == "-h" || o.flags[0] == "--json" || o.flags[0] == "--config" }
	for _, ps := range p.pos {
		if len(actions(ps)) == 0 {
			continue
		}
		var out []cliSection
		for _, c := range actions(ps) {
			s := cliSection{title: "`barn " + p.command() + " " + c.value + "`", summary: c.help}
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
	s := cliSection{title: "`barn " + p.command() + "`", summary: p.help}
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

func (s cliSection) markdown() string {
	var b strings.Builder
	b.WriteString("## " + s.title + "\n\n" + docgen.Code(sentence(s.summary)) + "\n\n```text\n" + s.synopsis + "\n```\n\n")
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
		b.WriteString(s.sections + "\n\n")
	}
	return b.String()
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
