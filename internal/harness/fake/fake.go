// Package fake is the fake harness, for tests and the demo: sessions are JSON files in a folder.
package fake

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/frontmatter"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// SettingKeys are the keys of the harness's table in the config. installed and signed_out make its probe say an
// account can't run, for tests.
var SettingKeys = []string{"usage", "usage_interval", "args", "dir", "installed", "signed_out"}

func writeJSON(path string, data *model.Dict) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		return err
	}
	return frontmatter.WriteAtomic(path, []byte(model.DumpsIndent(data, 2)+"\n"))
}

// FakeHarness keeps sessions under BARN_FAKE_DIR, else settings["dir"], else its cache folder.
//
// Usage reads usage-<account>.json and Events reads events-<account>.jsonl from that folder; tests write
// them.
// AttachArgv is a command that prints "attached <id>".
type FakeHarness struct {
	Settings map[string]any
	Runner   run.Runner
	CacheDir string
}

// New builds a FakeHarness; it fits harness.Constructor.
func New(settings map[string]any, runner run.Runner, cacheDir string) harness.Harness {
	return &FakeHarness{Settings: settings, Runner: runner, CacheDir: cacheDir}
}

func (h *FakeHarness) Name() string { return "fake" }

// Folder is where the sessions, usage and events files are.
func (h *FakeHarness) Folder() string {
	configured := os.Getenv("BARN_FAKE_DIR")
	if configured == "" {
		if dir, ok := h.Settings["dir"].(string); ok {
			configured = dir
		}
	}
	if configured == "" {
		return h.CacheDir
	}
	return cleanPath(expandUser(configured))
}

func (h *FakeHarness) sessionPath(sessionID string) string {
	return filepath.Join(h.Folder(), "sessions", sessionID+".json")
}

func (h *FakeHarness) readSession(sessionID string) (*model.Dict, error) {
	text, err := os.ReadFile(h.sessionPath(sessionID))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return model.LoadsDict(string(text))
}

func (h *FakeHarness) nextID() string {
	highest := 0
	paths, _ := filepath.Glob(filepath.Join(h.Folder(), "sessions", "f*.json"))
	for _, path := range paths {
		stem := strings.TrimSuffix(filepath.Base(path), ".json")[1:]
		if !isDigits(stem) {
			continue
		}
		if n, err := strconv.Atoi(stem); err == nil && n > highest {
			highest = n
		}
	}
	return fmt.Sprintf("f%04d", highest+1)
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (h *FakeHarness) start(sessionID string, spec model.LaunchSpec, prompts []any) (model.SessionRef, error) {
	startedAt := clock.Now()
	args := make([]any, len(spec.Args))
	for i, a := range spec.Args {
		args[i] = a
	}
	env := model.NewDict()
	keys := make([]string, 0, len(spec.Env))
	for k := range spec.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		env.Set(k, spec.Env[k])
	}
	session := model.NewDict(
		"id", sessionID,
		"account", spec.Account.Name,
		"folder", spec.Folder,
		"name", spec.Name,
		"prompts", prompts,
		"args", args,
		"env", env,
		"state", "running",
		"started_at", model.IsoFormat(startedAt),
	)
	if err := writeJSON(h.sessionPath(sessionID), session); err != nil {
		return model.SessionRef{}, err
	}
	return model.SessionRef{
		Harness:   h.Name(),
		Account:   spec.Account.Name,
		ID:        sessionID,
		Extra:     model.NewDict("config_dir", spec.Account.ConfigDir),
		StartedAt: startedAt,
	}, nil
}

func (h *FakeHarness) Probe(account model.Account) (model.Probe, error) {
	installed, isBool := h.Settings["installed"].(bool)
	signedIn := !contains(h.Settings["signed_out"], account.Name)
	capabilities := map[string]bool{}
	for _, c := range model.Capabilities {
		capabilities[c] = true
	}
	return model.Probe{
		Installed:    !isBool || installed,
		SignedIn:     &signedIn,
		Version:      "fake",
		Capabilities: capabilities,
		EventKinds:   map[string]bool{"harness.limit": true, "harness.reset": true},
	}, nil
}

func contains(list any, name string) bool {
	switch list := list.(type) {
	case string:
		return strings.Contains(list, name)
	case []string:
		for _, x := range list {
			if x == name {
				return true
			}
		}
	case []any:
		for _, x := range list {
			if x == name {
				return true
			}
		}
	}
	return false
}

