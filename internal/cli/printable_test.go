package cli

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/commands"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/testutil"
)

func TestPrintableReplacesControlCharacters(t *testing.T) {
	for in, want := range map[string]string{
		"plain text\twith tab\nand newline":        "plain text\twith tab\nand newline",
		"evil\x1b]0;TITLE\x07end":                  "evil?]0;TITLE?end",
		"cr\rnul\x00del\x7f":                       "cr?nul?del?",
		"c1 \u009b31m and \u0085":                  "c1 ?31m and ?",
		"raw c1 \x9b31m":                           "raw c1 ?31m",
		"accents é ü and emoji 🐄":                  "accents é ü and emoji 🐄",
		"bad utf8 \xff\xfe kept":                   "bad utf8 \xff\xfe kept",
		"crlf line\r\nnext\r\n":                    "crlf line\r\nnext\r\n",
		"lone cr\r and cr at the end\r":            "lone cr? and cr at the end?",
		"bidi \u202aa\u202bb\u202cc\u202dd\u202ee": "bidi ?a?b?c?d?e",
		"isolates \u2066a\u2067b\u2068c\u2069":     "isolates ?a?b?c?",
		"near bidi \u2029\u2065\u206a kept":        "near bidi \u2029\u2065\u206a kept",
	} {
		var b bytes.Buffer
		n, err := (&printable{w: &b}).Write([]byte(in))
		if err != nil || n != len(in) || b.String() != want {
			t.Errorf("%q: got %q %d %v", in, b.String(), n, err)
		}
	}
}

func TestHumanOutputHasNoControlCharactersButJSONKeepsThem(t *testing.T) {
	testutil.Isolated(t)
	emptyTasks(t)
	const name = "evil\x1b]0;PWNED\x07\u009b"
	replace(t, "list", func(args *commands.Args) (int, error) {
		fmt.Fprintf(args.Stderr, "handler said %s\n", name)
		errs.Warn("session " + name)
		return commands.Reply(args, model.NewDict("name", name), "name "+name), nil
	})
	code, out, errOut := call("list")
	if code != 0 || out != "name evil?]0;PWNED??\n" {
		t.Errorf("got %d %q", code, out)
	}
	if errOut != "handler said evil?]0;PWNED??\nbarn: warning: session evil?]0;PWNED??\n" {
		t.Errorf("stderr %q", errOut)
	}
	code, out, errOut = call("list", "--json")
	if code != 0 || jsonOf(t, out).Get("name") != name || !strings.Contains(out, `\u001b`) {
		t.Errorf("got %d %q", code, out)
	}
	if strings.ContainsAny(errOut, "\x1b\x07") {
		t.Errorf("stderr %q", errOut)
	}
}

// barn cd's path is read by shell functions when stdout isn't a terminal, so it goes out as it is; to a
// terminal it is cleaned like any human text.
func TestCdPrintsTheRawPathUnlessStdoutIsATerminal(t *testing.T) {
	testutil.Isolated(t)
	emptyTasks(t)
	const path = "/tmp/odd\x1bname"
	replace(t, "cd", func(args *commands.Args) (int, error) {
		return commands.Reply(args, model.NewDict("path", path), path), nil
	})
	if code, out, _ := call("cd", "x"); code != 0 || out != path+"\n" {
		t.Errorf("piped: %d %q", code, out)
	}
	old := isTerminal
	isTerminal = func(io.Writer) bool { return true }
	t.Cleanup(func() { isTerminal = old })
	if code, out, _ := call("cd", "x"); code != 0 || out != "/tmp/odd?name\n" {
		t.Errorf("terminal: %d %q", code, out)
	}
}
