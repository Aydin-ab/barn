// Package claudecode is the Claude Code adapter, on Claude Code's own background sessions.
//
// Every command runs through the Runner, with CLAUDE_CONFIG_DIR set to the account's config folder, or removed
// when that folder is ~/.claude (the default sign-in). Tests replay testdata/claude_code.json.
package claudecode

import (
	"bytes"
	"embed"
	"io/fs"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/frontmatter"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// UsageArgv is the cheap run whose stream-json output carries the account's rate_limit_event.
var UsageArgv = []string{
	"claude", "-p", "Reply ok.", "--output-format", "stream-json", "--verbose", "--model", "haiku",
	"--strict-mcp-config", "--setting-sources", "project", "--disable-slash-commands",
	"--no-session-persistence", "--tools", "",
}

// Program is the command this harness runs, and DefaultHome its sign-in folder when CLAUDE_CONFIG_DIR isn't set.
const (
	Program     = "claude"
	DefaultHome = "~/.claude"
)

// SettingKeys are the keys [harness.claude-code] takes.
var SettingKeys = []string{"usage", "args"}

// ReservedArgs are the flags a session's args can't set: the ones Barn sets on a session, and the ones that
// make it another kind of run or open another session.
var ReservedArgs = []string{
	"--bg", "-n", "--name", "-p", "--print", "--output-format", "--input-format",
	"-r", "--resume", "-c", "--continue", "--session-id", "--fork-session",
}

var windows = []struct {
	key, name string
	minutes   int
}{{"five_hour", "5-hour", 5 * 60}, {"seven_day", "weekly", 7 * 24 * 60}}

const (
	usageTimeout = 90 * time.Second
	quickTimeout = 30 * time.Second
	bgTimeout    = 120 * time.Second
	stopTimeout  = 60 * time.Second
	stopWait     = 10 * time.Second
	pollEvery    = 250 * time.Millisecond
)

var sleep = time.Sleep

// pySpace is the characters Python's str.isspace and \s accept that Go's \s doesn't.
const pySpace = `\s\x0b\x1c-\x1f\x85\pZ`

var (
	backgrounded = regexp.MustCompile(`(?m)^backgrounded · ([^` + pySpace + `]+)`)
	versionRe    = regexp.MustCompile(`^[` + pySpace + `]*(\p{Nd}+(?:\.\p{Nd}+)*)`)
	shortIDRe    = regexp.MustCompile(`^[0-9a-f]{8}$`)
	uuidRe       = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// validShortID and validSessionID are the forms of Claude Code's ids: no other text reaches argv or env.
func validShortID(id string) bool { return shortIDRe.MatchString(id) }

func validSessionID(v any) bool {
	id, ok := v.(string)
	return ok && uuidRe.MatchString(id)
}

// unusable is why Barn doesn't use a session whose sidecar id isn't one Claude Code gives.
func unusable(what string) string {
	return "the " + what + " in .barn.json isn't a Claude Code id, so Barn ignores it"
}

func isPySpace(r rune) bool { return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f) }

// splitLines is Python's str.splitlines.
func splitLines(s string) []string {
	var lines []string
	start := 0
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		switch rs[i] {
		case '\n', '\r', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
			lines = append(lines, string(rs[start:i]))
			if rs[i] == '\r' && i+1 < len(rs) && rs[i+1] == '\n' {
				i++
			}
			start = i + 1
		}
	}
	if start < len(rs) {
		lines = append(lines, string(rs[start:]))
	}
	return lines
}

func firstLine(text string) string {
	for _, line := range splitLines(text) {
		if s := strings.TrimFunc(line, isPySpace); s != "" {
			return s
		}
	}
	return ""
}

// pathStr is str(Path(p)): repeated slashes, "." parts and a trailing slash go, but ".." stays.
func pathStr(p string) string {
	if p == "" {
		return "."
	}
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
	out := lead + strings.Join(parts, "/")
	if out == "" {
		return "."
	}
	return out
}

func home() string {
	if h := os.Getenv("HOME"); h != "" {
		return h
	}
	h, _ := os.UserHomeDir()
	return h
}

// expandUser is str(Path(p).expanduser()) for "~" and "~/...".
func expandUser(p string) string {
	p = pathStr(p)
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p
	}
	return pathStr(home() + p[1:])
}

