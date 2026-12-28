package cli

import (
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Aydin-ab/barn/internal/commands"
)

// The parser follows Python 3.12's argparse, which barn used: options before or after positionals, unique
// prefixes of long options, -n5 and --due=x, a negative number taken as a value, and its rules for matching
// positionals in chunks between options.

type option struct {
	flags    []string
	metavar  string
	value    bool
	choices  []string
	repeat   bool      // it may be given more than once
	only     []string  // the actions it goes with, when its command takes one
	complete completer // what a tab offers for its value; an option with choices offers those
	help     string
	set      func(a *commands.Args, v string) error
}

type positional struct {
	name     string
	nargs    string // "", "?" or "*"
	help     string
	choices  []allowed
	complete completer // what a tab offers for it; one with choices offers those
	set      func(a *commands.Args, vs []string)
}

// allowed is one of the only values a positional takes, with its help line. An action, such as cookbook's add,
// also has the usage of the arguments after it.
type allowed struct {
	value string
	help  string
	usage string
}

type parser struct {
	out     io.Writer
	prog    string
	tail    string
	help    string
	aliases []string
	opts    []*option
	pos     []*positional
	harness string
	subs    []*parser
	given   []*option // the options parse applied, in order
}

// usageError is argparse's error: a usage line and "prog: error: message", exit 2.
type usageError struct {
	p       *parser
	message string
	missing []*positional // the required arguments left out, when that's the error
}

func (e *usageError) print(w io.Writer) {
	fmt.Fprintln(w, e.p.usage())
	fmt.Fprintf(w, "%s: error: %s\n", e.p.prog, e.message)
}

// exit is a clean early exit: --version or --help printed, exit 0.
type exit struct{}

func (o *option) name() string { return strings.Join(o.flags, "/") }

func (p *parser) usage() string {
	parts := []string{"usage: " + p.prog}
	for _, o := range p.opts {
		s := o.flags[0]
		if o.value {
			s += " " + o.meta()
		}
		parts = append(parts, "["+s+"]")
	}
	for _, ps := range p.pos {
		switch ps.nargs {
		case "?":
			parts = append(parts, "["+ps.name+"]")
		case "*":
			parts = append(parts, "["+ps.name+" ...]")
		default:
			parts = append(parts, ps.name)
		}
	}
	if p.tail != "" {
		parts = append(parts, p.tail)
	}
	if p.harness != "" {
		parts = append(parts, "[-- <args>]")
	}
	return strings.Join(parts, " ")
}

func (o *option) meta() string {
	if len(o.choices) > 0 {
		return "{" + strings.Join(o.choices, ",") + "}"
	}
	if o.metavar != "" {
		return o.metavar
	}
	return strings.ToUpper(strings.ReplaceAll(strings.TrimLeft(o.flags[len(o.flags)-1], "-"), "-", "_"))
}

// helpWidth is the width --help wraps to, and helpColumn the column its help lines start at.
const (
	helpWidth  = 80
	helpColumn = 25
)

// printHelp prints the summary and description after the usage line, then the arguments and options, then the
// description's sections and each action's description.
func (p *parser) printHelp(w io.Writer) {
	fmt.Fprintln(w, p.usage())
	if p.help != "" {
		fmt.Fprintf(w, "\n%s\n", sentence(p.help))
	}
	body, sections := splitSections(descriptions[p.command()])
	if body != "" {
		fmt.Fprintf(w, "\n%s\n", strings.Join(wrapMarkdown(body, helpWidth), "\n"))
	}
	for _, group := range commandGroups(p.subs) {
		fmt.Fprintf(w, "\n%s:\n", group.title)
		for _, sub := range group.subs {
			head := strings.TrimPrefix(sub.prog, p.prog+" ")
			if len(sub.aliases) > 0 {
				head += " (" + strings.Join(sub.aliases, ", ") + ")"
			}
			item(w, "  "+head, sub.help)
		}
	}
	if len(p.pos) > 0 || p.harness != "" {
		fmt.Fprintln(w, "\npositional arguments:")
		for _, ps := range p.pos {
			item(w, "  "+ps.name, ps.help)
			for _, c := range actions(ps) {
				item(w, "    "+c.value+" "+c.usage, c.help)
			}
		}
		if p.harness != "" {
			item(w, "  -- <args>", p.harness)
		}
	}
	fmt.Fprintln(w, "\noptions:")
	for _, o := range p.opts {
		head := strings.Join(o.flags, ", ")
		if o.value {
			head += " " + o.meta()
		}
		item(w, "  "+head, o.help)
	}
	if sections != "" {
		fmt.Fprintf(w, "\n%s\n", strings.Join(wrapMarkdown(sections, helpWidth), "\n"))
	}
	for _, ps := range p.pos {
		for _, c := range actions(ps) {
			fmt.Fprintf(w, "\n%s %s:\n", c.value, c.usage)
			for _, line := range wrapMarkdown(descriptions[p.command()+" "+c.value], helpWidth-2) {
				fmt.Fprintln(w, strings.TrimRight("  "+line, " "))
			}
		}
	}
}

