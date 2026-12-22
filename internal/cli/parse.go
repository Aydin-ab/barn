package cli

import (
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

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
	complete completer // what a tab offers for its value; an option with choices offers those
	gone     string    // the usage error for an option that was renamed or removed; help and usage leave it out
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

// allowed is one of the only values a positional takes, with its help line.
type allowed struct {
	value string
	help  string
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
		if o.gone != "" {
			continue
		}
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

func (p *parser) printHelp(w io.Writer) {
	fmt.Fprintln(w, p.usage())
	if p.help != "" {
		fmt.Fprintf(w, "\n%s\n", p.help)
	}
	if len(p.subs) > 0 {
		fmt.Fprintln(w, "\ncommands:")
		for _, sub := range p.subs {
			head := strings.TrimPrefix(sub.prog, p.prog+" ")
			if len(sub.aliases) > 0 {
				head += " (" + strings.Join(sub.aliases, ", ") + ")"
			}
			fmt.Fprintf(w, "  %-22s %s\n", head, sub.help)
		}
	}
	if len(p.pos) > 0 || p.harness != "" {
		fmt.Fprintln(w, "\npositional arguments:")
		for _, ps := range p.pos {
			fmt.Fprintf(w, "  %-22s %s\n", ps.name, ps.help)
		}
		if p.harness != "" {
			fmt.Fprintf(w, "  %-22s %s\n", "-- <args>", p.harness)
		}
	}
	fmt.Fprintln(w, "\noptions:")
	for _, o := range p.opts {
		if o.gone != "" {
			continue
		}
		head := strings.Join(o.flags, ", ")
		if o.value {
			head += " " + o.meta()
		}
		fmt.Fprintf(w, "  %-22s %s\n", head, o.help)
	}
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
				if o.gone == "" && strings.HasPrefix(f, "--") && strings.HasPrefix(f, name) {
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
			if o.gone != "" {
				p.fail("%s", o.gone)
			}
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