// resolve is Path.resolve(): absolute, with every symlink of the part that exists resolved.
func resolve(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	rest := ""
	for cur := abs; ; {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(real, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

func isDefaultDir(configDir string) bool {
	return resolve(expandUser(configDir)) == resolve(filepath.Join(home(), ".claude"))
}

func envForDir(configDir any) map[string]*string {
	dir, ok := configDir.(string)
	if !ok {
		return map[string]*string{}
	}
	if isDefaultDir(dir) {
		return map[string]*string{"CLAUDE_CONFIG_DIR": nil}
	}
	value := expandUser(dir)
	return map[string]*string{"CLAUDE_CONFIG_DIR": &value}
}

func envArgv(configDir any) []string {
	dir, ok := configDir.(string)
	if !ok {
		return []string{}
	}
	if isDefaultDir(dir) {
		return []string{"env", "-u", "CLAUDE_CONFIG_DIR"}
	}
	return []string{"env", "CLAUDE_CONFIG_DIR=" + expandUser(dir)}
}

// truthy is Python's bool() of a plain value.
func truthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case int:
		return v != 0
	case *big.Int:
		return v.Sign() != 0
	case float64:
		return v != 0
	case string:
		return v != ""
	case []any:
		return len(v) > 0
	case *model.Dict:
		return v.Len() > 0
	}
	return true
}

// ClaudeCode is the claude-code harness.
type ClaudeCode struct {
	Settings map[string]any
	Runner   run.Runner
	CacheDir string
}

// New builds the adapter: settings is the config's [harness.claude-code] table.
func New(settings map[string]any, runner run.Runner, cacheDir string) *ClaudeCode {
	return &ClaudeCode{Settings: settings, Runner: runner, CacheDir: cacheDir}
}

func (c *ClaudeCode) Name() string { return "claude-code" }

func (c *ClaudeCode) usageOff() bool {
	v, ok := c.Settings["usage"].(string)
	return ok && v == "off"
}

// EnvFor is CLAUDE_CONFIG_DIR for the account: removed for ~/.claude, set otherwise.
func (c *ClaudeCode) EnvFor(account model.Account) map[string]*string {
	return envForDir(pathStr(account.ConfigDir))
}

func (c *ClaudeCode) Probe(account model.Account) (model.Probe, error) {
	env := c.EnvFor(account)
	caps := map[string]bool{"stop": true, "resume": true, "send": true, "status": true}
	if !c.usageOff() {
		caps["usage"] = true
	}
	kinds := map[string]bool{"harness.limit": true, "harness.reset": true}
	version := c.Runner.Run([]string{"claude", "--version"}, run.Options{Env: env, Timeout: quickTimeout})
	if version.Returncode != 0 {
		detail := firstLine(version.Stderr)
		if detail == "" {
			detail = "not installed"
		}
		return model.Probe{Capabilities: caps, EventKinds: kinds, Detail: detail}, nil
	}
	v := ""
	if m := versionRe.FindStringSubmatch(version.Stdout); m != nil {
		v = m[1]
	}
	status := c.Runner.Run([]string{"claude", "auth", "status"}, run.Options{Env: env, Timeout: quickTimeout})
	parsed, err := model.Loads(status.Stdout)
	auth, ok := parsed.(*model.Dict)
	if err != nil || !ok {
		return model.Probe{Installed: true, Version: v, Capabilities: caps, EventKinds: kinds}, nil
	}
	signedIn := truthy(auth.Get("loggedIn"))
	detail := ""
	if org := auth.Get("orgName"); truthy(org) {
		detail = model.PyStr(org)
	}
	return model.Probe{
		Installed:    true,
		SignedIn:     &signedIn,
		Version:      v,
		Capabilities: caps,
		EventKinds:   kinds,
		Detail:       detail,
	}, nil
}

// Launch passes the prompt on stdin, never in argv, where ps would show it.
func (c *ClaudeCode) Launch(spec model.LaunchSpec) (model.SessionRef, error) {
	argv := append([]string{"claude", "--bg", "-n", spec.Name}, spec.Args...)
	return c.background(argv, spec, nil)
}

// ValidID tells whether id has the form of a session id AttachArgv takes. barn attach refuses any other.
func (c *ClaudeCode) ValidID(id string) bool { return validShortID(id) }

// AttachArgv opens the session in this terminal: `claude attach` while it runs, else `claude --resume` with its
// full id, which carries the conversation on here. It leaves out an id that isn't Claude Code's, so the command
// opens no session.
func (c *ClaudeCode) AttachArgv(ref model.SessionRef) []string {
	argv := append(envArgv(ref.Extra.Get("config_dir")), "claude")
	if !validShortID(ref.ID) {
		errs.Warn(unusable("session id"))
		return append(argv, "attach")
	}
	if running, err := c.Running(ref); err == nil && !running[0] {
		if sessionID := ref.Extra.Get("session_id"); truthy(sessionID) && validSessionID(sessionID) {
			return append(argv, "--resume", sessionID.(string))
		}
	}
	return append(argv, "attach", ref.ID)
}

func (c *ClaudeCode) Stop(ref model.SessionRef) error {
	if !validShortID(ref.ID) {
		return errs.New("E008", ref.On(), unusable("session id"))
	}
	env := envForDir(ref.Extra.Get("config_dir"))
	pid, started := c.process(ref.ID, env)
	done := c.Runner.Run([]string{"claude", "stop", ref.ID}, run.Options{Env: env, Timeout: stopTimeout})
	if done.Returncode == 0 || strings.Contains(done.Stdout+done.Stderr, "No session matching") {
		if started != "" {
			c.waitExit(ref.ID, pid, started)
		} else {
			c.waitGone(ref.ID, env)
		}
		return nil
	}
	problem := firstLine(done.Stderr)
	if problem == "" {
		problem = "claude stop exited " + strconv.Itoa(done.Returncode)
	}
	return errs.New("E008", ref.On(), problem)
}

// process is the pid `claude agents --json` gives the session and its start time, or 0 and "" when the
// list fails, has no pid for it, or ps can't tell.
func (c *ClaudeCode) process(id string, env map[string]*string) (int, string) {
	done := c.Runner.Run([]string{"claude", "agents", "--json"}, run.Options{Env: env, Timeout: quickTimeout})
	if done.Returncode != 0 {
		return 0, ""
	}
	agent := entry(done.Stdout, id)
	if agent == nil {
		return 0, ""
	}
	pid := pidOf(agent.Get("pid"))
	if pid <= 0 {
		return 0, ""
	}
	return pid, run.StartTime(c.Runner, pid)
}

// waitExit waits until the session's process exits: Claude Code drops the session from its list at once
// but its process runs on a while, and a resume meanwhile starts a copy. It only watches the pid: a pid
// that runs with another start time is another process, so the wait ends.
func (c *ClaudeCode) waitExit(id string, pid int, started string) {
	for waited := time.Duration(0); ; waited += pollEvery {
		if run.StartTime(c.Runner, pid) != started {
			return
		}
		if waited >= stopWait {
			errs.Warn("session " + id + " is still stopping")
			return
		}
		sleep(pollEvery)
	}
}

// waitGone, for a session whose process Stop couldn't find, waits until `claude agents --json` no longer
// lists it. The list drops a session before its process exits, so this wait can end too soon. A failing
// list ends the wait.
func (c *ClaudeCode) waitGone(id string, env map[string]*string) {
	for waited := time.Duration(0); ; waited += pollEvery {
		done := c.Runner.Run([]string{"claude", "agents", "--json"}, run.Options{Env: env, Timeout: quickTimeout})
		if done.Returncode != 0 || entry(done.Stdout, id) == nil {
			return
		}
		if waited >= stopWait {
			errs.Warn("session " + id + " is still stopping")
			return
		}
		sleep(pollEvery)
	}
}

// entry is the agents list's entry with the id, or nil. Output that isn't a list holds none.
func entry(stdout, id string) *model.Dict {
	parsed, err := model.Loads(stdout)
	if err != nil {
		return nil
	}
	agents, _ := parsed.([]any)
	for _, a := range agents {
		if agent, ok := a.(*model.Dict); ok && model.PyStr(agent.Get("id")) == id {
			return agent
		}
	}
	return nil
}

// pidOf is a JSON pid as an int, or 0 when it isn't a whole number in range.
func pidOf(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case *big.Int:
		if n.IsInt64() && n.Int64() <= math.MaxInt32 {
			return int(n.Int64())
		}
	}
	return 0
}