func (h *FakeHarness) Launch(spec model.LaunchSpec) (model.SessionRef, error) {
	return h.start(h.nextID(), spec, []any{spec.Prompt})
}

func (h *FakeHarness) AttachArgv(ref model.SessionRef) []string {
	return []string{"python3", "-c", fmt.Sprintf("print('attached %s')", ref.ID)}
}

func (h *FakeHarness) Stop(ref model.SessionRef) error {
	session, err := h.readSession(ref.ID)
	if err != nil || session == nil {
		return err
	}
	session.Set("state", "stopped")
	return writeJSON(h.sessionPath(ref.ID), session)
}

func (h *FakeHarness) Resume(ref model.SessionRef, spec model.LaunchSpec) (model.SessionRef, error) {
	session, err := h.readSession(ref.ID)
	if err != nil {
		return model.SessionRef{}, err
	}
	if session == nil {
		return h.start(h.nextID(), spec, promptsWith(session, spec.Prompt))
	}
	if session.Get("state") == "running" {
		return model.SessionRef{}, harness.ErrRunning
	}
	return h.start(ref.ID, spec, promptsWith(session, spec.Prompt))
}

// Send adds spec's prompt to a running session's messages.
func (h *FakeHarness) Send(ref model.SessionRef, spec model.LaunchSpec) error {
	session, err := h.readSession(ref.ID)
	if err != nil {
		return err
	}
	if session == nil || session.Get("state") != "running" {
		return errors.New("fake: session " + ref.ID + " isn't running")
	}
	var messages []any
	if old, ok := session.Get("messages").([]any); ok {
		messages = append(messages, old...)
	}
	session.Set("messages", append(messages, spec.Prompt))
	return writeJSON(h.sessionPath(ref.ID), session)
}

// promptsWith is the session's prompts, then prompt.
func promptsWith(session *model.Dict, prompt string) []any {
	var prompts []any
	if old, ok := session.Get("prompts").([]any); ok {
		prompts = append(prompts, old...)
	}
	return append(prompts, prompt)
}

func (h *FakeHarness) Usage(account model.Account) (*model.Usage, error) {
	text, err := os.ReadFile(filepath.Join(h.Folder(), "usage-"+account.Name+".json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	d, err := model.LoadsDict(string(text))
	if err != nil {
		return nil, err
	}
	usage, err := model.UsageFromJSON(d)
	if err != nil {
		return nil, err
	}
	return &usage, nil
}

func (h *FakeHarness) Events(account model.Account, since time.Time) ([]model.Event, error) {
	found := []model.Event{}
	text, err := os.ReadFile(filepath.Join(h.Folder(), "events-"+account.Name+".jsonl"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, line := range splitLines(string(text)) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		d, err := model.LoadsDict(line)
		if err != nil {
			return nil, err
		}
		event, err := model.EventFromDict(d)
		if err != nil {
			return nil, err
		}
		if event.At.After(since) {
			found = append(found, event)
		}
	}
	return found, nil
}

// splitLines is Python's str.splitlines for the line ends a JSONL file has.
func splitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// cleanPath is str(Path(p)): repeated slashes and "." parts go, as does a trailing slash.
func cleanPath(p string) string {
	lead := ""
	switch {
	case strings.HasPrefix(p, "//") && !strings.HasPrefix(p, "///"):
		lead = "//"
	case strings.HasPrefix(p, "/"):
		lead = "/"
	}
	var parts []string
	for _, part := range strings.Split(p, "/") {
		if part != "" && part != "." {
			parts = append(parts, part)
		}
	}
	if out := lead + strings.Join(parts, "/"); out != "" {
		return out
	}
	return "."
}

// expandUser is Path.expanduser for "~" and "~/...".
func expandUser(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p
	}
	home := os.Getenv("HOME")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	return home + p[1:]
}

// Running is whether the session's file says it runs; a session with no file doesn't.
func (h *FakeHarness) Running(refs ...model.SessionRef) ([]bool, error) {
	out := make([]bool, len(refs))
	for i, ref := range refs {
		session, err := h.readSession(ref.ID)
		if err != nil {
			return nil, err
		}
		out[i] = session != nil && session.Get("state") == "running"
	}
	return out, nil
}
