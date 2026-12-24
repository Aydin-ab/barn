// Package hooks runs steps and event handlers: a configured handler, or the step's naive default.
package hooks

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/events"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/harness/registry"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// Steps are the steps a [steps] handler can replace. The list lives in config, which checks [steps].
var Steps = config.Steps

// StepTimeout and EventTimeout bound a step's handler and an event's handler.
var (
	StepTimeout  = 600 * time.Second
	EventTimeout = 60 * time.Second
)

const handlerFailed = "barn.handler_failed"

// Hooks runs the configured handlers. HarnessFor gives the adapter a prompt handler launches on;
// Stderr gets the warnings (os.Stderr when nil). Vars are the command's --var values: a handler gets those
// its file declares under [vars]: in its payload, as the BARN_VAR_ variables its command names, and filled into
// a prompt or message. They are never logged or kept on disk.
type Hooks struct {
	Config     *config.Config
	Runner     run.Runner
	Log        *events.EventLog
	HarnessFor func(name string) (harness.Harness, error)
	Stderr     io.Writer
	Vars       *model.Dict

	// Recipes are the recipes in effect after the config's own handlers, in layer order, set by a command
	// for its task. When nil, Resolve gives each event's task its recipes ("" for no task).
	Recipes []*config.Recipe
	Resolve func(task string) ([]*config.Recipe, error)

	// Task is the task with this name as it is now, nil for none: its account and session are a prompt handler's.
	Task func(name string) *model.Task
}

// Handler is a step's handler in effect, with where it is configured, as steps.open (shell).
type Handler struct {
	Spec  config.HandlerSpec
	Where string
}

func (h *Hooks) recipes(task string) ([]*config.Recipe, error) {
	if h.Recipes != nil || h.Resolve == nil {
		return h.Recipes, nil
	}
	return h.Resolve(task)
}

func recipeWhere(r *config.Recipe, path string, index, count int, kind string) string {
	if count > 1 {
		path += fmt.Sprintf("[%d]", index)
	}
	return fmt.Sprintf("recipe %s %s (%s)", r.Name, path, kind)
}

// Handlers are step's handlers in effect for task, in layer order: the config's, then each recipe's. A
// false, in the config or a recipe, is Barn's built-in: it drops the earlier layers' handlers. An answer
// step has at most one per layer.
func (h *Hooks) Handlers(step, task string) ([]Handler, error) {
	recipes, err := h.recipes(task)
	if err != nil {
		return nil, err
	}
	var out []Handler
	if cs, ok := h.Config.Steps.Get(step).(config.RecipeStep); ok {
		for i, spec := range cs.Handlers {
			out = append(out, Handler{spec, stepWhere(step, i, len(cs.Handlers), spec.Kind)})
		}
	}
	for _, r := range recipes {
		rs, ok := r.Steps.Get(step).(config.RecipeStep)
		if !ok {
			continue
		}
		if rs.Off {
			out = nil
			continue
		}
		for i, spec := range rs.Handlers {
			out = append(out, Handler{spec, recipeWhere(r, "steps."+tomlKey(step), i, len(rs.Handlers), spec.Kind)})
		}
	}
	return out, nil
}

// RunActs runs every handler in effect for an acting step (launch, open, finish), in layer order, with session
// as their session ("" takes the event's data session). The first failure stops them unless keepGoing;
// the failures come back in order.
func (h *Hooks) RunActs(step string, event model.Event, session string, keepGoing bool) []error {
	handlers, err := h.Handlers(step, event.Task)
	if err != nil {
		return []error{err}
	}
	var failures []error
	for _, handler := range handlers {
		if _, err := h.runHandler(handler.Spec, event, StepTimeout, step, session); err != nil {
			failures = append(failures, err)
			if !keepGoing {
				break
			}
		}
	}
	return failures
}

// NewHooks is Hooks with warnings on os.Stderr.
func NewHooks(cfg *config.Config, runner run.Runner, log *events.EventLog, harnessFor func(string) (harness.Harness, error)) *Hooks {
	return &Hooks{Config: cfg, Runner: runner, Log: log, HarnessFor: harnessFor, Stderr: os.Stderr}
}