// ResumeKeepsArgs marks that a resumed session keeps the arguments it started with: any flag on --resume starts a copy.
func (c *ClaudeCode) ResumeKeepsArgs() {}

func (c *ClaudeCode) Resume(ref model.SessionRef, spec model.LaunchSpec) (model.SessionRef, error) {
	sessionID, err := c.savedID(ref, "resume this session")
	if err != nil {
		return model.SessionRef{}, err
	}
	// Claude Code copies a session that runs, so Resume goes ahead only once it knows the session doesn't.
	running, err := c.Running(ref)
	if err != nil {
		return model.SessionRef{}, err
	}
	if running[0] {
		return model.SessionRef{}, harness.ErrRunning
	}
	// Each session keeps its saved args, and any flag on --resume starts a copy.
	resumed, err := c.background([]string{"claude", "--bg", "--resume", sessionID}, spec, &ref)
	if err == nil && resumed.ID != ref.ID {
		// The session started running after the check. The copy has the prompt, so it's never sent again.
		reason := "the session started running, so Claude Code gave the prompt to a copy, which Barn stopped"
		if err := c.Stop(resumed); err != nil {
			reason = "the session started running, so Claude Code gave the prompt to copy " + resumed.ID + ", which Barn couldn't stop: " + err.Error()
		}
		return model.SessionRef{}, &harness.MaybeSentError{Err: errs.New("E014", spec.Account.On(), reason)}
	}
	return resumed, err
}

