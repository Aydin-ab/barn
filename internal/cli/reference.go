package cli

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// cliPage is one page of the CLI reference: its file, title and intro, then its commands in order.
type cliPage struct {
	file, title, intro string
	commands           []string
}

var cliPages = []cliPage{
	{"tasks.md", "Task commands", "A [task](../config/tasks.md) is a folder in your [tasks folder](../files.md#your-tasks-folder) that holds a `TASK.md`.",
		[]string{"new", "list", "show", "cd", "remove"}},
	{"sessions.md", "Session commands", "A [session](../../explanation/what-barn-is.md#barn-and-the-harness) is one run of an agent on a task, in a harness.",
		[]string{"start", "attach", "switch", "finish", "reopen", "restore", "reset"}},
	{"status.md", "Status and usage commands", "", []string{"status", "accounts", "events", "watch"}},
	{"recipes.md", "Recipe and cookbook commands", "A [recipe](../config/recipes.md) is a folder with a `recipe.toml`. A [cookbook](../../cookbooks.md) is a git repository of recipes and views.",
		[]string{"recipe", "cookbook"}},
	{"setup.md", "Setup commands", "", []string{"init", "doctor", "config", "completion"}},
}

const generatedNote = "<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->\n\n"

const cliConventions = `## Picking from a list

Leave out a required ` + "`<task>`" + ` and Barn lets you pick it from a list with [fzf](https://github.com/junegunn/fzf). You can also pick the account for ` + "`barn switch`" + ` and the name for ` + "`barn recipe show`" + `.

The list holds only what fits the command, such as the tasks *in progress* for ` + "`barn finish`" + `. Each task's ` + "`barn show`" + ` output appears beside it.

The picker needs ` + "`fzf`" + ` and a terminal. It works inside ` + "`cd \"$(barn cd)\"`" + ` but never opens with ` + "`--json`" + `.

## Output styling

Barn drops bold and dim text when output doesn't go to a terminal. ` + "`--json`" + `, ` + "`TERM=dumb`" + ` and the [` + "`NO_COLOR`" + `](https://no-color.org) variable drop it too.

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
				commands = append(commands, []string{"[" + s.title + "](" + page.file + "#" + anchor(s.title) + ")", cell(s.summary)})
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
		"Each action is a subcommand of `barn`, such as `barn start`. `barn <command> --help` prints the same details as these pages.\n\n" +
		"## Commands\n\n" + table(commands) + "\n" +
		"## Global options\n\n" + table(globals) + "\n" +
		"`--json` and `--config` go before or after the command.\n\n" + cliConventions +
		table([][]string{
			{"Code", "Meaning"},
			{"0", "Success"},
			{"1", "An error, printed on stderr as `barn: E### <message>`. See [Errors](../errors.md)"},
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
	b.WriteString("## " + s.title + "\n\n" + codeWords(sentence(s.summary)) + "\n\n```text\n" + s.synopsis + "\n```\n\n")
	if s.body != "" {
		b.WriteString(s.body + "\n\n")
	}
	if len(s.args) > 0 {
		b.WriteString(table(append([][]string{{"Argument", "Description"}}, s.args...)) + "\n")
	}
	if len(s.opts) > 0 {
		b.WriteString(table(append([][]string{{"Option", "Description"}}, s.opts...)) + "\n")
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

// codeWord matches what a help line names in code: options, variables, snake_case names, files and accounts.
var codeWord = regexp.MustCompile(`--[a-z][a-z-]*|\$[A-Z][A-Z_]*|\b[A-Z][A-Z0-9]*_[A-Z0-9_]+\b|\b[a-z]+(?:_[a-z]+)+\b|\b[A-Za-z]+\.(?:md|toml)\b|\b[a-z-]+:[a-z-]+\b`)

func codeWords(s string) string { return codeWord.ReplaceAllString(s, "`$0`") }

// cell is a help line as a table cell: a capital first letter, code in code, no full stop.
func cell(help string) string { return strings.TrimSuffix(codeWords(sentence(help)), ".") }

var (
	slugDrop  = regexp.MustCompile(`[^\w\s-]`)
	slugSpace = regexp.MustCompile(`[-\s]+`)
)

// anchor is the id the docs build gives a heading, as Python-Markdown's toc slugify makes it.
func anchor(title string) string {
	s := strings.ToLower(strings.TrimSpace(slugDrop.ReplaceAllString(title, "")))
	return slugSpace.ReplaceAllString(s, "-")
}

// table renders rows as a Markdown table, the first row its header, each column padded to its widest cell.
func table(rows [][]string) string {
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, c := range row {
			widths[i] = max(widths[i], utf8.RuneCountInString(c))
		}
	}
	var b strings.Builder
	line := func(cells []string) {
		b.WriteString("|")
		for i, c := range cells {
			b.WriteString(" " + c + strings.Repeat(" ", widths[i]-utf8.RuneCountInString(c)) + " |")
		}
		b.WriteString("\n")
	}
	line(rows[0])
	rule := make([]string, len(widths))
	for i, w := range widths {
		rule[i] = strings.Repeat("-", w)
	}
	line(rule)
	for _, row := range rows[1:] {
		line(row)
	}
	return b.String()
}