func (h *Hooks) stderr() io.Writer {
	if h.Stderr == nil {
		return os.Stderr
	}
	return h.Stderr
}

// HasHandler reports whether step has a handler in effect for a command with no task yet.
func (h *Hooks) HasHandler(step string) bool {
	handlers, err := h.Handlers(step, "")
	return err == nil && len(handlers) > 0
}

// RunStep is the step's answer: the latest layer's handler's stdout, trimmed, or its message, falling back to the next
// earlier layer's handler while the answer is empty; def() when no layer has a handler. "" is no answer.
// A prompt handler answers by launching its session, so Barn doesn't fall back past it.
//
// A handler that fails (non-zero exit, timeout) is E009, except for launch, whose non-zero exit is the
// refusal: E009 with the handler's stderr as the reason.
func (h *Hooks) RunStep(step string, event model.Event, def func() (string, error)) (string, error) {
	return h.RunStepFor(step, event, "", def)
}

// RunStepFor is RunStep with session as the handler's session; "" takes the event's data session.
func (h *Hooks) RunStepFor(step string, event model.Event, session string, def func() (string, error)) (string, error) {
	return h.RunStepUntil(step, event, session, def, func(answer string) bool { return answer != "" })
}

// RunStepUntil is RunStepFor where answered says whether a handler's answer stops the fallback.
func (h *Hooks) RunStepUntil(step string, event model.Event, session string, def func() (string, error), answered func(string) bool) (string, error) {
	handlers, err := h.Handlers(step, event.Task)
	if err != nil {
		return "", err
	}
	if len(handlers) == 0 {
		return def()
	}
	answer := ""
	for i := len(handlers) - 1; i >= 0; i-- {
		spec := handlers[i].Spec
		out, err := h.runHandler(spec, event, StepTimeout, step, session)
		if err != nil {
			return "", err
		}
		answer = pyStrip(out)
		if (spec.Kind == "text" || spec.Kind == "file") && answer != "" {
			answer = out
		}
		if spec.Kind == "prompt" || spec.Kind == "switch_to" || answered(answer) {
			return answer, nil
		}
	}
	return answer, nil
}

// RunHandler runs one handler with the event: shell, a message, or prompt (which launches a session).
// step is "" for an event handler. A prompt or switch_to handler answers "".
func (h *Hooks) RunHandler(spec config.HandlerSpec, event model.Event, timeout time.Duration, step string) (string, error) {
	return h.runHandler(spec, event, timeout, step, "")
}

// RunLayer runs one of step's Handlers with session as its session: its answer, trimmed.
func (h *Hooks) RunLayer(step string, handler Handler, event model.Event, session string) (string, error) {
	out, err := h.runHandler(handler.Spec, event, StepTimeout, step, session)
	return pyStrip(out), err
}

func (h *Hooks) runHandler(spec config.HandlerSpec, event model.Event, timeout time.Duration, step, session string) (string, error) {
	label := step
	if label == "" {
		label = event.Kind
	}
	values := scoped(h.values(event, session, step), spec.Vars)
	switch {
	case spec.Kind == "shell":
		out, err := h.shell(spec, event, values, timeout, step, label)
		if err != nil || spec.Skill == "" {
			return out, err
		}
		return withSkill(skill(spec), pyStrip(out)), nil
	case spec.Kind == "skill", spec.Kind == "text", spec.Kind == "file":
		text, err := h.messageText(spec, values, label)
		if err != nil {
			return "", err
		}
		return withSkill(skill(spec), text), nil
	case spec.Kind == "prompt":
		return "", h.prompt(spec, event, values, step, label)
	case spec.Kind == "switch_to" && step == "on_limit":
		return "", nil
	}
	return "", failed(label, spec.Kind+" = "+spec.Value+" works only for on_limit")
}