//go:embed all:mod
var mod embed.FS

// Send delivers spec's prompt into a running session as a message from another session, which its terminal shows.
// A headless claude runs Barn's mod, whose /barn-send makes the SendMessage tool's delivery with no model turn. It
// runs in the session's permission mode, because Claude Code holds a message from a sender in another mode for
// approval. The flags after the mode leave it only the SendMessage tool, which the delivery needs, and no MCP
// servers, so a mod that didn't load gets one cheap turn that can do no more than the mod would.
func (c *ClaudeCode) Send(ref model.SessionRef, spec model.LaunchSpec) error {
	sessionID, err := c.savedID(ref, "send to this session")
	if err != nil {
		return err
	}
	dir, err := c.writeMod()
	if err != nil {
		return errs.New("E019", ref.ID, err.Error())
	}
	argv := append([]string{"claude", "-p", "--no-session-persistence", "--plugin-dir", dir, "-n", "barn", "--output-format", "json"}, sendMode(ref, spec)...)
	argv = append(argv, "--tools", "SendMessage", "--strict-mcp-config", "--model", "haiku")
	// The prompt goes on stdin, as Launch's does, so ps never shows it.
	message := "/barn-send " + sessionID + " " + spec.Prompt
	env := c.EnvFor(spec.Account)
	for k, v := range spec.Env {
		env[k] = &v
	}
	done := c.Runner.Run(argv, run.Options{Cwd: spec.Folder, Env: env, Stdin: &message, Timeout: bgTimeout})
	result := ""
	if d, err := model.LoadsDict(done.Stdout); err == nil {
		result, _ = d.Get("result").(string)
	}
	switch {
	case result == "barn-send: delivered":
		return nil
	case strings.HasPrefix(result, "barn-send: not delivered: "):
		return errs.New("E019", ref.ID, strings.TrimPrefix(result, "barn-send: not delivered: "))
	}
	reason := "Claude Code didn't run Barn's mod"
	if line := firstLine(done.Stderr); done.Returncode != 0 && line != "" {
		reason = line
	}
	return errs.New("E019", ref.ID, reason)
}

// modeFlags are the flags in args that set a session's permission mode.
func modeFlags(args []string) []string {
	var mode []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--dangerously-skip-permissions", strings.HasPrefix(a, "--permission-mode="), strings.HasPrefix(a, "--settings="):
			mode = append(mode, a)
		case (a == "--permission-mode" || a == "--settings") && i+1 < len(args):
			mode = append(mode, a, args[i+1])
			i++
		}
	}
	return mode
}

