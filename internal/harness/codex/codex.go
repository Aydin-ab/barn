// Package codex is the Codex adapter. Codex has no background sessions of its own, so a session
// is `codex exec --json` started detached, in its own process group, with the prompt on stdin from a file and
// its output in log files under the adapter's cache folder.
//
// Every command runs through the Runner with CODEX_HOME set to the account's folder. Tests replay
// testdata/codex.json.
package codex

import (
	"math"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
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
	quickTimeout  = 30 * time.Second
	usageTimeout  = 30 * time.Second
	launchTimeout = 60 * time.Second
	rolloutWait   = 30 * time.Second
	stopGrace     = 5 * time.Second
	pollEvery     = 200 * time.Millisecond
)

// SettingKeys are the keys of the harness's table in the config.
// Program is the command this harness runs, and DefaultHome its sign-in folder when CODEX_HOME isn't set.
const (
	Program     = "codex"
	DefaultHome = "~/.codex"
)

var SettingKeys = []string{"usage", "usage_interval", "args"}

// ReservedArgs are the flags Barn sets on every session it launches or resumes, which its args can't set again.
var ReservedArgs = []string{"--json", "--skip-git-repo-check"}

// usageRequest is what the usage read writes to `codex app-server`, all at once: initialize, the
// initialized notification, then the rate-limits read, whose reply has id 2.
const usageRequest = `{"id":1,"method":"initialize","params":{"clientInfo":{"name":"barn","version":"dev"}}}` + "\n" +
	`{"method":"initialized"}` + "\n" +
	`{"id":2,"method":"account/rateLimits/read","params":{"excludeResetCreditDetails":true}}` + "\n"