// values are the run's values by name, as every field gets them: BARN_TEXT, BARN_LINK and barn new's
// BARN_TYPE, BARN_PRIORITY and BARN_DUE only for intake, BARN_COMMAND only for launch, BARN_ATTACH only for open,
// and BARN_VAR_<KEY> for each --var given.
func (h *Hooks) values(event model.Event, session, step string) map[string]string {
	if session == "" {
		session = dataText(event, "session")
	}
	values := map[string]string{
		"BARN_EVENT":     event.Kind,
		"BARN_TASK":      event.Task,
		"BARN_TASK_PATH": dataText(event, "path"),
		"BARN_ACCOUNT":   event.Account,
		"BARN_STEP":      step,
		"BARN_SESSION":   session,
	}
	switch event.Kind {
	case "step.intake":
		values["BARN_TEXT"], values["BARN_LINK"] = dataText(event, "text"), dataText(event, "link")
		values["BARN_TYPE"], values["BARN_PRIORITY"] = dataText(event, "type"), dataText(event, "priority")
		values["BARN_DUE"] = dataText(event, "due")
	case "step.launch":
		values["BARN_COMMAND"] = dataText(event, "command")
	case "step.open":
		values["BARN_ATTACH"] = dataText(event, "attach")
	}
	if h.Vars != nil {
		for _, item := range h.Vars.Items() {
			values[varPrefix+strings.ToUpper(model.PyStr(item.Key))] = model.PyStr(item.Value)
		}
	}
	return values
}

func dataText(event model.Event, key string) string {
	if v := event.Data.Get(key); truthy(v) {
		return model.PyStr(v)
	}
	return ""
}

// scoped is values with only the vars a handler's file declares: each one given, or empty.
func scoped(values map[string]string, declared []string) map[string]string {
	out := make(map[string]string, len(values))
	for name, value := range values {
		if !strings.HasPrefix(name, varPrefix) {
			out[name] = value
		}
	}
	for _, key := range declared {
		name := varPrefix + strings.ToUpper(key)
		out[name] = values[name]
	}
	return out
}

// payload is the JSON a shell handler reads on stdin: the event, plus the vars its file declares that the
// command was given.
func (h *Hooks) payload(event model.Event, declared []string) string {
	d := event.ToDict()
	vars := model.NewDict()
	if h.Vars != nil {
		for _, item := range h.Vars.Items() {
			if slices.Contains(declared, model.PyStr(item.Key)) {
				vars.Set(item.Key, item.Value)
			}
		}
	}
	d.Set("vars", vars)
	return model.Dumps(d)
}

// HandlerFailed is E009, carrying the handler's exit code (nil when it had none) for barn.handler_failed.
type HandlerFailed struct {
	Err    *errs.Error
	Exit   *int
	reason string
}

func (e *HandlerFailed) Error() string { return e.Err.Error() }

func (e *HandlerFailed) Unwrap() error { return e.Err }

// FailureData is barn.handler_failed's data: where the handler is configured (never its text, which can
// hold a token), the step or event (key is "step" or "event"), and the exit code when the handler had one.
func FailureData(where, key, value string, err error) *model.Dict {
	var exit any
	var f *HandlerFailed
	if errors.As(err, &f) && f.Exit != nil {
		exit = *f.Exit
	}
	return model.NewDict("handler", where, key, value, "exit", exit)
}

// FailureReason is what a failed handler's terminal warning says after "<where> failed: ": the last line of
// its stderr, else its exit or why it failed, never the handler's text.
func FailureReason(err error) string {
	var f *HandlerFailed
	if errors.As(err, &f) && f.reason != "" {
		return f.reason
	}
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Message
	}
	return err.Error()
}

// StepWhere names a step's handler by where it is configured and its kind, as steps.open (shell).
func StepWhere(step, kind string) string {
	return "steps." + tomlKey(step) + " (" + kind + ")"
}

func stepWhere(step string, index, count int, kind string) string {
	if count > 1 {
		return fmt.Sprintf("steps.%s[%d] (%s)", tomlKey(step), index, kind)
	}
	return StepWhere(step, kind)
}

func eventWhere(kind string, index int, handlerKind string) string {
	return fmt.Sprintf("events.%s[%d] (%s)", tomlKey(kind), index, handlerKind)
}

