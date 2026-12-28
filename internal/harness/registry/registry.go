// Package registry finds adapters by name. Go has no entry points, so the built-ins are every adapter.
package registry

import (
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/harness/claudecode"
	"github.com/Aydin-ab/barn/internal/harness/codex"
	"github.com/Aydin-ab/barn/internal/harness/grok"
	"github.com/Aydin-ab/barn/internal/run"
)

// Builtins are the adapters Barn ships, by name.
var Builtins = map[string]harness.Constructor{
	"claude-code": func(settings map[string]any, runner run.Runner, cacheDir string) harness.Harness {
		return claudecode.New(settings, runner, cacheDir)
	},
	"codex": func(settings map[string]any, runner run.Runner, cacheDir string) harness.Harness {
		return codex.New(settings, runner, cacheDir)
	},
	"grok": func(settings map[string]any, runner run.Runner, cacheDir string) harness.Harness {
		return grok.New(settings, runner, cacheDir)
	},
}

// reserved are each adapter's flags that a session's args can't set. The fake harness runs no command.
var reserved = map[string][]string{
	"claude-code": claudecode.ReservedArgs,
	"codex":       codex.ReservedArgs,
	"grok":        grok.ReservedArgs,
}

// homes are each adapter's command and default sign-in folder. The fake harness runs no command.
var homes = map[string][2]string{
	"claude-code": {claudecode.Program, claudecode.DefaultHome},
	"codex":       {codex.Program, codex.DefaultHome},
	"grok":        {grok.Program, grok.DefaultHome},
}

// Program is a harness that runs a command: its name, that command and its default sign-in folder.
type Program struct{ Harness, Command, Home string }

// Programs are the harnesses that run a command, in HarnessNames order.
func Programs() []Program {
	var out []Program
	for _, name := range HarnessNames() {
		if h, ok := homes[name]; ok {
			out = append(out, Program{name, h[0], h[1]})
		}
	}
	return out
}

// settings are each adapter's keys under [harness.<h>].
var settings = map[string][]string{
	"claude-code": claudecode.SettingKeys,
	"codex":       codex.SettingKeys,
	"grok":        grok.SettingKeys,
}

// Register adds an adapter Barn doesn't ship, such as the fake harness that tests and the try script use.
func Register(name string, c harness.Constructor, settingKeys []string) {
	Builtins[name] = c
	settings[name] = settingKeys
}

// SettingKeys are the keys that [harness.<name>] takes.
func SettingKeys(name string) []string { return settings[name] }

// EventKinds are the kinds the adapters raise: every EventKinds of their probes.
var EventKinds = []string{"harness.limit", "harness.reset"}

// ReservedArg is the first flag in args, alone or as --flag=value, that the harness name reserves, or "". A --
// ends the flags.
func ReservedArg(name string, args []string) string {
	for _, arg := range args {
		if arg == "--" {
			break
		}
		flag, _, _ := strings.Cut(arg, "=")
		if slices.Contains(reserved[name], flag) {
			return flag
		}
	}
	return ""
}

func HarnessNames() []string {
	names := make([]string, 0, len(Builtins))
	for name := range Builtins {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func HarnessClass(name string) (harness.Constructor, error) {
	if c, ok := Builtins[name]; ok {
		return c, nil
	}
	return nil, errs.New("E006", name)
}

// GetHarness builds the adapter called name. cacheDir is Barn's cache folder, and the adapter gets
// <cacheDir>/harness/<name>.
func GetHarness(name string, settings map[string]any, runner run.Runner, cacheDir string) (harness.Harness, error) {
	c, err := HarnessClass(name)
	if err != nil {
		return nil, err
	}
	return c(settings, runner, filepath.Join(cacheDir, "harness", name)), nil
}