var (
	versionRe = regexp.MustCompile(`\d+(?:\.\d+)+`)
	uuidRe    = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// validID tells whether id has the form of a Codex thread id, a UUID: no other text reaches argv.
func validID(id string) bool { return uuidRe.MatchString(id) }

const unusable = "the session id in .barn.json isn't a Codex thread id; Barn doesn't use that session"

var sleep = time.Sleep

// Codex is the codex harness.
type Codex struct {
	Settings map[string]any
	Runner   run.Runner
	CacheDir string
}

// New builds the adapter: settings is the config's [harness.codex] table.
func New(settings map[string]any, runner run.Runner, cacheDir string) *Codex {
	return &Codex{Settings: settings, Runner: runner, CacheDir: cacheDir}
}

func (c *Codex) Name() string { return "codex" }

func (c *Codex) usageOff() bool {
	v, ok := c.Settings["usage"].(string)
	return ok && v == "off"
}

// EnvFor is CODEX_HOME set to the account's folder.
func (c *Codex) EnvFor(account model.Account) map[string]*string {
	return envForDir(account.ConfigDir)
}

func envForDir(configDir any) map[string]*string {
	dir, ok := configDir.(string)
	if !ok || dir == "" {
		return map[string]*string{}
	}
	value := expandUser(dir)
	return map[string]*string{"CODEX_HOME": &value}
}

func (c *Codex) Probe(account model.Account) (model.Probe, error) {
	env := c.EnvFor(account)
	caps := map[string]bool{"stop": true, "resume": true, "fork": true}
	if !c.usageOff() {
		caps["usage"] = true
	}
	kinds := map[string]bool{"harness.limit": true, "harness.reset": true}
	version := c.Runner.Run([]string{"codex", "--version"}, run.Options{Env: env, Timeout: quickTimeout})
	if version.Returncode != 0 {
		detail := firstLine(version.Stderr)
		if detail == "" {
			detail = "not installed"
		}
		return model.Probe{Capabilities: caps, EventKinds: kinds, Detail: detail}, nil
	}
	v := versionRe.FindString(version.Stdout)
	status := c.Runner.Run([]string{"codex", "login", "status"}, run.Options{Env: env, Timeout: quickTimeout})
	p := model.Probe{Installed: true, Version: v, Capabilities: caps, EventKinds: kinds}
	switch status.Returncode {
	case 0:
		signedIn := true
		p.SignedIn, p.Detail = &signedIn, firstLine(status.Stderr+"\n"+status.Stdout)
	case 1:
		signedIn := false
		p.SignedIn = &signedIn
	}
	return p, nil
}

func (c *Codex) Launch(spec model.LaunchSpec) (model.SessionRef, error) {
	argv := append([]string{"codex", "exec", "--json", "--skip-git-repo-check"}, spec.Args...)
	return c.detach(append(argv, "-"), spec)
}

// ValidID tells whether id has the form of a session id AttachArgv takes; barn attach refuses any other.
func (c *Codex) ValidID(id string) bool { return validID(id) }

// AttachArgv leaves out an id that isn't a thread id, so Codex offers its own list.
func (c *Codex) AttachArgv(ref model.SessionRef) []string {
	var argv []string
	if env := envForDir(ref.Extra.Get("config_dir")); env["CODEX_HOME"] != nil {
		argv = []string{"env", "CODEX_HOME=" + *env["CODEX_HOME"]}
	}
	argv = append(argv, "codex", "resume")
	if !validID(ref.ID) {
		errs.Warn(unusable)
		return argv
	}
	return append(argv, ref.ID)
}

func (c *Codex) Stop(ref model.SessionRef) error {
	pid, ok := intOf(ref.Extra.Get("pid"))
	if !ok {
		return errs.New("E010", c.Name(), "stop this session")
	}
	started, _ := ref.Extra.Get("started").(string)
	if err := run.StopGroup(c.Runner, run.Detached{Pid: pid, StartedAt: started}, stopGrace); err != nil {
		return errs.New("E008", ref.On(), err.Error())
	}
	return nil
}

func (c *Codex) Resume(ref model.SessionRef, spec model.LaunchSpec) (model.SessionRef, error) {
	if err := c.usable(ref, "resume this session"); err != nil {
		return model.SessionRef{}, err
	}
	if c.running(ref) {
		return c.from("fork", ref, spec)
	}
	return c.from("resume", ref, spec)
}

func (c *Codex) Fork(ref model.SessionRef, spec model.LaunchSpec) (model.SessionRef, error) {
	if err := c.usable(ref, "fork this session"); err != nil {
		return model.SessionRef{}, err
	}
	return c.from("fork", ref, spec)
}

// usable is E010 for action when the ref has no thread id.
func (c *Codex) usable(ref model.SessionRef, action string) error {
	if validID(ref.ID) {
		return nil
	}
	if ref.ID != "" {
		errs.Warn(unusable)
	}
	return errs.New("E010", c.Name(), action)
}

// from starts `codex exec resume` or `codex exec fork` on the ref's thread.
func (c *Codex) from(command string, ref model.SessionRef, spec model.LaunchSpec) (model.SessionRef, error) {
	argv := append([]string{"codex", "exec", command, ref.ID, "--json", "--skip-git-repo-check"}, spec.Args...)
	return c.detach(append(argv, "-"), spec)
}

// running tells whether the ref's recorded process still runs, its start time unchanged. A Codex session
// has one writer, so Resume forks a running one into a copy with a new id.
func (c *Codex) running(ref model.SessionRef) bool {
	pid, ok := intOf(ref.Extra.Get("pid"))
	started, _ := ref.Extra.Get("started").(string)
	return ok && started != "" && run.StartTime(c.Runner, pid) == started
}

// detach starts argv in the background with the prompt on stdin and waits for the thread.started line.
// The prompt file goes as soon as the process has it open, and the logs and their folder once the thread id
// is read or the process has ended: the process keeps writing to its open files, and Barn keeps no prompt
// or transcript.
func (c *Codex) detach(argv []string, spec model.LaunchSpec) (model.SessionRef, error) {
	account := spec.Account
	fail := func(reason string) (model.SessionRef, error) {
		return model.SessionRef{}, errs.New("E014", account.On(), reason)
	}
	maybeSent := func(reason string) (model.SessionRef, error) {
		_, err := fail(reason)
		return model.SessionRef{}, &harness.MaybeSentError{Err: err}
	}
	dir, err := c.runDir()
	if err != nil {
		return fail(err.Error())
	}
	defer os.RemoveAll(dir)
	prompt := filepath.Join(dir, "prompt.txt")
	stdout := filepath.Join(dir, "stdout.jsonl")
	stderr := filepath.Join(dir, "stderr.log")
	if err := writeNew(prompt, spec.Prompt); err != nil {
		return fail(err.Error())
	}
	env := c.EnvFor(account)
	for k, v := range spec.Env {
		env[k] = &v
	}
	d, err := c.Runner.Detach(argv, run.DetachOptions{
		Cwd: spec.Folder, Env: env, StdinFile: prompt, StdoutFile: stdout, StderrFile: stderr,
	})
	os.Remove(prompt)
	if err != nil {
		return fail(err.Error())
	}
	for waited := time.Duration(0); ; waited += pollEvery {
		alive := c.Runner.Alive(d.Pid)
		if id, found := threadID(readFile(stdout)); found {
			if !validID(id) {
				_ = run.StopGroup(c.Runner, d, stopGrace)
				return maybeSent("Codex gave a thread id that isn't a UUID")
			}
			waitForRollout(env["CODEX_HOME"], id)
			extra := model.NewDict("config_dir", account.ConfigDir, "pid", d.Pid, "started", d.StartedAt)
			return model.SessionRef{Harness: c.Name(), Account: account.Name, ID: id, Extra: extra, StartedAt: clock.Now()}, nil
		}
		if !alive {
			reason := firstLine(readFile(stderr))
			if reason == "" {
				reason = "no session id"
			}
			return fail(reason)
		}
		if waited >= launchTimeout {
			_ = run.StopGroup(c.Runner, d, stopGrace)
			return maybeSent("no session id after " + strconv.Itoa(int(launchTimeout/time.Second)) + " s")
		}
		sleep(pollEvery)
	}
}

// writeNew creates path, 0600, with text; it fails when path exists.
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

// waitForRollout waits until Codex has written the session's rollout file, which a resume needs and which
// comes a few seconds after thread.started. If it never comes, a later resume gives Codex's own error.
func waitForRollout(codexHome *string, id string) {
	dir := expandUser("~/.codex")
	if codexHome != nil && *codexHome != "" {
		dir = *codexHome
	}
	pattern := filepath.Join(dir, "sessions", "*", "*", "*", "rollout-*-"+id+".jsonl")
	for waited := time.Duration(0); ; waited += pollEvery {
		if found, _ := filepath.Glob(pattern); len(found) > 0 || waited >= rolloutWait {
			return
		}
		sleep(pollEvery)
	}
}

// runDir is a new folder under the cache folder for one process's prompt and logs.
func (c *Codex) runDir() (string, error) {
	parent := filepath.Join(c.CacheDir, "sessions")
	if err := frontmatter.MkdirPrivate(filepath.Dir(filepath.Dir(c.CacheDir)), parent); err != nil {
		return "", err
	}
	return os.MkdirTemp(parent, "run-")
}

func readFile(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return run.DecodeReplace(b)
}

// threadID is the thread_id of the first thread.started line that has one, and whether there is one.
func threadID(stdout string) (string, bool) {
	for _, line := range strings.Split(stdout, "\n") {
		obj, err := model.Loads(line)
		if err != nil {
			continue
		}
		if d, ok := obj.(*model.Dict); ok && d.Get("type") == "thread.started" {
			if id, ok := d.Get("thread_id").(string); ok && id != "" {
				return id, true
			}
		}
	}
	return "", false
}

func (c *Codex) Usage(account model.Account) (*model.Usage, error) {
	if c.usageOff() {
		return nil, nil
	}
	empty, err := os.MkdirTemp("", "tmp")
	if err != nil {
		return nil, errs.New("E000", err)
	}
	stdin := usageRequest
	done := c.Runner.Converse([]string{"codex", "app-server"},
		run.Options{Cwd: empty, Env: c.EnvFor(account), Stdin: &stdin, Timeout: usageTimeout},
		func(line string) bool { return reply(line, 2) != nil })
	os.RemoveAll(empty)
	var result *model.Dict
	for _, line := range strings.Split(done.Stdout, "\n") {
		if r := reply(line, 2); r != nil {
			result, _ = r.Get("result").(*model.Dict)
			break
		}
	}
	if result == nil {
		return nil, nil
	}
	limits, ok := result.Get("rateLimits").(*model.Dict)
	if !ok {
		return nil, nil
	}
	status := "allowed"
	if limits.Get("rateLimitReachedType") != nil || result.Get("ordinaryUsageAllowed") == false {
		status = "rejected"
	}
	found := []model.UsageWindow{}
	for _, key := range []string{"primary", "secondary"} {
		if w, ok := limits.Get(key).(*model.Dict); ok {
			if parsed, ok := window(w, status); ok {
				found = append(found, parsed)
			}
		}
	}
	if w, ok := limits.Get("individualLimit").(*model.Dict); ok {
		if parsed, ok := spendLimit(w, status); ok {
			found = append(found, parsed)
		}
	}
	return &model.Usage{Windows: found, ReadAt: clock.Now()}, nil
}

// reply is the JSON-RPC message in line that answers the request id, or nil.
func reply(line string, id int) *model.Dict {
	obj, err := model.Loads(line)
	if err != nil {
		return nil
	}
	d, ok := obj.(*model.Dict)
	if !ok || d.Has("method") {
		return nil
	}
	if n, ok := intOf(d.Get("id")); !ok || n != id {
		return nil
	}
	return d
}

func window(w *model.Dict, status string) (model.UsageWindow, bool) {
	used, ok := number(w.Get("usedPercent"))
	if !ok {
		return model.UsageWindow{}, false
	}
	name := "window"
	mins, ok := intOf(w.Get("windowDurationMins"))
	if ok {
		switch mins {
		case 300:
			name = "5-hour"
		case 10080:
			name = "weekly"
		default:
			name = strconv.Itoa(mins) + "-minute"
		}
	}
	return model.UsageWindow{Name: name, UsedPct: used, ResetsAt: resetsAt(w), Status: status, Minutes: max(mins, 0)}, true
}

func spendLimit(w *model.Dict, status string) (model.UsageWindow, bool) {
	remaining, ok := number(w.Get("remainingPercent"))
	if !ok {
		return model.UsageWindow{}, false
	}
	return model.UsageWindow{Name: "spend limit", UsedPct: 100 - remaining, ResetsAt: resetsAt(w), Status: status}, true
}

func resetsAt(w *model.Dict) time.Time {
	f, ok := number(w.Get("resetsAt"))
	if !ok || math.Abs(f) > 1e12 {
		return time.Time{}
	}
	sec, frac := math.Modf(f)
	return time.Unix(int64(sec), int64(math.Round(frac*1e6))*1000).Local()
}

func number(v any) (float64, bool) {
	switch v := v.(type) {
	case int:
		return float64(v), true
	case float64:
		return v, !math.IsNaN(v) && !math.IsInf(v, 0)
	case *big.Int:
		f, _ := new(big.Float).SetInt(v).Float64()
		return f, !math.IsInf(f, 0)
	}
	return 0, false
}

func intOf(v any) (int, bool) {
	switch v := v.(type) {
	case int:
		return v, true
	case float64:
		if v == math.Trunc(v) && math.Abs(v) < 1<<31 {
			return int(v), true
		}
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