func tomlKey(key string) string {
	bare := key != ""
	for _, r := range key {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			bare = false
		}
	}
	if bare {
		return key
	}
	return strconv.Quote(key)
}

// Emit appends event to the log, then runs the [events] handlers for its kind and "*".
//
// Handler failures never come back: each is emitted as barn.handler_failed and written to Stderr as a
// warning. A failure while handling barn.handler_failed is only written, so it can't loop.
func (h *Hooks) Emit(event model.Event) {
	h.append(event)
	type configured struct {
		spec  config.HandlerSpec
		where string
	}
	var specs []configured
	kinds := []string{event.Kind}
	if event.Kind != "*" {
		kinds = append(kinds, "*")
	}
	for _, kind := range kinds {
		for i, spec := range h.handlers(kind) {
			specs = append(specs, configured{spec, eventWhere(kind, i, spec.Kind)})
		}
	}
	recipes, err := h.recipes(event.Task)
	if err != nil {
		fmt.Fprintf(h.stderr(), "barn: warning: %s; only the config's own event handlers run\n", FailureReason(err))
	}
	for _, r := range recipes {
		for _, kind := range kinds {
			list, _ := r.Events.Get(kind).([]config.HandlerSpec)
			for i, spec := range list {
				specs = append(specs, configured{spec, "recipe " + r.Name + " " + eventWhere(kind, i, spec.Kind)})
			}
		}
	}
	var failures []model.Event
	for _, c := range specs {
		spec := c.spec
		_, err := h.RunHandler(spec, event, EventTimeout, "")
		if err == nil {
			continue
		}
		fmt.Fprintf(h.stderr(), "barn: warning: %s failed: %s\n", c.where, FailureReason(err))
		data := FailureData(c.where, "event", event.Kind, err)
		failures = append(failures, model.Event{
			Kind: handlerFailed, Source: "barn", At: clock.Now(), Task: event.Task, Account: event.Account, Data: data,
		})
	}
	if event.Kind != handlerFailed {
		for _, failure := range failures {
			h.Emit(failure)
		}
	}
}

// Listens reports whether an [events] handler for kind is in effect for task: the config's, or one of its recipes'.
// A "*" handler doesn't count.
func (h *Hooks) Listens(kind, task string) (bool, error) {
	if len(h.handlers(kind)) > 0 {
		return true, nil
	}
	recipes, err := h.recipes(task)
	for _, r := range recipes {
		if list, _ := r.Events.Get(kind).([]config.HandlerSpec); len(list) > 0 {
			return true, nil
		}
	}
	return false, err
}

func (h *Hooks) handlers(kind string) []config.HandlerSpec {
	specs, _ := h.Config.Events.Get(kind).([]config.HandlerSpec)
	return specs
}

func (h *Hooks) append(event model.Event) {
	if err := h.Log.Append(event); err != nil {
		var e *errs.Error
		if errors.As(err, &e) {
			fmt.Fprintf(h.stderr(), "barn: warning: %s %s\n", e.Code, e.Message)
			return
		}
		fmt.Fprintf(h.stderr(), "barn: warning: %s\n", err)
	}
}

func (h *Hooks) folder(event model.Event) string {
	if path, ok := event.Data.Get("path").(string); ok && path != "" {
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			return path
		}
	}
	return h.Config.TasksDir
}

const varPrefix = "BARN_VAR_"

// varRef is a reference to a var's variable in a shell command.
var varRef = regexp.MustCompile(varPrefix + `[A-Z0-9_]+`)

// handlerEnv is a shell handler's environment: the run's values as BARN_ variables, and each var its file declares
// that its command names, empty when not given. Every program the handler starts inherits these and a var may
// carry a secret, so a script reads the other declared vars from the JSON on stdin.
func handlerEnv(values map[string]string, command string) map[string]*string {
	env := map[string]*string{}
	for name, value := range values {
		if !strings.HasPrefix(name, varPrefix) {
			env[name] = ptr(value)
		}
	}
	for _, name := range varRef.FindAllString(command, -1) {
		if value, ok := values[name]; ok {
			env[name] = ptr(value)
		}
	}
	return env
}