// actions is the choices of ps when it's a command's action, such as cookbook's add, update and remove.
func actions(ps *positional) []allowed {
	if ps.name != "action" {
		return nil
	}
	return ps.choices
}

// item prints head with its help in the column after it, wrapped. A head too long for its column puts the help on
// the next line, as argparse does.
func item(w io.Writer, head, help string) {
	lines := wrapLine(help, helpWidth-helpColumn, "", "")
	pad := strings.Repeat(" ", helpColumn)
	switch {
	case len(lines) == 0:
		fmt.Fprintln(w, head)
		return
	case utf8.RuneCountInString(head) < helpColumn-1:
		fmt.Fprintf(w, "%s%s%s\n", head, pad[utf8.RuneCountInString(head):], lines[0])
		lines = lines[1:]
	default:
		fmt.Fprintln(w, head)
	}
	for _, line := range lines {
		fmt.Fprintln(w, pad+line)
	}
}

// sentence is a help line as a sentence: a capital first letter and a full stop.
func sentence(s string) string {
	if s == "" {
		return s
	}
	r, n := utf8.DecodeRuneInString(s)
	s = string(unicode.ToUpper(r)) + s[n:]
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

// splitSections cuts a description at its first "### " heading: the body comes before the arguments and options,
// the sections after them.
func splitSections(md string) (body, sections string) {
	if i := strings.Index(md, "\n### "); i >= 0 {
		return strings.TrimSpace(md[:i]), strings.TrimSpace(md[i:])
	}
	return strings.TrimSpace(md), ""
}

var (
	mdLink     = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	mdCode     = regexp.MustCompile("`([^`]*)`")
	mdEmphasis = regexp.MustCompile(`\*([^*\s][^*]*)\*`)
	codeMark   = regexp.MustCompile("\x00([0-9]+)\x00")
)

// plainInline drops a line's Markdown: a link keeps its words, and code and emphasis lose their marks.
func plainInline(s string) string {
	s = mdLink.ReplaceAllString(s, "$1")
	var code []string
	s = mdCode.ReplaceAllStringFunc(s, func(m string) string {
		code = append(code, m[1:len(m)-1])
		return "\x00" + strconv.Itoa(len(code)-1) + "\x00"
	})
	s = mdEmphasis.ReplaceAllString(s, "$1")
	return codeMark.ReplaceAllStringFunc(s, func(m string) string {
		i, _ := strconv.Atoi(strings.Trim(m, "\x00"))
		return code[i]
	})
}

// wrapMarkdown renders a description as plain text wrapped to width: paragraphs, "- " lists, "### " headings
// and fenced code, with a blank line between blocks.
func wrapMarkdown(md string, width int) []string {
	var out []string
	for i, block := range strings.Split(strings.TrimSpace(md), "\n\n") {
		if i > 0 {
			out = append(out, "")
		}
		lines := strings.Split(block, "\n")
		switch {
		case strings.HasPrefix(block, "```"):
			for _, line := range lines[1 : len(lines)-1] {
				out = append(out, "    "+line)
			}
		case strings.HasPrefix(block, "### "):
			out = append(out, strings.TrimPrefix(block, "### ")+":")
		case strings.HasPrefix(block, "- "):
			for _, line := range lines {
				out = append(out, wrapLine(plainInline(strings.TrimPrefix(line, "- ")), width, "  - ", "    ")...)
			}
		default:
			out = append(out, wrapLine(plainInline(strings.Join(lines, " ")), width, "", "")...)
		}
	}
	return out
}

// wrapLine fills words into lines of at most width, the first starting with first and the rest with rest.
func wrapLine(text string, width int, first, rest string) []string {
	var lines []string
	line, empty := first, true
	for _, word := range strings.Fields(text) {
		if !empty && utf8.RuneCountInString(line)+1+utf8.RuneCountInString(word) > width {
			lines = append(lines, line)
			line, empty = rest, true
		}
		if empty {
			line += word
		} else {
			line += " " + word
		}
		empty = false
	}
	if !empty {
		lines = append(lines, line)
	}
	return lines
}

func (p *parser) fail(format string, args ...any) {
	panic(usageError{p: p, message: fmt.Sprintf(format, args...)})
}

// require is the usage error for the required arguments left out.
func (p *parser) require(missing ...*positional) {
	names := make([]string, len(missing))
	for i, ps := range missing {
		names[i] = ps.name
	}
	panic(usageError{p, "the following arguments are required: " + strings.Join(names, ", "), missing})
}

var negativeNumber = regexp.MustCompile(`^-\d+$|^-\d*\.\d+$`)

// lookup finds the option arg names, as argparse's _parse_optional does. explicit is the value after "=" or
// after a short option's letter; has says whether there was one.
func (p *parser) lookup(arg string) (o *option, flag, explicit string, has bool, isOption bool) {
	if !strings.HasPrefix(arg, "-") || arg == "-" {
		return nil, "", "", false, false
	}
	if o := p.exact(arg); o != nil {
		return o, arg, "", false, true
	}
	if len(arg) == 1 {
		return nil, "", "", false, false
	}
	if name, value, ok := strings.Cut(arg, "="); ok {
		if o := p.exact(name); o != nil {
			return o, name, value, true, true
		}
	}
	if strings.HasPrefix(arg, "--") {
		name, value, hasValue := strings.Cut(arg, "=")
		var found []*option
		var flags []string
		for _, o := range p.opts {
			for _, f := range o.flags {
				if strings.HasPrefix(f, "--") && strings.HasPrefix(f, name) {
					found = append(found, o)
					flags = append(flags, f)
				}
			}
		}
		if len(found) > 1 {
			p.fail("ambiguous option: %s could match %s", name, strings.Join(flags, ", "))
		}
		if len(found) == 1 {
			return found[0], flags[0], value, hasValue, true
		}
	} else if o := p.exact(arg[:2]); o != nil {
		return o, arg[:2], strings.TrimPrefix(arg[2:], "="), true, true
	}
	if negativeNumber.MatchString(arg) || strings.Contains(arg, " ") {
		return nil, "", "", false, false
	}
	return nil, "", "", false, true
}

func (p *parser) exact(flag string) *option {
	for _, o := range p.opts {
		for _, f := range o.flags {
			if f == flag {
				return o
			}
		}
	}
	return nil
}

// parse fills a from args and returns the arguments it didn't recognise.
func (p *parser) parse(a *commands.Args, args []string) []string {
	pattern := make([]byte, len(args))
	last := -1
	for i, arg := range args {
		pattern[i] = 'A'
		if _, _, _, _, isOpt := p.lookup(arg); isOpt {
			pattern[i] = 'O'
			last = i
		}
	}
	pending := append([]*positional(nil), p.pos...)
	var extras []string
	var badChoice string

	consumePositionals := func(start int) int {
		counts := matchPartial(pending, string(pattern[start:]))
		for i, n := range counts {
			given := args[start : start+n]
			if badChoice == "" {
				badChoice = pending[i].badChoice(given)
			}
			pending[i].set(a, given)
			start += n
		}
		pending = pending[len(counts):]
		return start
	}
	consumeOptional := func(i int) int {
		o, flag, explicit, has, _ := p.lookup(args[i])
		if o == nil {
			extras = append(extras, args[i])
			return i + 1
		}
		for {
			if o.value {
				break
			}
			if !has {
				p.apply(a, o, "")
				return i + 1
			}
			if strings.HasPrefix(flag, "--") || len(flag) != 2 {
				p.fail("argument %s: ignored explicit argument '%s'", o.name(), explicit)
			}
			p.apply(a, o, "")
			next := p.exact("-" + explicit[:1])
			if next == nil {
				p.fail("argument %s: ignored explicit argument '%s'", o.name(), explicit)
			}
			o, flag, explicit = next, "-"+explicit[:1], explicit[1:]
			has = explicit != ""
			if next.value && !has {
				break
			}
		}
		if has {
			p.apply(a, o, explicit)
			return i + 1
		}
		if i+1 >= len(args) || pattern[i+1] != 'A' {
			p.fail("argument %s: expected one argument", o.name())
		}
		p.apply(a, o, args[i+1])
		return i + 2
	}

	start := 0
	for start <= last {
		next := start
		for pattern[next] != 'O' {
			next++
		}
		if start != next {
			if end := consumePositionals(start); end > start {
				start = end
				continue
			}
		}
		if pattern[start] != 'O' {
			extras = append(extras, args[start:next]...)
			start = next
		}
		start = consumeOptional(start)
	}
	stop := consumePositionals(start)
	extras = append(extras, args[stop:]...)

	var missing []*positional
	for _, ps := range pending {
		if ps.nargs == "" {
			missing = append(missing, ps)
		}
	}
	if len(missing) > 0 {
		p.require(missing...)
	}
	if badChoice != "" {
		p.fail("%s", badChoice)
	}
	return extras
}

// badChoice is the usage error for the first of vs that isn't one of ps's choices, or "".
func (ps *positional) badChoice(vs []string) string {
	if len(ps.choices) == 0 {
		return ""
	}
	known := make([]string, len(ps.choices))
	for i, c := range ps.choices {
		known[i] = c.value
	}
	for _, v := range vs {
		if !contains(known, v) {
			return fmt.Sprintf("argument %s: invalid choice: '%s' (choose from %s)", ps.name, v, strings.Join(known, ", "))
		}
	}
	return ""
}

func (p *parser) apply(a *commands.Args, o *option, v string) {
	p.given = append(p.given, o)
	if o.flags[0] == "-h" {
		p.printHelp(p.out)
		panic(exit{})
	}
	if len(o.choices) > 0 && !contains(o.choices, v) {
		p.fail("argument %s: invalid choice: '%s' (choose from %s)", o.name(), v, strings.Join(o.choices, ", "))
	}
	if err := o.set(a, v); err != nil {
		p.fail("argument %s: %s", o.name(), err)
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// matchPartial is argparse's _match_arguments_partial: as many positionals as the chunk of A's at the
// start of pattern can fill, the last ones dropped while they match nothing and an option follows.
func matchPartial(pending []*positional, pattern string) []int {
	for n := len(pending); n > 0; n-- {
		var re strings.Builder
		re.WriteString("^")
		for _, ps := range pending[:n] {
			re.WriteString("(A" + ps.nargs + ")")
		}
		m := regexp.MustCompile(re.String()).FindStringSubmatchIndex(pattern)
		if m == nil {
			continue
		}
		counts := make([]int, n)
		for i := range counts {
			counts[i] = m[2*i+3] - m[2*i+2]
		}
		if m[1] < len(pattern) && pattern[m[1]] == 'O' {
			for len(counts) > 0 && counts[len(counts)-1] == 0 {
				counts = counts[:len(counts)-1]
			}
		}
		return counts
	}
	return nil
}

func pyInt(v string) (int, error) {
	n, err := strconv.Atoi(strings.ReplaceAll(strings.TrimSpace(v), "_", ""))
	if err != nil || strings.HasPrefix(strings.TrimSpace(v), "_") || strings.Contains(v, "__") {
		return 0, fmt.Errorf("invalid int value: '%s'", v)
	}
	return n, nil
}
