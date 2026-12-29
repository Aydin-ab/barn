// Package grok is the Grok Build adapter. Grok Build has no background mode, so a session is
// grok's own headless command, detached in its own process group, with a session id Barn chooses.
//
// Every command runs through the Runner with GROK_HOME set to the account's folder. A prompt goes in a file
// under the adapter's cache folder, never in argv, and the file goes once grok has it. Tests replay
// testdata/grok.json.
package grok

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/frontmatter"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

const (
	quickTimeout = 30 * time.Second
	stopGrace    = 5 * time.Second
)

// Program is the command this harness runs, and DefaultHome its sign-in folder when GROK_HOME isn't set.
const (
	Program     = "grok"
	DefaultHome = "~/.grok"
)

// SettingKeys are the keys [harness.grok] takes.
var SettingKeys = []string{"usage", "args"}

// ReservedArgs are the flags Barn sets when it launches, resumes or attaches to a session, which its args can't
// set again, each under both its names in grok --help.
var ReservedArgs = []string{"--prompt-file", "--output-format", "-s", "--session-id", "--cwd", "-r", "--resume"}

// earlyExit is how long Launch and Resume watch for a grok that ends at once, and poll how often.
var (
	earlyExit = 2 * time.Second
	poll      = 100 * time.Millisecond
	newID     = uuid4
)