func (h *Hooks) shell(spec config.HandlerSpec, event model.Event, values map[string]string, timeout time.Duration, step, label string) (string, error) {
	stdin := h.payload(event, spec.Vars)
	env := handlerEnv(values, spec.Value)
	for name, value := range spec.Env {
		env[name] = ptr(value)
	}
	done := h.Runner.Run([]string{"sh", "-c", spec.Value}, run.Options{
		Cwd: h.folder(event), Env: env, Stdin: &stdin, Timeout: timeout,
	})
	if done.Returncode == 0 {
		return done.Stdout, nil
	}
	exit := done.Returncode
	stderr := pyStrip(done.Stderr)
	last := ""
	if lines := splitLines(stderr); len(lines) > 0 {
		last = lines[len(lines)-1]
	}
	if step == "launch" {
		reason := last
		if reason == "" {
			reason = fmt.Sprintf("refused (exit %d)", exit)
		}
		return "", failedExit(label, reason, exit, reason)
	}
	if exit == 124 && strings.HasPrefix(stderr, "timed out") {
		return "", failedExit(label, stderr, exit, last)
	}
	reason := fmt.Sprintf("exit %d", exit)
	short := reason
	if last != "" {
		reason += ": " + last
		short = last
	}
	return "", failedExit(label, reason, exit, short)
}

// messageText is the text of a text or file message, "" for a skill alone. A file's contents go in as written.
func (h *Hooks) messageText(spec config.HandlerSpec, values map[string]string, label string) (string, error) {
	if spec.Kind != "file" {
		return fill(spec, values), nil
	}
	path := h.Config.MessageFile(spec, values)
	data, err := os.ReadFile(path)
	if err != nil {
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			err = pathErr.Err
		}
		return "", failed(label, fmt.Sprintf("can't read %s: %v", path, err))
	}
	return string(data), nil
}

// skill is spec's skill with a recipe's own values filled in.
func skill(spec config.HandlerSpec) string {
	return run.Expand(spec.Skill, func(name string) (string, bool) { return spec.Fill(name, nil) })
}

// fill is spec's prompt or text with Barn's values filled in; any other $NAME stays as written.
func fill(spec config.HandlerSpec, values map[string]string) string {
	return run.Expand(spec.Value, func(name string) (string, bool) { return spec.Fill(name, values) })
}

// withSkill is a message: skill, a space, then text; one of them alone when the other is empty.
func withSkill(skill, text string) string {
	switch {
	case skill == "":
		return text
	case pyStrip(text) == "":
		return skill
	}
	return skill + " " + text
}