// sendMode is the permission mode Send runs in: the session's recorded mode, with no recorded mode spec's. The
// sidecar holds the recorded one, which anyone who can write the task folder can change, so Send keeps its
// permission flags, and a settings file only when spec's args, from the config, recipes and command line, pass it.
func sendMode(ref model.SessionRef, spec model.LaunchSpec) []string {
	trusted := modeFlags(spec.Args)
	if !ref.Extra.Has("mode") {
		return trusted
	}
	recorded := strList(ref.Extra.Get("mode"))
	value := func(i int) bool { return i < len(recorded) && !strings.HasPrefix(recorded[i], "-") }
	passed := func(flag, v string) bool {
		for i := 0; i+1 < len(trusted); i++ {
			if trusted[i] == flag && trusted[i+1] == v {
				return true
			}
		}
		return false
	}
	var mode []string
	for i := 0; i < len(recorded); i++ {
		switch a := recorded[i]; {
		case a == "--dangerously-skip-permissions":
			mode = append(mode, a)
		case strings.HasPrefix(a, "--permission-mode=") && !strings.HasPrefix(strings.TrimPrefix(a, "--permission-mode="), "-"):
			mode = append(mode, a)
		case strings.HasPrefix(a, "--settings=") && slices.Contains(trusted, a):
			mode = append(mode, a)
		case a == "--permission-mode" && value(i+1):
			mode = append(mode, a, recorded[i+1])
			i++
		case a == "--settings" && value(i+1) && passed(a, recorded[i+1]):
			mode = append(mode, a, recorded[i+1])
			i++
		}
	}
	return mode
}

// strList is a list of strings as Extra holds it, before and after a trip through JSON.
func strList(v any) []string {
	switch v := v.(type) {
	case []string:
		return v
	case []any:
		var out []string
		for _, s := range v {
			if s, ok := s.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// writeMod puts Barn's mod, as this build has it, in the adapter's cache folder and gives its folder. Each file
// goes in whole, by a rename, so a claude loading the mod meanwhile never reads half of one.
func (c *ClaudeCode) writeMod() (string, error) {
	dir := filepath.Join(c.CacheDir, "barn-send")
	err := fs.WalkDir(mod, "mod", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := mod.ReadFile(path)
		if err != nil {
			return err
		}
		target := filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(path, "mod/")))
		if st, err := os.Lstat(target); err == nil && st.Mode().IsRegular() {
			if old, err := os.ReadFile(target); err == nil && bytes.Equal(old, data) {
				return nil
			}
		}
		if err := frontmatter.MkdirPrivate(filepath.Dir(filepath.Dir(c.CacheDir)), filepath.Dir(target)); err != nil {
			return err
		}
		return frontmatter.WriteAtomic(target, data)
	})
	return dir, err
}

// refused tells whether Claude Code turned the launch down because the account doesn't trust its folder.
func refused(done run.Completed) bool {
	return !done.TimedOut() && done.Returncode != 0 && refusal(done) != ""
}

// refusal is Claude Code's line saying the folder isn't trusted, which names the folder to trust.
func refusal(done run.Completed) string {
	for _, line := range strings.Split(done.Stdout+"\n"+done.Stderr, "\n") {
		if strings.Contains(strings.ToLower(line), "not trusted") {
			return strings.TrimSpace(line)
		}
	}
	return ""
}

// savedID is the ref's full session id, which --resume takes, or E010 for action when it has no usable one.
func (c *ClaudeCode) savedID(ref model.SessionRef, action string) (string, error) {
	sessionID := ref.Extra.Get("session_id")
	if truthy(sessionID) && validSessionID(sessionID) {
		return sessionID.(string), nil
	}
	if truthy(sessionID) {
		errs.Warn(unusable("session_id"))
	}
	return "", errs.New("E010", c.Name(), action)
}

