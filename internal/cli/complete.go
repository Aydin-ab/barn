package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/lifecycle"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/render"
	"github.com/Aydin-ab/barn/internal/store"
)

// completeCommand is the hidden command the shell scripts call on every tab, with the words after barn. The last
// word is the one under the cursor.
const completeCommand = "__complete"

// directive tells the shell what to complete besides the candidates.
type directive int

const (
	files directive = 1 << iota
	folders
)

// candidate is one completion: the whole word to put under the cursor, and a line about it.
type candidate struct {
	value string
	about string
}

// completer gives the candidates for a value on line l. It only reads files.
type completer func(l *line) ([]candidate, directive)

// line is what the words before the cursor say.
type line struct {
	command    string          // the command, not its alias
	args       []string        // the command's positionals so far
	given      map[string]bool // the options so far, by name
	configPath string          // the last --config
	cfg        *config.Config
	loaded     bool
	err        error  // why the live values couldn't be read
	none       string // what to say when there are no live values; a completer without live values leaves it ""
}

// complete prints the candidates for the last of words, one "value<TAB>description" line each, then ":" and the
// directive. The shell matches them to what's typed, by its own rules. It always returns 0 and prints no error:
// what it can't read, it leaves out.
func complete(words []string, stdout io.Writer) int {
	old := errs.Stderr
	errs.Stderr = io.Discard
	defer func() { errs.Stderr = old }()
	found, more := candidates(words)
	var text strings.Builder
	text.WriteString(listing(found))
	fmt.Fprintf(&text, ":%d\n", more)
	io.WriteString(stdout, text.String())
	return 0
}

// listing is the candidates as text, one "value<TAB>description" line each, without those that don't fit on a line.
func listing(found []candidate) string {
	var text strings.Builder
	for _, c := range found {
		if oneWord(c.value) {
			about, _, _ := strings.Cut(strings.TrimSpace(c.about), "\n")
			fmt.Fprintf(&printable{w: &text}, "%s\t%s\n", c.value, strings.ReplaceAll(about, "\t", " "))
		}
	}
	return text.String()
}

// oneWord is whether v can go on a line as it is: a folder's name may hold a line break or a control character.
func oneWord(v string) bool {
	return utf8.ValidString(v) && !strings.ContainsFunc(v, func(r rune) bool {
		return r < 0x20 || r >= 0x7f && r <= 0x9f || render.Bidi(r)
	})
}

func candidates(words []string) (found []candidate, more directive) {
	defer func() {
		if recover() != nil { // an ambiguous option, say
			found, more = nil, 0
		}
	}()
	word := ""
	if n := len(words); n > 0 {
		words, word = words[:n-1], words[n-1]
	}
	dashes := slices.Index(words, "--")
	if dashes >= 0 {
		words = words[:dashes]
	}
	main, subs := buildParsers(io.Discard)
	p, l, pending := readLine(main, subs, words)
	if p == nil {
		return nil, 0
	}
	name, _, hasValue := strings.Cut(word, "=")
	switch {
	case dashes >= 0:
		if takesArgs(l.command, l.given["--start"]) {
			return nil, files
		}
		return nil, 0
	case pending != nil:
		return pending.values(l)
	case strings.HasPrefix(word, "-") && hasValue:
		o, _, _, _, _ := p.lookup(name)
		if o == nil || !o.value {
			return nil, 0
		}
		found, more = o.values(l)
		for i := range found {
			found[i].value = name + "=" + found[i].value
		}
		return found, more
	case strings.HasPrefix(word, "-"):
		return p.optionsLeft(l), 0
	case p == main:
		for _, sub := range subs {
			for _, name := range append([]string{sub.command()}, sub.aliases...) {
				found = append(found, candidate{name, sub.help})
			}
		}
		return found, 0
	case len(l.args) < len(p.pos):
		return p.pos[len(l.args)].values(l)
	case len(p.pos) > 0 && p.pos[len(p.pos)-1].nargs == "*":
		return p.pos[len(p.pos)-1].values(l)
	}
	return nil, 0
}

