// Package errs is the error catalog: every error Barn reports is an *Error with one of these codes.
package errs

import (
	"errors"
	"fmt"
	"strings"
)

// Catalog maps each code to its message template. New fills the {fields} in order.
var Catalog = map[string]string{
	"E000": "unexpected error: {problem}",
	"E001": "no task named {name}",
	"E002": "{name} matches several tasks: {matches}",
	"E003": "a task named {name} exists",
	"E004": "{name} is {status}, but this needs {needs}",
	"E005": "config: {problem} (in {path})",
	"E006": "no harness named {harness}",
	"E007": "no account {account} in config",
	"E008": "{account}: {problem}",
	"E009": "step {step} failed: {reason}",
	"E010": "{harness} can't {capability}",
	"E011": "{name}: {problem}",
	"E013": "{name} has no session",
	"E014": "launch on {account} failed: {reason}",
	"E015": "event log: {problem}",
	"E016": "barn watch is already running ({holder})",
	"E018": "cookbook {name}: {problem}",
	"E019": "sending to session {id} failed: {reason}",
	"E020": "EDITOR = {value} can't run: {problem}",
	"E021": "recipe {name}: {problem}",
}

// Fixes says how to fix each error, for the errors reference. Its links are relative to docs/pages/reference.
var Fixes = map[string]string{
	"E000": "It's a bug in Barn. Report it with the message",
	"E001": "Check the name with `barn list --all`",
	"E002": "Type more of the name",
	"E003": "Pick another name",
	"E004": "Use the command for that status, such as `barn finish` before `barn remove`",
	"E005": "Fix it with `barn config --edit`, then run `barn doctor`",
	"E006": "Use the name of a [supported harness](harnesses.md)",
	"E007": "Add the account to your [config](configuration.md#accountsharness)",
	"E008": "Install the harness, or sign in to the account",
	"E009": "Read the handler's reason in the message",
	"E010": "Do what the message says, or use a [harness that can](harnesses.md)",
	"E011": "Fix the task's `TASK.md`, then run `barn doctor <task>`",
	"E013": "Start the task first, or fix the `--session` id",
	"E014": "Read the harness's reason, and [trust your tasks folder](../install.md#trust-your-tasks-folder-in-claude-code) on Claude Code",
	"E015": "Check the space and permissions of the [state folder](files.md#state-folder)",
	"E016": "Stop the other watcher, or read its log",
	"E018": "Do what the message says",
	"E019": "Read the reason. Update Claude Code if it didn't run Barn's mod",
	"E020": "Fix `EDITOR` in your shell, such as `export EDITOR=\"code --wait\"`",
	"E021": "Do what the message says",
}

// Error is a Barn error: a catalog code and its message.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + " " + e.Message }

// New builds the catalog's error for code, filling its {fields} in order from args.
// An unknown code or a missing field is a programming error and panics.
func New(code string, args ...any) *Error {
	template, ok := Catalog[code]
	if !ok {
		panic("errs: no code " + code)
	}
	var b strings.Builder
	rest := template
	i := 0
	for {
		open := strings.IndexByte(rest, '{')
		if open < 0 {
			b.WriteString(rest)
			break
		}
		end := strings.IndexByte(rest[open:], '}')
		if i >= len(args) {
			panic(fmt.Sprintf("errs: %s needs %s", code, rest[open:open+end+1]))
		}
		b.WriteString(rest[:open])
		b.WriteString(text(args[i]))
		i++
		rest = rest[open+end+1:]
	}
	return &Error{Code: code, Message: b.String()}
}

func text(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case error:
		return v.Error()
	case fmt.Stringer:
		return v.String()
	}
	return fmt.Sprint(v)
}

// fields lists the {fields} of code's template, in order.
func fields(code string) []string {
	var out []string
	rest := Catalog[code]
	for {
		open := strings.IndexByte(rest, '{')
		if open < 0 {
			return out
		}
		end := strings.IndexByte(rest[open:], '}')
		out = append(out, rest[open+1:open+end])
		rest = rest[open+end+1:]
	}
}

// Of is err as a Barn error: itself when it is one, else E000 with its text.
func Of(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return New("E000", err.Error())
}