func (c *ClaudeCode) background(argv []string, spec model.LaunchSpec, old *model.SessionRef) (model.SessionRef, error) {
	account := spec.Account
	env := c.EnvFor(account)
	for k, v := range spec.Env {
		env[k] = &v
	}
	prompt := spec.Prompt
	trustErr := markTrusted(pathStr(account.ConfigDir), spec.Folder)
	done := c.Runner.Run(argv, run.Options{Cwd: spec.Folder, Env: env, Stdin: &prompt, Timeout: bgTimeout})
	var ids []string
	for _, m := range backgrounded.FindAllStringSubmatch(done.Stdout, -1) {
		if validShortID(m[1]) {
			ids = append(ids, m[1])
		}
	}
	if done.Returncode != 0 || len(ids) == 0 {
		var reason string
		if refused(done) {
			reason = refusal(done)
			if trustErr != nil {
				reason += " Barn couldn't mark it trusted: " + trustErr.Error()
			}
		} else if reason = firstLine(done.Stderr); reason == "" {
			reason = "no session id"
		}
		err := errs.New("E014", account.On(), reason)
		if done.TimedOut() || done.Returncode == 0 {
			return model.SessionRef{}, &harness.MaybeSentError{Err: err}
		}
		return model.SessionRef{}, err
	}
	last := ids[len(ids)-1]
	extra := model.NewDict("config_dir", pathStr(account.ConfigDir))
	var sessionID any
	if id := c.sessionID(account, last); id != "" {
		sessionID = id
	} else if old != nil && last == old.ID {
		sessionID = old.Extra.Get("session_id")
	}
	if truthy(sessionID) {
		extra.Set("session_id", sessionID)
	}
	// A session keeps its permission mode when it resumes, and Send needs it.
	if old != nil {
		if mode := old.Extra.Get("mode"); mode != nil {
			extra.Set("mode", mode)
		}
	} else {
		extra.Set("mode", append([]string{}, modeFlags(spec.Args)...))
	}
	return model.SessionRef{Harness: c.Name(), Account: account.Name, ID: last, Extra: extra, StartedAt: clock.Now()}, nil
}

func (c *ClaudeCode) sessionID(account model.Account, shortID string) string {
	done := c.Runner.Run([]string{"claude", "agents", "--json"}, run.Options{Env: c.EnvFor(account), Timeout: quickTimeout})
	parsed, err := model.Loads(done.Stdout)
	if err != nil {
		return ""
	}
	agents, ok := parsed.([]any)
	if !ok {
		return ""
	}
	for _, a := range agents {
		agent, ok := a.(*model.Dict)
		if ok && model.PyStr(agent.Get("id")) == shortID && validSessionID(agent.Get("sessionId")) {
			return agent.Get("sessionId").(string)
		}
	}
	return ""
}

func (c *ClaudeCode) Usage(account model.Account) (*model.Usage, error) {
	if c.usageOff() {
		return nil, nil
	}
	empty, err := os.MkdirTemp("", "tmp")
	if err != nil {
		return nil, errs.New("E000", err)
	}
	done := c.Runner.Run(UsageArgv, run.Options{Cwd: empty, Env: c.EnvFor(account), Timeout: usageTimeout})
	os.RemoveAll(empty)
	// At a limit claude -p exits non-zero, and its rate_limit_event still counts.
	info := rateLimitInfo(done.Stdout)
	if info == nil {
		return nil, nil
	}
	ws, ok := info.Get("unifiedWindows").(*model.Dict)
	if !ok {
		return nil, nil
	}
	found := []model.UsageWindow{}
	for _, w := range windows {
		if d, ok := ws.Get(w.key).(*model.Dict); ok {
			if parsed, ok := window(w.name, d); ok {
				parsed.Minutes = w.minutes
				found = append(found, parsed)
			}
		}
	}
	return &model.Usage{Windows: found, ReadAt: clock.Now()}, nil
}

func rateLimitInfo(stdout string) *model.Dict {
	for _, line := range splitLines(stdout) {
		obj, err := model.Loads(line)
		if err != nil {
			continue
		}
		if d, ok := obj.(*model.Dict); ok && d.Get("type") == "rate_limit_event" {
			info, _ := d.Get("rate_limit_info").(*model.Dict)
			return info
		}
	}
	return nil
}

func window(name string, w *model.Dict) (model.UsageWindow, bool) {
	utilization, ok := w.Lookup("utilization")
	if !ok {
		return model.UsageWindow{}, false
	}
	u, ok := pyFloat(utilization)
	if !ok {
		return model.UsageWindow{}, false
	}
	var resetsAt time.Time
	if resets := w.Get("resetsAt"); resets != nil {
		f, ok := pyFloat(resets)
		if !ok {
			return model.UsageWindow{}, false
		}
		if resetsAt, ok = fromTimestamp(f); !ok {
			return model.UsageWindow{}, false
		}
	}
	status := "unknown"
	if s := w.Get("status"); truthy(s) {
		status = model.PyStr(s)
	}
	return model.UsageWindow{Name: name, UsedPct: round1(u * 100), ResetsAt: resetsAt, Status: status}, true
}

