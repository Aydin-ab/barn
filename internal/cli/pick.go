package cli

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Aydin-ab/barn/internal/commands"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/run"
)

// outcome is what became of a command line with arguments missing.
type outcome int

const (
	refused outcome = iota // a usage error
	picked                 // every argument is there now: run the command
	stopped                // cancelled, or nothing to pick: exit
)

// onTerminal is whether someone can pick: stdin and stderr are terminals. stdout may be captured, as in
// cd "$(barn cd)", since fzf draws on the terminal itself.
var onTerminal = func(stdin io.Reader, stderr io.Writer) bool {
	in, inOK := stdin.(*os.File)
	out, outOK := stderr.(*os.File)
	return inOK && outOK && isTTY(in.Fd()) && isTTY(out.Fd())
}

// pickMissing asks in fzf for the arguments that bad says argv lacks, among the values a tab offers for them, and
// fills a. It refuses when it can't ask, when one has no live values, and when argv has another mistake.
func pickMissing(a *commands.Args, argv, harnessArgs []string, bad *usageError, stdin io.Reader, stderr io.Writer) (int, outcome) {
	if len(bad.missing) == 0 || a.JSON || !onTerminal(stdin, stderr) {
		return 0, refused
	}
	if len(harnessArgs) > 0 && !takesArgs(bad.p.command(), a.Start) {
		return 0, refused
	}
	fzf, err := exec.LookPath("fzf")
	if err != nil {
		return 0, refused
	}
	whole := append([]string{}, argv...)
	for range bad.missing {
		whole = append(whole, "x")
	}
	filled := commands.Args{Stdin: a.Stdin, Stdout: a.Stdout, Stderr: a.Stderr}
	if done, other := parse(&filled, whole, io.Discard); done || other != nil {
		return 0, refused
	}
	main, subs := buildParsers(io.Discard)
	_, l, _ := readLine(main, subs, argv)
	l.configPath = filled.Config // as given: the shell has expanded it already
	for _, ps := range bad.missing {
		found := l.offered(ps)
		if l.none == "" {
			return 0, refused
		}
		if l.err != nil {
			var e *errs.Error
			if !errors.As(l.err, &e) {
				e = errs.New("E000", l.err.Error())
			}
			return fail(a, errs.Stderr, e), stopped
		}
		if found == "" {
			io.WriteString(errs.Stderr, l.none+"\n")
			return 1, stopped
		}
		value, code := l.choose(fzf, ps, found)
		if code != 0 {
			return code, stopped
		}
		if value == "" {
			return 0, refused
		}
		ps.set(&filled, []string{value})
		l.args = append(l.args, value)
	}
	*a = filled
	return 0, picked
}

// offered is the listing of ps's values, "" when there are none.
func (l *line) offered(ps *positional) string {
	old := errs.Stderr
	errs.Stderr = io.Discard
	defer func() { errs.Stderr = old }()
	l.none = ""
	found, _ := ps.values(l)
	return listing(found)
}

// choose asks for one of the lines in found. The code is 130 when nothing was chosen; the value is "" when fzf
// failed, which it says itself.
func (l *line) choose(fzf string, ps *positional, found string) (value string, code int) {
	widest := 0
	for _, row := range strings.Split(found, "\n") {
		v, _, _ := strings.Cut(row, "\t")
		widest = max(widest, utf8.RuneCountInString(v))
	}
	sh := "/bin/sh"
	env := map[string]*string{"SHELL": &sh}
	preview := ""
	if ps.name == "task" {
		preview = l.preview(env)
	}
	// The --no options undo what a user's FZF_DEFAULT_OPTS may hold: one line comes back, and only once someone chose
	// it. fzf runs the preview in $SHELL, whose quoting may not be sh's.
	done := run.SubprocessRunner{}.Pick([]string{fzf,
		"--no-multi", "--no-select-1", "--no-exit-0", "--no-print-query", "--no-expect", "--no-read0", "--no-print0",
		"--query=", "--delimiter=\t", "--tabstop=" + strconv.Itoa(widest+2),
		"--prompt=" + strings.Join(append([]string{"barn", l.command}, l.args...), " ") + "> ",
		"--preview=" + preview, "--preview-window=wrap",
	}, run.Options{Stdin: &found, Env: env})
	switch code := done.Returncode; {
	case code == 1 || code == 130 || code < 0: // enter with no match, escape or Ctrl-C, or a signal
		return "", 130
	case code != 0:
		if done.Stderr != "" { // it didn't start
			errs.Warn("fzf: " + done.Stderr)
		}
		return "", 0
	}
	for _, row := range strings.SplitAfter(found, "\n") {
		if row != "" && row == done.Stdout {
			value, _, _ = strings.Cut(row, "\t")
		}
	}
	return value, 0
}

// preview is the command that shows fzf's current task: this barn's show, with the same config. "" when Barn can't
// tell where it is. fzf fills in {}, {1} and {q} wherever they are in the command, so both paths, which may hold
// them, go in env instead.
func (l *line) preview(env map[string]*string) string {
	self, err := os.Executable()
	if err != nil || !filepath.IsAbs(self) {
		return ""
	}
	env["BARN_PICK_BIN"] = &self
	if l.configPath == "" {
		return `"$BARN_PICK_BIN" show {1}`
	}
	env["BARN_PICK_CONFIG"] = &l.configPath
	return `"$BARN_PICK_BIN" --config="$BARN_PICK_CONFIG" show {1}`
}