// prompt launches the handler's session: a new one, or for session "task" or "fork" the task's current session,
// continued or copied. A "task" session the harness refuses to continue is copied when it can fork. The session
// it starts isn't recorded as the task's.
func (h *Hooks) prompt(spec config.HandlerSpec, event model.Event, values map[string]string, step, label string) error {
	var task *model.Task
	if h.Task != nil && event.Task != "" {
		task = h.Task(event.Task)
	}
	var current *model.SessionRef
	if spec.Session != "" {
		if task != nil {
			current = task.State.Current()
		}
		if current == nil {
			who := event.Task + " has none"
			if event.Task == "" {
				who = "this event has no task"
			}
			return failed(label, fmt.Sprintf("session = %q needs a task with a session, and %s", spec.Session, who))
		}
	}
	on := h.promptAccount(spec, step, task, current)
	if on == "" {
		return failed(label, "the prompt handler has no account, and there's no default_account")
	}
	harnessName, _, err := model.ParseOn(on)
	if err != nil {
		return err
	}
	account, err := h.Config.Account(on)
	if err != nil {
		return err
	}
	name, stepName := event.Task, step
	if name == "" {
		name = "barn"
	}
	if stepName == "" {
		stepName = "event"
	}
	adapter, err := h.HarnessFor(harnessName)
	if err != nil {
		return err
	}
	launch := map[string]string{"BARN_TASK": event.Task, "BARN_TASK_PATH": values["BARN_TASK_PATH"], "BARN_ACCOUNT": on}
	own := maps.Clone(launch)
	maps.Copy(own, spec.Env)
	args := run.ExpandArgs(spec.Args, own)
	// The config's load can't know which harness a task runs on.
	if flag := registry.ReservedArg(harnessName, args); flag != "" {
		return failed(label, "args: "+flag+" is set by Barn; remove it")
	}
	out := model.LaunchSpec{Account: account, Folder: h.folder(event), Prompt: fill(spec, values), Name: name + "-" + stepName,
		Args: append(run.ExpandArgs(h.Config.HarnessArgs(harnessName), launch), args...)}
	switch spec.Session {
	case "task":
		if !harness.Can(adapter, "resume", nil) {
			return errs.New("E010", harnessName, "send a prompt to a task's session")
		}
		out.Folder = h.sessionFolder(task, event)
		_, err = adapter.(harness.Resumer).Resume(*current, out)
		// Claude Code can't continue a session in place while it's running, but it can copy it.
		// A resume that wasn't refused may have sent the prompt, so a copy could run it twice.
		var maybeSent *harness.MaybeSentError
		if err != nil && !errors.As(err, &maybeSent) && harness.Can(adapter, "fork", nil) {
			if _, err = adapter.(harness.Forker).Fork(*current, out); err == nil {
				fmt.Fprintf(h.stderr(), "barn: warning: %s: couldn't continue its session in place, so Barn forked it\n", event.Task)
			}
		}
	case "fork":
		if !harness.Can(adapter, "fork", nil) {
			return errs.New("E010", harnessName, "fork a task's session")
		}
		out.Folder = h.sessionFolder(task, event)
		_, err = adapter.(harness.Forker).Fork(*current, out)
	default:
		_, err = adapter.Launch(out)
	}
	return err
}

// promptAccount is the account a prompt handler runs on: the one of the session it continues or copies, else its own,
// else its task's, else default_account. on_limit skips its task's, which is the one at its limit.
func (h *Hooks) promptAccount(spec config.HandlerSpec, step string, task *model.Task, current *model.SessionRef) string {
	switch {
	case current != nil:
		return current.On()
	case spec.On != "":
		return spec.On
	case step != "on_limit" && task != nil && task.State.On != "":
		return task.State.On
	}
	return h.Config.DefaultOn
}

// sessionFolder is the folder task's session runs in, as reopen finds it, else the event's.
func (h *Hooks) sessionFolder(task *model.Task, event model.Event) string {
	for _, folder := range []string{task.State.Folder, task.FolderKey()} {
		if info, err := os.Stat(folder); folder != "" && err == nil && info.IsDir() {
			return folder
		}
	}
	return h.folder(event)
}

func failed(step, reason string) error {
	return &HandlerFailed{Err: errs.New("E009", step, reason), reason: reason}
}

func failedExit(step, reason string, exit int, short string) error {
	return &HandlerFailed{Err: errs.New("E009", step, reason), Exit: &exit, reason: short}
}

func ptr(s string) *string { return &s }

func truthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case string:
		return v != ""
	case bool:
		return v
	case int:
		return v != 0
	case float64:
		return v != 0
	case []any:
		return len(v) > 0
	case *model.Dict:
		return v.Len() > 0
	}
	return true
}

func pyStrip(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f) })
}

// splitLines splits text at line breaks as Python's str.splitlines does.
func splitLines(text string) []string {
	var lines []string
	start := 0
	runes := []rune(text)
	for i := 0; i < len(runes); i++ {
		switch runes[i] {
		case '\n', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
			lines = append(lines, string(runes[start:i]))
			start = i + 1
		case '\r':
			lines = append(lines, string(runes[start:i]))
			if i+1 < len(runes) && runes[i+1] == '\n' {
				i++
			}
			start = i + 1
		}
	}
	if start < len(runes) {
		lines = append(lines, string(runes[start:]))
	}
	return lines
}