// round1 is Python's round(f, 1): correctly rounded, ties to even.
func round1(f float64) float64 {
	if math.IsInf(f, 0) || math.IsNaN(f) {
		return f
	}
	r, _ := strconv.ParseFloat(strconv.FormatFloat(f, 'f', 1, 64), 64)
	return r
}

// pyFloat is Python's float() of a plain value, or false where Python raises.
func pyFloat(v any) (float64, bool) {
	switch v := v.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	case *big.Int:
		f, _ := new(big.Float).SetInt(v).Float64()
		return f, !math.IsInf(f, 0)
	case string:
		s := strings.TrimFunc(v, isPySpace)
		if strings.ContainsAny(s, "xX") {
			return 0, false
		}
		f, err := strconv.ParseFloat(strings.ReplaceAll(s, "_", ""), 64)
		if err != nil && !strings.Contains(err.Error(), "out of range") {
			return 0, false
		}
		return f, true
	}
	return 0, false
}

// fromTimestamp is datetime.fromtimestamp(f).astimezone(): local time, to the microsecond, or false where
// Python raises.
func fromTimestamp(f float64) (time.Time, bool) {
	if math.IsNaN(f) || math.IsInf(f, 0) || math.Abs(f) > 1e15 {
		return time.Time{}, false
	}
	sec, frac := math.Modf(f)
	us := math.RoundToEven(frac * 1e6)
	if us >= 1e6 {
		sec, us = sec+1, us-1e6
	} else if us < 0 {
		sec, us = sec-1, us+1e6
	}
	t := time.Unix(int64(sec), int64(us)*1000).Local()
	if t.Year() < 1 || t.Year() > 9999 {
		return time.Time{}, false
	}
	return t, true
}

// Running tells whether `claude agents --json`, the list of live sessions, has each session, and whether its
// process runs when the list gives a pid. It reads the list once per account. A background session runs until
// it's stopped, so one that isn't there has ended. The list finds it by its id, or by its full session id, which a
// resume in the foreground keeps under a new id. Barn can't tell when the list fails or isn't a list, or when ps
// can't tell.
func (c *ClaudeCode) Running(refs ...model.SessionRef) ([]bool, error) {
	for _, ref := range refs {
		if !validShortID(ref.ID) {
			return nil, errs.New("E008", ref.On(), unusable("session id"))
		}
	}
	lists := map[string][]any{}
	out := make([]bool, len(refs))
	for i, ref := range refs {
		dir := model.PyStr(ref.Extra.Get("config_dir"))
		agents, read := lists[dir]
		if !read {
			var err error
			if agents, err = c.agents(ref); err != nil {
				return nil, err
			}
			lists[dir] = agents
		}
		running, err := c.listed(agents, ref)
		if err != nil {
			return nil, err
		}
		out[i] = running
	}
	return out, nil
}

// agents is `claude agents --json` on ref's account: the sessions that run there.
func (c *ClaudeCode) agents(ref model.SessionRef) ([]any, error) {
	done := c.Runner.Run([]string{"claude", "agents", "--json"}, run.Options{Env: envForDir(ref.Extra.Get("config_dir")), Timeout: quickTimeout})
	parsed, err := model.Loads(done.Stdout)
	agents, isList := parsed.([]any)
	if done.Returncode != 0 || err != nil || !isList {
		problem := firstLine(done.Stderr)
		if problem == "" {
			problem = "claude agents --json gave no list of sessions"
		}
		return nil, errs.New("E008", ref.On(), problem)
	}
	return agents, nil
}

// listed is whether agents has ref's session, and its process runs when the entry gives a pid.
func (c *ClaudeCode) listed(agents []any, ref model.SessionRef) (bool, error) {
	sessionID, _ := ref.Extra.Get("session_id").(string)
	for _, a := range agents {
		agent, ok := a.(*model.Dict)
		if ok && (model.PyStr(agent.Get("id")) == ref.ID || sessionID != "" && model.PyStr(agent.Get("sessionId")) == sessionID) {
			if pid := pidOf(agent.Get("pid")); pid > 0 {
				return run.Runs(c.Runner, pid)
			}
			return true, nil
		}
	}
	return false, nil
}