var (
	versionRe = regexp.MustCompile(`\d+(?:\.\d+)+`)
	uuidRe    = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// validID tells whether id has the form of the ids Barn gives grok sessions, a UUID: no other text reaches
// argv or a path.
func validID(id string) bool { return uuidRe.MatchString(id) }

const unusable = "the session id in .barn.json isn't a Grok Build session id, so Barn ignores it"

// Grok is the grok harness.
type Grok struct {
	Settings map[string]any
	Runner   run.Runner
	CacheDir string
}

// New builds the adapter: settings is the config's [harness.grok] table.
func New(settings map[string]any, runner run.Runner, cacheDir string) *Grok {
	return &Grok{Settings: settings, Runner: runner, CacheDir: cacheDir}
}

func (g *Grok) Name() string { return "grok" }

// EnvFor is GROK_HOME set to the account's folder.
func (g *Grok) EnvFor(account model.Account) map[string]*string {
	return envForDir(account.ConfigDir)
}

func envForDir(dir string) map[string]*string {
	value := expandUser(dir)
	return map[string]*string{"GROK_HOME": &value}
}

func (g *Grok) Probe(account model.Account) (model.Probe, error) {
	env := g.EnvFor(account)
	caps := map[string]bool{"stop": true, "resume": true}
	kinds := map[string]bool{}
	version := g.Runner.Run([]string{"grok", "--version"}, run.Options{Env: env, Timeout: quickTimeout})
	if version.Returncode != 0 {
		detail := firstLine(version.Stderr)
		if detail == "" {
			detail = "not installed"
		}
		return model.Probe{Capabilities: caps, EventKinds: kinds, Detail: detail}, nil
	}
	p := model.Probe{Installed: true, Version: versionRe.FindString(version.Stdout), Capabilities: caps, EventKinds: kinds}
	whoami := g.Runner.Run([]string{"grok", "whoami", "--format", "json"}, run.Options{Env: env, Timeout: quickTimeout})
	if d := jsonFrom(whoami.Stdout); d != nil {
		switch d.Get("status") {
		case "authenticated":
			signedIn := true
			p.SignedIn = &signedIn
		case "unauthenticated":
			signedIn := false
			p.SignedIn = &signedIn
		}
	}
	return p, nil
}

func (g *Grok) Launch(spec model.LaunchSpec) (model.SessionRef, error) {
	id, err := newID()
	if err != nil {
		return model.SessionRef{}, errs.New("E014", spec.Account.On(), err.Error())
	}
	return g.detach(id, spec, func(prompt string) []string {
		return []string{"grok", "--prompt-file", prompt, "--output-format", "json", "-s", id, "--cwd", spec.Folder}
	})
}

// ValidID tells whether id has the form of a session id AttachArgv takes. barn attach refuses any other.
func (g *Grok) ValidID(id string) bool { return validID(id) }

// AttachArgv leaves out an id that isn't a UUID.
func (g *Grok) AttachArgv(ref model.SessionRef) []string {
	argv := []string{}
	if dir, ok := ref.Extra.Get("config_dir").(string); ok {
		argv = []string{"env", "GROK_HOME=" + expandUser(dir)}
	}
	argv = append(argv, "grok", "-r")
	if !validID(ref.ID) {
		errs.Warn(unusable)
		return argv
	}
	return append(argv, ref.ID)
}

// running tells whether the ref's recorded process still runs, its start time unchanged, so Resume doesn't give
// one session two writers.
func (g *Grok) running(ref model.SessionRef) (bool, error) {
	pid, ok := intOf(ref.Extra.Get("pid"))
	started, _ := ref.Extra.Get("started").(string)
	if !ok || pid <= 0 || started == "" || !g.Runner.Alive(pid) {
		return false, nil
	}
	now, err := run.ProcessStart(g.Runner, pid)
	return now == started, err
}

func (g *Grok) Stop(ref model.SessionRef) error {
	pid, ok := intOf(ref.Extra.Get("pid"))
	if !ok || pid <= 0 {
		return nil
	}
	started, _ := ref.Extra.Get("started").(string)
	if err := run.StopGroup(g.Runner, run.Detached{Pid: pid, StartedAt: started}, stopGrace); err != nil {
		if e, ok := err.(*errs.Error); ok {
			return e
		}
		return errs.New("E008", ref.On(), err.Error())
	}
	return nil
}

// Resume keeps the ref's id: a session stopped before its first turn ended comes back under a new id that
// only the final JSON shows, a known limit.
func (g *Grok) Resume(ref model.SessionRef, spec model.LaunchSpec) (model.SessionRef, error) {
	if ref.ID == "" {
		return model.SessionRef{}, errs.New("E010", g.Name(), "resume this session")
	}
	if !validID(ref.ID) {
		errs.Warn(unusable)
		return model.SessionRef{}, errs.New("E010", g.Name(), "resume this session")
	}
	if running, err := g.running(ref); err != nil {
		return model.SessionRef{}, errs.New("E008", ref.On(), "can't tell whether the session still runs: "+err.Error())
	} else if running {
		return model.SessionRef{}, harness.ErrRunning
	}
	return g.detach(ref.ID, spec, func(prompt string) []string {
		return []string{"grok", "-r", ref.ID, "--prompt-file", prompt, "--output-format", "json", "--cwd", spec.Folder}
	})
}

// detach starts the run in the background and watches it for earlyExit. Its prompt file, logs and run
// folder go before it returns, the prompt file as soon as grok has it open where it can: grok keeps writing
// to its open logs, and Barn keeps no prompt or transcript.
func (g *Grok) detach(id string, spec model.LaunchSpec, command func(prompt string) []string) (model.SessionRef, error) {
	account := spec.Account
	fail := func(reason string) (model.SessionRef, error) {
		return model.SessionRef{}, errs.New("E014", account.On(), reason)
	}
	files, err := g.runFiles()
	if err != nil {
		return fail(err.Error())
	}
	defer os.RemoveAll(files.dir)
	if err := writeNew(files.prompt, spec.Prompt); err != nil {
		return fail(err.Error())
	}
	env := g.EnvFor(account)
	for k, v := range spec.Env {
		env[k] = &v
	}
	promptArg, stdin := promptSource(files.prompt)
	argv := append(command(promptArg), spec.Args...)
	d, err := g.Runner.Detach(argv, run.DetachOptions{Cwd: spec.Folder, Env: env, StdinFile: stdin,
		StdoutFile: files.stdout, StderrFile: files.stderr})
	if stdin != "" {
		os.Remove(files.prompt)
	}
	if err != nil {
		if e, ok := err.(*errs.Error); ok {
			return fail(e.Message)
		}
		return fail(err.Error())
	}
	if reason := g.endedEarly(d, files); reason != "" {
		return fail(reason)
	}
	extra := model.NewDict("config_dir", account.ConfigDir, "pid", d.Pid, "started", d.StartedAt)
	return model.SessionRef{Harness: g.Name(), Account: account.Name, ID: id, Extra: extra, StartedAt: clock.Now()}, nil
}

// promptSource is the --prompt-file value and Detach's stdin file for the prompt file: grok reads the
// prompt from its stdin, so the file can go as soon as grok has it open. Returning (file, "") instead
// gives grok the file's path, which then stays until detach returns.
func promptSource(file string) (arg, stdin string) {
	return "/dev/stdin", file
}

// endedEarly watches the process for earlyExit. One that has already ended failed unless it exited 0, when the
// runner tells, with a successful final JSON. The reason is the first line grok wrote on stderr, else its exit.
func (g *Grok) endedEarly(d run.Detached, files runFiles) string {
	for waited := time.Duration(0); g.Runner.Alive(d.Pid); waited += poll {
		if waited >= earlyExit {
			return ""
		}
		time.Sleep(poll)
	}
	code, known := 0, false
	if r, ok := g.Runner.(run.ExitCoder); ok {
		code, known = r.ExitCode(d.Pid)
	}
	if !known || code == 0 {
		if out, err := os.ReadFile(files.stdout); err == nil {
			if result := jsonFrom(string(out)); result != nil && result.Get("is_error") == false {
				return ""
			}
		}
	}
	reason := ""
	if errText, err := os.ReadFile(files.stderr); err == nil {
		reason = firstLine(string(errText))
	}
	switch {
	case reason != "":
	case known && code > 0:
		reason = fmt.Sprintf("grok exited with code %d", code)
	case known && code < 0:
		reason = "a signal ended grok"
	default:
		reason = "grok exited at once"
	}
	return reason
}

type runFiles struct{ dir, prompt, stdout, stderr string }

// runFiles are a new folder under <cache>/sessions for one run's prompt and logs.
func (g *Grok) runFiles() (runFiles, error) {
	parent := filepath.Join(g.CacheDir, "sessions")
	if err := frontmatter.MkdirPrivate(filepath.Dir(filepath.Dir(g.CacheDir)), parent); err != nil {
		return runFiles{}, err
	}
	dir, err := os.MkdirTemp(parent, "run-")
	if err != nil {
		return runFiles{}, err
	}
	return runFiles{
		dir:    dir,
		prompt: filepath.Join(dir, "prompt.txt"),
		stdout: filepath.Join(dir, "stdout.log"),
		stderr: filepath.Join(dir, "stderr.log"),
	}, nil
}

// writeNew creates path, 0600, with text, and fails when path exists.
func writeNew(path, text string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// jsonFrom is the JSON object grok printed, read from its first line that starts with "{": a resume from
// another folder prints a notice line first.
func jsonFrom(stdout string) *model.Dict {
	lines := strings.Split(stdout, "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "{") {
			d, err := model.LoadsDict(strings.Join(lines[i:], "\n"))
			if err != nil {
				return nil
			}
			return d
		}
	}
	return nil
}

func uuid4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func intOf(v any) (int, bool) {
	switch v := v.(type) {
	case int:
		return v, true
	case float64:
		return int(v), v == float64(int(v))
	case *big.Int:
		return int(v.Int64()), v.IsInt64()
	}
	return 0, false
}

func firstLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if s := strings.TrimSpace(line); s != "" {
			return s
		}
	}
	return ""
}

func home() string {
	if h := os.Getenv("HOME"); h != "" {
		return h
	}
	h, _ := os.UserHomeDir()
	return h
}

func expandUser(p string) string {
	if p == "~" {
		return home()
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home(), p[2:])
	}
	return p
}