// readLine reads words: the parser of the command they name, main without one, or nil when there's no such command;
// the line; and the option at their end whose value comes next.
func readLine(main *parser, subs []*parser, words []string) (p *parser, l *line, pending *option) {
	l = &line{given: map[string]bool{}}
	pending, rest := l.read(main, words)
	if len(rest) == 0 {
		return main, l, pending
	}
	if p = find(subs, rest[0]); p == nil {
		return nil, l, nil
	}
	l.command = p.command()
	for rest = rest[1:]; len(rest) > 0; {
		if pending, rest = l.read(p, rest); len(rest) > 0 {
			l.args = append(l.args, rest[0])
			rest = rest[1:]
		}
	}
	return p, l, pending
}

// read notes the options of p that words start with. It returns the words from the first that isn't one on, or, when
// words end with an option whose value comes next, that option.
func (l *line) read(p *parser, words []string) (pending *option, rest []string) {
	for i := 0; i < len(words); i++ {
		o, _, v, has, isOpt := p.lookup(words[i])
		if !isOpt {
			return nil, words[i:]
		}
		if o == nil {
			continue
		}
		l.given[o.name()] = true
		if o.value && !has {
			if i+1 == len(words) {
				return o, nil
			}
			if _, _, _, _, next := p.lookup(words[i+1]); next {
				continue
			}
			i++
			v = words[i]
		}
		if o.name() == "--config" {
			l.configPath = expandVars(v)
		}
	}
	return nil, nil
}

var shellVar = regexp.MustCompile(`\$(?:([A-Za-z_]\w*)|\{([A-Za-z_]\w*)\})`)

// expandVars fills in $VAR and ${VAR} from the environment, one that isn't set as empty: on a tab, the shell hands
// over the word before it does that itself. Loading the config expands ~.
func expandVars(word string) string {
	return shellVar.ReplaceAllStringFunc(word, func(m string) string { return os.Getenv(strings.Trim(m, "${}")) })
}

func (p *parser) optionsLeft(l *line) []candidate {
	var out []candidate
	for _, o := range p.opts {
		if l.given[o.name()] && !o.repeat {
			continue
		}
		for _, f := range o.flags {
			out = append(out, candidate{f, o.help})
		}
	}
	return out
}

func (o *option) values(l *line) ([]candidate, directive) {
	var out []candidate
	for _, c := range o.choices {
		out = append(out, candidate{value: c})
	}
	if out != nil || o.complete == nil {
		return out, 0
	}
	return o.complete(l)
}

func (ps *positional) values(l *line) ([]candidate, directive) {
	var out []candidate
	for _, c := range ps.choices {
		out = append(out, candidate{c.value, c.help})
	}
	if out != nil || ps.complete == nil {
		return out, 0
	}
	return ps.complete(l)
}

// config is the config the command would read, or nil when it can't be read.
func (l *line) config() *config.Config {
	if !l.loaded {
		l.loaded = true
		if cfg, err := config.LoadConfig(l.configPath, nil); err != nil {
			l.err = err
		} else {
			l.cfg = cfg
		}
	}
	return l.cfg
}

// nothing is for free text, numbers and times.
func nothing(*line) ([]candidate, directive) { return nil, 0 }

func anyFile(*line) ([]candidate, directive) { return nil, files }

func anyFolder(*line) ([]candidate, directive) { return nil, folders }

// taskNames are the tasks in the statuses the command takes.
func taskNames(l *line) ([]candidate, directive) {
	return l.tasks(lifecycle.TaskStatuses[l.command], true), 0
}

// taskFolders is taskNames with the folders that have no TASK.md, which barn rm can delete.
func taskFolders(l *line) ([]candidate, directive) {
	return l.tasks(lifecycle.TaskStatuses[l.command], false), 0
}

func tasksIn(statuses ...model.Status) completer {
	return func(l *line) ([]candidate, directive) { return l.tasks(statuses, true), 0 }
}

func (l *line) tasks(statuses []model.Status, withFile bool) []candidate {
	l.none = "No tasks."
	if len(statuses) > 0 {
		labels := make([]string, len(statuses))
		for i, s := range statuses {
			labels[i] = s.Label()
		}
		l.none = "No tasks " + strings.Join(labels, " or ") + "."
	}
	cfg := l.config()
	if cfg == nil {
		return nil
	}
	st := store.NewTaskStore(cfg.TasksDir, cfg.StateDir)
	paths, err := st.Folders(statuses)
	if err != nil {
		l.err = err
		return nil
	}
	var out []candidate
	for _, path := range paths {
		if withFile {
			if info, err := os.Stat(filepath.Join(path, store.TaskFile)); err != nil || !info.Mode().IsRegular() {
				continue
			}
		}
		out = append(out, candidate{filepath.Base(path), st.StatusOf(path).Label()})
	}
	return out
}

// taskSessions are the sessions of the task named earlier on the line, as barn show lists them.
func taskSessions(l *line) ([]candidate, directive) {
	l.none = "No sessions."
	cfg := l.config()
	if len(l.args) == 0 || cfg == nil {
		return nil, 0
	}
	task, err := store.NewTaskStore(cfg.TasksDir, cfg.StateDir).Find(l.args[0])
	if err != nil {
		return nil, 0
	}
	var out []candidate
	for _, ref := range task.State.Sessions {
		var about []string
		if !ref.StartedAt.IsZero() {
			about = append(about, ref.StartedAt.Format("2006-01-02 15:04"))
		}
		if about = append(about, ref.On()); ref.Ended != "" {
			about = append(about, ref.Ended)
		}
		out = append(out, candidate{ref.ID, strings.Join(about, ", ")})
	}
	return out, 0
}

func accountNames(l *line) ([]candidate, directive) {
	l.none = "No accounts."
	cfg := l.config()
	if cfg == nil {
		return nil, 0
	}
	var out []candidate
	for _, a := range cfg.AllAccounts() {
		about := render.Tilde(a.ConfigDir)
		if a.On() == cfg.DefaultOn {
			about += " (default)"
		}
		out = append(out, candidate{a.On(), about})
	}
	return out, 0
}

func recipeNames(l *line) ([]candidate, directive) {
	l.none = "No recipes."
	cfg := l.config()
	if cfg == nil {
		return nil, 0
	}
	var out []candidate
	for _, name := range cfg.FoundRecipes() {
		about := ""
		if r, err := cfg.LoadRecipe(name, "completion"); err == nil {
			about = r.Description
		}
		out = append(out, candidate{name, about})
	}
	return out, 0
}

// viewNames are the views there are, each with its description.
func viewNames(l *line) ([]candidate, directive) {
	l.none = "No views."
	cfg := l.config()
	if cfg == nil {
		return nil, 0
	}
	var out []candidate
	for _, name := range cfg.FoundViews() {
		about := ""
		if v, err := cfg.LoadView(name, "completion"); err == nil {
			about = v.Description
		}
		out = append(out, candidate{name, about})
	}
	return out, 0
}

// varKeys are --var's keys, the ones the config and the recipes declare, each with = after it.
func varKeys(l *line) ([]candidate, directive) {
	cfg := l.config()
	if cfg == nil {
		return nil, 0
	}
	var out []candidate
	for _, v := range cfg.DeclaredVars() {
		out = append(out, candidate{v.Name + "=", v.Description})
	}
	return out, 0
}

// shownRecipe is barn recipe's name, which only show takes.
func shownRecipe(l *line) ([]candidate, directive) {
	if !slices.Equal(l.args, []string{"show"}) {
		return nil, 0
	}
	return recipeNames(l)
}

// cookbookArg offers the cookbooks for barn cookbook update, each once, and for rm's one name.
func cookbookArg(l *line) ([]candidate, directive) {
	if len(l.args) == 0 || l.args[0] != "update" && (l.args[0] != "rm" || len(l.args) > 1) {
		return nil, 0
	}
	l.none = "No cookbooks."
	cfg := l.config()
	if cfg == nil {
		return nil, 0
	}
	var out []candidate
	for _, name := range cfg.Cookbooks() {
		if !slices.Contains(l.args[1:], name) {
			out = append(out, candidate{value: name})
		}
	}
	return out, 0
}

func eventKinds(*line) ([]candidate, directive) {
	var out []candidate
	for _, kind := range config.EventKinds() {
		out = append(out, candidate{value: kind})
	}
	return out, 0
}
