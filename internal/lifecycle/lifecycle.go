// Package lifecycle is the task lifecycle: new and remove, start, attach, finish, reopen, reset and switch.
//
// Every function changes the task, then emits its task.* event through the hooks.
package lifecycle

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/harness/registry"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/store"
)

const (
	DefaultPrompt  = "Do the task in TASK.md at $BARN_TASK_PATH."
	DefaultHandoff = "Do the task in TASK.md at $BARN_TASK_PATH. Continue where the last session stopped."
)

func warn(format string, args ...any) {
	errs.Warn(fmt.Sprintf(format, args...))
}

// warnMissing is the E010 warning for an optional part h doesn't declare, when the command goes on without it.
func warnMissing(h harness.Harness, capability string) {
	e := errs.New("E010", h.Name(), capability)
	warn("%s %s", e.Code, e.Message)
}

func barnError(err error) (*errs.Error, bool) {
	var e *errs.Error
	ok := errors.As(err, &e)
	return e, ok
}

func hasCode(err error, code string) bool {
	e, ok := barnError(err)
	return ok && e.Code == code
}

// New is the write_task step, then task.created. A nil task when a message on write_task launched a session that
// will write it. With no write_task handler, a name that isn't a valid one but holds two or more words is the start
// of the text, and the task is named from the text.
func New(b *app.Barn, name, text string) (*model.Task, error) {
	var task *model.Task
	restore, err := useRecipes(b, nil)
	if err != nil {
		return nil, err
	}
	defer restore()
	if b.Hooks.HasHandler("write_task") {
		path, err := b.Store.MakeFolder(name)
		if err != nil {
			return nil, err
		}
		event := model.Event{Kind: "step.write_task", Source: "barn", At: clock.Now(), Task: name,
			Data: model.NewDict("text", text, "path", path)}
		written := func(answer string) bool { return answer != "" || isFile(filepath.Join(path, store.TaskFile)) }
		if _, err := b.Hooks.RunStepUntil("write_task", event, "", none, written); err != nil {
			b.Store.Made(path)
			e, ok := barnError(err)
			if !ok || e.Code != "E009" {
				return nil, err
			}
			reason := strings.TrimPrefix(e.Message, "step write_task failed: ")
			return nil, errs.New("E009", "write_task", reason+"; barn remove "+name+" clears it")
		}
		if !isFile(filepath.Join(path, store.TaskFile)) {
			return nil, park(b, b.Store.Load(path))
		}
		if err := b.Store.Made(path); err != nil {
			return nil, err
		}
		task = b.Store.Load(path)
	} else {
		if task, err = create(b, name, text, model.NewDict()); err != nil {
			return nil, err
		}
		name = task.Name
	}
	if err := remember(b, task); err != nil {
		return nil, err
	}
	if _, err := useRecipes(b, task); err != nil {
		return nil, err
	}
	b.Hooks.Emit(model.Event{Kind: "task.created", Source: "barn", At: clock.Now(), Task: name,
		Data: withSession(where(task), task)})
	return task, nil
}

var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// create makes the task's folder with TASK.md. When name isn't a valid name but holds two or more words, the task is
// named from the text: that name, or the first of name-2, name-3 and so on that is free, each at most 40
// characters.
func create(b *app.Barn, name, text string, meta *model.Dict) (*model.Task, error) {
	derived := ""
	if !validName.MatchString(name) && len(strings.Fields(name)) > 1 {
		text = strings.TrimSpace(name + " " + text)
		derived = NameFrom(text)
	}
	if derived == "" {
		return b.Store.Create(name, meta, body(name, text))
	}
	for n := 1; ; n++ {
		candidate := derived
		if n > 1 {
			suffix := fmt.Sprintf("-%d", n)
			candidate = shorten(derived, maxDerived-len(suffix)) + suffix
		}
		task, err := b.Store.Create(candidate, meta, body(candidate, text))
		if !hasCode(err, "E003") {
			return task, err
		}
	}
}

func body(name, text string) string {
	if text == "" {
		return "# " + name + "\n"
	}
	return "# " + name + "\n\n" + text + "\n"
}

const maxDerived = 40

var dashes = regexp.MustCompile(`-+`)

// NameFrom is a task name from text: its lowercase ASCII words joined by dashes, at most 6 words and 40
// characters. Accents go first (é becomes e, ß ss). Within a word, letters, digits and single dashes are kept,
// other characters dropped. "" when text has no such word.
func NameFrom(text string) string {
	name, words := "", 0
	for _, word := range strings.Fields(accents.Replace(strings.ToLower(text))) {
		kept := strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' {
				return r
			}
			return -1
		}, word)
		kept = strings.Trim(dashes.ReplaceAllString(kept, "-"), "-")
		if kept == "" {
			continue
		}
		next := kept
		if name != "" {
			next = name + "-" + kept
		}
		if len(next) > maxDerived {
			if name == "" {
				name = shorten(kept, maxDerived)
			}
			break
		}
		name, words = next, words+1
		if words == 6 {
			break
		}
	}
	return name
}

// accents maps each accented lowercase Latin letter to its plain spelling, such as é to e and ß to ss.
var accents = func() *strings.Replacer {
	var pairs []string
	for plain, accented := range map[string]string{
		"a": "àáâãäåāăą", "c": "çćĉċč", "d": "ďđð", "e": "èéêëēĕėęě", "g": "ĝğġģ", "h": "ĥħ",
		"i": "ìíîïĩīĭįı", "j": "ĵ", "k": "ķ", "l": "ĺļľŀł", "n": "ñńņňŉ", "o": "òóôõöøōŏő",
		"r": "ŕŗř", "s": "śŝşšș", "t": "ţťŧț", "u": "ùúûüũūŭůűų", "w": "ŵ", "y": "ýÿŷ", "z": "źżž",
		"ss": "ß", "ae": "æ", "oe": "œ", "th": "þ",
	} {
		for _, r := range accented {
			pairs = append(pairs, string(r), plain)
		}
	}
	return strings.NewReplacer(pairs...)
}()

// shorten cuts name to at most max characters, without a dash at the end.
func shorten(name string, max int) string {
	if len(name) > max {
		name = strings.TrimRight(name[:max], "-")
	}
	return name
}

func Remove(b *app.Barn, name string) (*model.Task, error) {
	task, err := b.Store.FindExact(name)
	if err != nil {
		return nil, err
	}
	if err := b.Store.CheckWritable(task); err != nil {
		return nil, err
	}
	if err := need(task, "remove"); err != nil {
		return nil, err
	}
	restore, err := useRecipes(b, task)
	if err != nil {
		return nil, err
	}
	defer restore()
	if err := b.Store.Remove(task); err != nil {
		return nil, err
	}
	b.Hooks.Emit(model.Event{Kind: "task.removed", Source: "barn", At: clock.Now(), Task: task.Name,
		Data: withWorkDir(withSession(where(task), task), task.State.Folder)})
	return task, nil
}

// Start is todo → in progress: steps choose_account, check_launch, setup_folder, start_message; launch; task.started;
// step open_session. An empty on lets choose_account pick; an empty folder lets setup_folder pick.
func Start(b *app.Barn, name, on, folder string, args []string, open bool) (*model.Task, error) {
	task, err := b.Store.Find(name)
	if err != nil {
		return nil, err
	}
	if err := b.Store.CheckWritable(task); err != nil {
		return nil, err
	}
	if err := need(task, "start"); err != nil {
		return nil, err
	}
	restore, err := useRecipes(b, task)
	if err != nil {
		return nil, err
	}
	defer restore()
	if on == "" {
		if on, err = choose(b, task, ""); err != nil {
			return nil, err
		}
	}
	account, err := b.Account(on)
	if err != nil {
		return nil, err
	}
	if err := CheckArgs(on, args); err != nil {
		return nil, err
	}
	h, err := b.Harness(account.Harness)
	if err != nil {
		return nil, err
	}
	if err := checkProbe(h, account, on); err != nil {
		return nil, err
	}
	if err := checkLaunch(b, task, on, "start"); err != nil {
		return nil, err
	}

	if task, err = b.Store.SetStatus(task, model.InProgress); err != nil {
		return nil, err
	}
	at, ref, err := func() (string, model.SessionRef, error) {
		at, err := setup(b, task, on, "", folder, "")
		if err != nil {
			return "", model.SessionRef{}, err
		}
		prompt, err := b.Hooks.RunStep("start_message", stepEvent("start_message", task, on, "work_dir", at), none)
		if err != nil {
			return "", model.SessionRef{}, err
		}
		launch := launchArgs(b, task, on, args)
		spec := model.LaunchSpec{Account: account, Folder: at, Prompt: orDefault(prompt, DefaultPrompt, task),
			Name: task.Name, Args: launch}
		ref, err := h.Launch(spec)
		return at, ref, err
	}()
	if err != nil {
		rollback(b, task, model.Todo)
		return nil, err
	}

	b.Remember(task)
	state := &task.State
	state.On, state.Folder, state.StartedAt, state.FinishedAt = on, at, clock.Now(), time0
	state.Sessions = append(state.Sessions, ref)
	if err := b.Store.SaveState(task); err != nil {
		return nil, err
	}
	data := model.NewDict("work_dir", at, "session_id", ref.ID, "path", task.Path)
	b.Hooks.Emit(model.Event{Kind: "task.started", Source: "barn", At: clock.Now(), Task: task.Name, Account: on, Data: data})
	if b.Started != nil {
		b.Started()
	}
	if open {
		if err := openStep(b, task, h, ref); err != nil {
			return nil, err
		}
	}
	return task, nil
}

// Attach opens one of the task's sessions in this terminal, in the task's folder: the harness may look for a
// stopped session where it ran.
func Attach(b *app.Barn, name, session string) (int, error) {
	_, argv, folder, err := AttachArgv(b, name, session)
	if err != nil {
		return 0, err
	}
	return b.Runner.Exec(argv, run.Options{Cwd: folder}), nil
}

// AttachArgv is the task, the command that opens one of its sessions, and the folder to run it in: the task's
// folder. The session is the current one, or the one whose id is session or starts with it. E013 when there's
// none, or when the sidecar's id isn't one the harness gives: without an id the harness would open its own
// session picker.
func AttachArgv(b *app.Barn, name, session string) (*model.Task, []string, string, error) {
	task, err := b.Store.Find(name)
	if err != nil {
		return nil, nil, "", err
	}
	ref, err := pickSession(task, session)
	if err != nil {
		return nil, nil, "", err
	}
	h, err := b.Harness(ref.Harness)
	if err != nil {
		return nil, nil, "", err
	}
	if ids, ok := h.(interface{ ValidID(id string) bool }); ok && !ids.ValidID(ref.ID) {
		e := errs.New("E013", task.Name)
		e.Message += fmt.Sprintf(": %q in .barn.json isn't a %s session id", ref.ID, ref.Harness)
		return nil, nil, "", e
	}
	if ref.Unreachable {
		return nil, nil, "", unreachable(*ref)
	}
	folder := task.State.Folder
	if folder == "" || !isDir(folder) {
		folder = task.Path
	}
	return task, h.AttachArgv(*ref), folder, nil
}

// pickSession is the task's current session, or with id, the one whose id is id or the only one that starts with it.
func pickSession(task *model.Task, id string) (*model.SessionRef, error) {
	if id == "" {
		if ref := task.State.Current(); ref != nil {
			return ref, nil
		}
		return nil, errs.New("E013", task.Name)
	}
	var found []*model.SessionRef
	for i := range task.State.Sessions {
		ref := &task.State.Sessions[i]
		if ref.ID == id {
			return ref, nil
		}
		if strings.HasPrefix(ref.ID, id) {
			found = append(found, ref)
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	e := errs.New("E013", task.Name)
	if len(found) == 0 {
		e.Message += fmt.Sprintf(": no id starts with %q", id)
	} else {
		e.Message += fmt.Sprintf(": several ids start with %q", id)
	}
	return nil, e
}

// Finish is step check_finish; stop the current session unless keepSession; → done; task.finished with data
// stopped.
func Finish(b *app.Barn, name string, force, keepSession bool) (*model.Task, error) {
	task, err := b.Store.Find(name)
	if err != nil {
		return nil, err
	}
	if err := b.Store.CheckWritable(task); err != nil {
		return nil, err
	}
	if err := need(task, "finish"); err != nil {
		return nil, err
	}
	restore, err := useRecipes(b, task)
	if err != nil {
		return nil, err
	}
	defer restore()
	for _, err := range b.Hooks.RunActs("check_finish", stepEvent("check_finish", task, task.State.On), sessionID(task), force) {
		e, ok := barnError(err)
		if !ok || e.Code != "E009" || !force {
			return nil, err
		}
		warn("%s %s; finishing anyway (--force)", e.Code, e.Message)
	}
	stopped := false
	if ref := task.State.Current(); !keepSession && ref != nil {
		warning := fmt.Sprintf("session %s on %s is still running: {message}", ref.ID, ref.On())
		if stopped, err = stop(b, *ref, warning); err != nil {
			return nil, err
		}
	}
	if task, err = b.Store.SetStatus(task, model.Done); err != nil {
		return nil, err
	}
	if cur := task.State.Current(); stopped && cur != nil {
		cur.Ended = "stopped"
	}
	task.State.FinishedAt = clock.Now()
	task.State.Recipes, task.State.NoRecipes = nil, nil
	if err := b.Store.SaveState(task); err != nil {
		return nil, err
	}
	data := withWorkDir(withSession(model.NewDict("path", task.Path, "stopped", stopped), task), task.State.Folder)
	b.Hooks.Emit(model.Event{Kind: "task.finished", Source: "barn", At: clock.Now(), Task: task.Name,
		Account: task.State.On, Data: data})
	return task, nil
}

func Reopen(b *app.Barn, name string, fresh, open bool, args []string) (*model.Task, error) {
	task, err := b.Store.Find(name)
	if err != nil {
		return nil, err
	}
	if err := b.Store.CheckWritable(task); err != nil {
		return nil, err
	}
	if err := need(task, "reopen"); err != nil {
		return nil, err
	}
	// Barn can't resume a session it can't reach, nor start a fresh one beside it while it runs.
	if cur := task.State.Current(); cur != nil && cur.Unreachable && (!fresh || cur.Ended == "") {
		return nil, unreachable(*cur)
	}
	restore, err := useRecipes(b, task)
	if err != nil {
		return nil, err
	}
	defer restore()
	var current *model.SessionRef
	if cur := task.State.Current(); cur != nil {
		copied := *cur
		current = &copied
	}
	on := ""
	if current != nil {
		on = current.On()
	} else if on, err = choose(b, task, ""); err != nil {
		return nil, err
	}
	account, err := b.Account(on)
	if err != nil {
		return nil, err
	}
	if err := CheckArgs(on, args); err != nil {
		return nil, err
	}
	h, err := b.Harness(account.Harness)
	if err != nil {
		return nil, err
	}
	probe, err := h.Probe(account)
	if err != nil {
		return nil, err
	}
	if err := probeProblem(probe, on); err != nil {
		return nil, err
	}
	if !fresh && current != nil {
		if err := checkResumeArgs(h, args); err != nil {
			return nil, err
		}
	}
	if err := checkLaunch(b, task, on, "reopen"); err != nil {
		return nil, err
	}
	if task, err = b.Store.SetStatus(task, model.InProgress); err != nil {
		return nil, err
	}
	stopped := false
	if fresh && current != nil && current.Ended == "" {
		warning := fmt.Sprintf("session %s on %s is still running: {message}", current.ID, current.On())
		if stopped, err = stop(b, *current, warning); err != nil {
			rollback(b, task, model.Done)
			return nil, err
		}
	}
	at, ref, err := relaunch(b, task, current, account, h, probe, fresh, args)
	if cur := task.State.Current(); stopped && cur != nil {
		cur.Ended = "stopped"
	}
	if err != nil {
		if stopped {
			if serr := b.Store.SaveState(task); serr != nil {
				warn("session %s was stopped but %s couldn't record it: %v", current.ID, store.Sidecar, serr)
			}
		}
		rollback(b, task, model.Done)
		if e, ok := barnError(err); ok && e.Code == "E010" && strings.HasSuffix(e.Message, sendWhileRunning) {
			return nil, errs.New("E010", h.Name(), sendWhileRunning+": try again once its turn ends, or add --fresh")
		}
		return nil, err
	}

	state := &task.State
	state.On, state.Folder, state.StartedAt, state.FinishedAt = on, at, clock.Now(), time0
	if current != nil && ref.ID == current.ID {
		state.Sessions[len(state.Sessions)-1] = ref
	} else {
		state.Sessions = append(state.Sessions, ref)
	}
	if err := b.Store.SaveState(task); err != nil {
		return nil, err
	}
	b.Hooks.Emit(model.Event{Kind: "task.reopened", Source: "barn", At: clock.Now(), Task: task.Name, Account: on,
		Data: withSession(where(task), task)})
	if b.Started != nil {
		b.Started()
	}
	if open {
		if err := openStep(b, task, h, ref); err != nil {
			return nil, err
		}
	}
	return task, nil
}

// Restart is step check_launch; stop the current session; resume it in place on its account with the continue_message,
// or launch a new session when fresh; task.restarted with data. A relaunch that fails leaves the session recorded as
// stopped, for barn restore.
func Restart(b *app.Barn, name string, fresh, open bool, args []string) (*model.Task, error) {
	task, err := b.Store.Find(name)
	if err != nil {
		return nil, err
	}
	if err := b.Store.CheckWritable(task); err != nil {
		return nil, err
	}
	if err := need(task, "restart"); err != nil {
		return nil, err
	}
	current := task.State.Current()
	if current == nil {
		return nil, errs.New("E013", task.Name)
	}
	previous := *current
	restore, err := useRecipes(b, task)
	if err != nil {
		return nil, err
	}
	defer restore()
	on := previous.On()
	account, err := b.Account(on)
	if err != nil {
		return nil, err
	}
	if err := CheckArgs(on, args); err != nil {
		return nil, err
	}
	h, err := b.Harness(account.Harness)
	if err != nil {
		return nil, err
	}
	probe, err := h.Probe(account)
	if err != nil {
		return nil, err
	}
	if err := probeProblem(probe, on); err != nil {
		return nil, err
	}
	if !harness.Can(h, "stop", &probe) {
		return nil, errs.New("E010", h.Name(), "stop this session")
	}
	if !fresh {
		if err := checkResumeArgs(h, args); err != nil {
			return nil, err
		}
	}
	if err := checkLaunch(b, task, on, "restart"); err != nil {
		return nil, err
	}
	if previous.Unreachable {
		return nil, unreachable(previous)
	}
	if err := h.(harness.Stopper).Stop(previous); err != nil {
		return nil, err
	}
	at, ref, err := relaunch(b, task, &previous, account, h, probe, fresh, args)
	state := &task.State
	if err != nil {
		state.Current().Ended = "stopped"
		if serr := b.Store.SaveState(task); serr != nil {
			warn("session %s was stopped but %s couldn't record it: %v", previous.ID, store.Sidecar, serr)
		}
		return nil, err
	}
	state.On, state.Folder = on, at
	if ref.ID == previous.ID {
		state.Sessions[len(state.Sessions)-1] = ref
	} else {
		state.Current().Ended = "stopped"
		state.Sessions = append(state.Sessions, ref)
	}
	if err := b.Store.SaveState(task); err != nil {
		return nil, err
	}
	data := withSession(where(task), task)
	data.Set("previous_session_id", previous.ID)
	b.Hooks.Emit(model.Event{Kind: "task.restarted", Source: "barn", At: clock.Now(), Task: task.Name, Account: on, Data: data})
	if b.Started != nil {
		b.Started()
	}
	if open {
		if err := openStep(b, task, h, ref); err != nil {
			return nil, err
		}
	}
	return task, nil
}

// Reset stops the current session unless keepSession, as Finish does; → todo; task.reset with data
// stopped.
func Reset(b *app.Barn, name string, keepSession bool) (*model.Task, error) {
	task, err := b.Store.Find(name)
	if err != nil {
		return nil, err
	}
	if err := b.Store.CheckWritable(task); err != nil {
		return nil, err
	}
	if err := need(task, "reset"); err != nil {
		return nil, err
	}
	restore, err := useRecipes(b, task)
	if err != nil {
		return nil, err
	}
	defer restore()
	stopped := false
	if ref := task.State.Current(); !keepSession && ref != nil {
		warning := fmt.Sprintf("session %s on %s is still running: {message}", ref.ID, ref.On())
		if stopped, err = stop(b, *ref, warning); err != nil {
			return nil, err
		}
	}
	on, folder := task.State.On, task.State.Folder
	if task, err = b.Store.SetStatus(task, model.Todo); err != nil {
		return nil, err
	}
	if cur := task.State.Current(); stopped && cur != nil {
		cur.Ended = "stopped"
	}
	task.State.On, task.State.Folder, task.State.StartedAt = "", "", time0
	if err := b.Store.SaveState(task); err != nil {
		return nil, err
	}
	b.Hooks.Emit(model.Event{Kind: "task.reset", Source: "barn", At: clock.Now(), Task: task.Name, Account: on,
		Data: withWorkDir(withSession(model.NewDict("path", task.Path, "stopped", stopped), task), folder)})
	return task, nil
}

// Switch keeps the task in progress: step continue_message, stop the current session where the adapter can, launch
// on to.
func Switch(b *app.Barn, name, to string, open bool, args []string) (*model.Task, error) {
	task, _, err := SwitchStopped(b, name, to, open, args)
	return task, err
}

// SwitchStopped is Switch, plus whether the old session was stopped (false when it may still be running).
func SwitchStopped(b *app.Barn, name, to string, open bool, args []string) (*model.Task, bool, error) {
	return switchFor(b, "switch", name, to, open, args)
}

// SwitchAtLimit is Switch for barn watch, which switches a task at a limit: its check_launch step gets the command watch.
func SwitchAtLimit(b *app.Barn, name, to string, open bool, args []string) (*model.Task, error) {
	task, _, err := switchFor(b, "watch", name, to, open, args)
	return task, err
}

func switchFor(b *app.Barn, command, name, to string, open bool, args []string) (*model.Task, bool, error) {
	task, err := b.Store.Find(name)
	if err != nil {
		return nil, false, err
	}
	if err := b.Store.CheckWritable(task); err != nil {
		return nil, false, err
	}
	if err := need(task, "switch"); err != nil {
		return nil, false, err
	}
	// A new session beside one Barn can't stop would put two agents in one folder.
	if cur := task.State.Current(); cur != nil && cur.Ended == "" && cur.Unreachable {
		return nil, false, unreachable(*cur)
	}
	restore, err := useRecipes(b, task)
	if err != nil {
		return nil, false, err
	}
	defer restore()
	account, err := b.Account(to)
	if err != nil {
		return nil, false, err
	}
	if err := CheckArgs(to, args); err != nil {
		return nil, false, err
	}
	h, err := b.Harness(account.Harness)
	if err != nil {
		return nil, false, err
	}
	if err := checkProbe(h, account, to); err != nil {
		return nil, false, err
	}
	state := &task.State
	old := state.Current()
	fromOn := state.On
	if fromOn == "" && old != nil {
		fromOn = old.On()
	}
	if to == fromOn {
		return nil, false, errs.New("E004", task.Name, task.Status.Label(), "another harness:account")
	}
	if err := checkLaunch(b, task, to, command); err != nil {
		return nil, false, err
	}

	at := state.Folder
	if at == "" {
		at = task.Path
	}
	var previous any
	oldID := ""
	if old != nil {
		previous, oldID = old.ID, old.ID
	}
	if !isDir(at) {
		if at, err = setup(b, task, to, oldID, "", task.Path); err != nil {
			return nil, false, err
		}
	}
	prompt, err := b.Hooks.RunStepFor("continue_message", stepEvent("continue_message", task, to, "work_dir", at), oldID, none)
	if err != nil {
		return nil, false, err
	}
	launch := launchArgs(b, task, to, args)
	spec := model.LaunchSpec{Account: account, Folder: at, Prompt: orDefault(prompt, DefaultHandoff, task),
		Name: task.Name, Args: launch}
	stopped := false
	if old != nil {
		if stopped, err = stop(b, *old, "{code} {message}"); err != nil {
			return nil, false, err
		}
	}
	ref, err := h.Launch(spec)
	if err != nil {
		if stopped {
			old.Ended = "stopped"
			if serr := b.Store.SaveState(task); serr != nil {
				warn("session %s was stopped but %s couldn't record it: %v", old.ID, store.Sidecar, serr)
			}
		}
		e, ok := barnError(err)
		switch {
		case ok && e.Code == "E014":
			return nil, false, err
		case ok:
			return nil, false, errs.New("E014", to, e.Message)
		default:
			return nil, false, errs.New("E014", to, err.Error())
		}
	}

	if old != nil {
		old.Ended = "switched"
	}
	state.On, state.Folder = to, at
	state.Sessions = append(state.Sessions, ref)
	if err := b.Store.SaveState(task); err != nil {
		return nil, false, err
	}
	var from any
	if fromOn != "" {
		from = fromOn
	}
	data := model.NewDict("from", from, "to", to, "session_id", ref.ID, "previous_session_id", previous, "path", task.Path)
	b.Hooks.Emit(model.Event{Kind: "task.switched", Source: "barn", At: clock.Now(), Task: task.Name, Account: to,
		Data: data})
	if b.Started != nil {
		b.Started()
	}
	if open {
		if err := openStep(b, task, h, ref); err != nil {
			return nil, false, err
		}
	}
	return task, stopped, nil
}

var time0 time.Time

// badArg is a bad argument that shows only once the command knows the account it launches on. The CLI prints it
// with the command's usage and exits 2.
type badArg string

func (e badArg) Error() string { return string(e) }
func (e badArg) Usage() string { return string(e) }

// CheckArgs refuses a flag after -- that Barn sets itself on the harness of on.
func CheckArgs(on string, args []string) error {
	harnessName, _, _ := strings.Cut(on, ":")
	if flag := registry.ReservedArg(harnessName, args); flag != "" {
		return badArg(fmt.Sprintf("args after --: Barn sets %s, so remove it", flag))
	}
	return nil
}

// useRecipes puts task's recipes in effect for the command's steps and events (a nil task has no TASK.md
// yet). It gives what puts the earlier ones back.
func useRecipes(b *app.Barn, task *model.Task) (func(), error) {
	applied, err := b.TaskRecipes(task)
	if err != nil {
		return func() {}, err
	}
	previous := b.Hooks.Recipes
	b.Hooks.Recipes = app.InEffect(applied)
	return func() { b.Hooks.Recipes = previous }, nil
}

// park keeps the picks in the parked sidecar of a task whose intake still runs, so its folder stays empty.
func park(b *app.Barn, task *model.Task) error {
	if len(b.RecipePicks) == 0 && len(b.RecipeDrops) == 0 {
		return nil
	}
	b.Remember(task)
	return b.Store.Park(task)
}

// remember saves the command's picks and drops, if any, in task's sidecar, as new does.
func remember(b *app.Barn, task *model.Task) error {
	if len(b.RecipePicks) == 0 && len(b.RecipeDrops) == 0 {
		return nil
	}
	b.Remember(task)
	return b.Store.SaveState(task)
}

// rollback sets task back to status after a failure past the status change. The caller returns the original
// error. A failed rollback only warns.
func rollback(b *app.Barn, task *model.Task, status model.Status) {
	if _, err := b.Store.SetStatus(task, status); err != nil {
		warn("couldn't set %s back to %s (%v)", task.Name, status.Label(), err)
	}
}

func none() (string, error) { return "", nil }

// where is a task.* event's data: the task folder, which event handlers get as their folder and
// BARN_TASK_PATH.
func where(task *model.Task) *model.Dict {
	return model.NewDict("path", task.Path)
}

// withWorkDir adds work_dir to the data of an event that ends a task's run: where its session ran, or null.
func withWorkDir(data *model.Dict, folder string) *model.Dict {
	var at any
	if folder != "" {
		at = folder
	}
	data.Set("work_dir", at)
	return data
}

// withSession adds session_id to a task.* event's data: the task's current session, or null.
func withSession(data *model.Dict, task *model.Task) *model.Dict {
	var session any
	if task != nil {
		if id := sessionID(task); id != "" {
			session = id
		}
	}
	data.Set("session_id", session)
	return data
}

func sessionID(task *model.Task) string {
	if ref := task.State.Current(); ref != nil {
		return ref.ID
	}
	return ""
}

// TaskStatuses are the statuses each command takes its task in. A command that isn't here takes any.
var TaskStatuses = map[string][]model.Status{
	"start":   {model.Todo},
	"switch":  {model.InProgress},
	"finish":  {model.InProgress},
	"reset":   {model.InProgress},
	"reopen":  {model.Done},
	"restore": {model.InProgress},
	"restart": {model.InProgress},
	"remove":  {model.Todo, model.Done},
}

// need is E004 when task isn't in a status that command takes.
func need(task *model.Task, command string) error {
	var labels []string
	for _, status := range TaskStatuses[command] {
		if task.Status == status {
			return nil
		}
		labels = append(labels, status.Label())
	}
	return errs.New("E004", task.Name, task.Status.Label(), strings.Join(labels, " or "))
}

// checkLaunch runs the check_launch step before command launches a session on on: every layer's handlers, and the
// first that exits non-zero refuses the launch.
func checkLaunch(b *app.Barn, task *model.Task, on, command string) error {
	if failures := b.Hooks.RunActs("check_launch", stepEvent("check_launch", task, on, "command", command), "", false); len(failures) > 0 {
		return failures[0]
	}
	return nil
}

// stepEvent is the event a step's handler gets: kind step.<step>, never logged. data is key, value pairs.
func stepEvent(step string, task *model.Task, on string, data ...string) model.Event {
	d := model.NewDict("path", task.Path)
	for i := 0; i+1 < len(data); i += 2 {
		d.Set(data[i], data[i+1])
	}
	return model.Event{Kind: "step." + step, Source: "barn", At: clock.Now(), Task: task.Name, Account: on, Data: d}
}

func orDefault(prompt, template string, task *model.Task) string {
	if prompt != "" {
		return prompt
	}
	return run.Expand(template, func(name string) (string, bool) { return task.Path, name == "BARN_TASK_PATH" })
}

func choose(b *app.Barn, task *model.Task, session string) (string, error) {
	def := b.Config.DefaultOn
	on, err := b.Hooks.RunStepFor("choose_account", stepEvent("choose_account", task, ""), session, func() (string, error) { return def, nil })
	if err != nil {
		return "", err
	}
	if on == "" {
		on = def
	}
	if on == "" {
		return "", errs.New("E007", "(none): pass --account or set default_account")
	}
	return on, nil
}

func checkProbe(h harness.Harness, account model.Account, on string) error {
	probe, err := h.Probe(account)
	if err != nil {
		return err
	}
	return probeProblem(probe, on)
}

func probeProblem(probe model.Probe, on string) error {
	if !probe.Installed {
		return errs.New("E008", on, "not installed")
	}
	if probe.SignedIn != nil && !*probe.SignedIn {
		return errs.New("E008", on, "not signed in")
	}
	return nil
}

func setup(b *app.Barn, task *model.Task, on, session, folder, def string) (string, error) {
	if folder == "" {
		answer, err := b.Hooks.RunStepFor("setup_folder", stepEvent("setup_folder", task, on), session, none)
		if err != nil {
			return "", err
		}
		if answer != "" {
			folder = joinPath(task.Path, expandUser(answer))
		}
	}
	at := folder
	for _, next := range []string{def, task.WorkDirKey(), task.Path} {
		if at == "" {
			at = next
		}
	}
	if !isDir(at) {
		return "", errs.New("E009", "setup_folder", "no folder "+at)
	}
	return absolute(at), nil
}

// launchArgs are a task session's harness arguments: the config's [harness.<h>] args, then each recipe in
// effect's with its own values too, expanded for this launch, then the command line's after --, as they are.
func launchArgs(b *app.Barn, task *model.Task, on string, extra []string) []string {
	harnessName, _, _ := strings.Cut(on, ":")
	launch := map[string]string{"BARN_TASK": task.Name, "BARN_TASK_PATH": task.Path, "BARN_ACCOUNT": on}
	args := run.ExpandArgs(b.Config.HarnessArgs(harnessName), launch)
	for _, r := range b.Hooks.Recipes {
		recipeArgs, _ := r.Args.Get(harnessName).([]string)
		own := r.Env()
		maps.Copy(own, launch)
		args = append(args, run.ExpandArgs(recipeArgs, own)...)
	}
	return append(args, extra...)
}

// openStep is the open_session step: the attach command in this terminal, or the open handlers, which get it as
// BARN_ATTACH.
func openStep(b *app.Barn, task *model.Task, h harness.Harness, ref model.SessionRef) error {
	argv := h.AttachArgv(ref)
	handlers, err := b.Hooks.Handlers("open_session", task.Name)
	if err != nil {
		return err
	}
	if len(handlers) == 0 {
		b.Runner.Exec(argv, run.Options{})
		return nil
	}
	folder := task.State.Folder
	if folder == "" {
		folder = task.Path
	}
	event := stepEvent("open_session", task, ref.On(), "work_dir", folder, "attach", shlexJoin(argv))
	for _, err := range b.Hooks.RunActs("open_session", event, ref.ID, true) {
		e, ok := barnError(err)
		if !ok {
			return err
		}
		warn("%s %s", e.Code, e.Message)
	}
	return nil
}

// stop stops ref when its adapter declares stop. An E008 from stop is a warning, with {code} and {message}
// in warning filled in. True when stopped.
func stop(b *app.Barn, ref model.SessionRef, warning string) (bool, error) {
	if ref.Unreachable {
		e := unreachable(ref)
		warn("%s", strings.NewReplacer("{code}", e.Code, "{message}", e.Message).Replace(warning))
		return false, nil
	}
	h, err := b.Harness(ref.Harness)
	if err != nil {
		return false, err
	}
	var probe *model.Probe
	account, err := b.Account(ref.On())
	if err == nil {
		p, perr := h.Probe(account)
		if perr != nil {
			return false, perr
		}
		probe = &p
	} else if !hasCode(err, "E007") {
		return false, err
	}
	if !harness.Can(h, "stop", probe) {
		warnMissing(h, "stop this session")
		return false, nil
	}
	if err := h.(harness.Stopper).Stop(ref); err != nil {
		e, ok := barnError(err)
		if !ok || e.Code != "E008" {
			return false, err
		}
		warn("%s", strings.NewReplacer("{code}", e.Code, "{message}", e.Message).Replace(warning))
		return false, nil
	}
	return true, nil
}

// unreachable is E008 for a session whose sidecar names a sign-in folder the config doesn't list: Barn won't run
// the harness with an unlisted folder's settings, so it can't reach the session.
func unreachable(ref model.SessionRef) *errs.Error { return ref.ErrUnreachable() }

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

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

// joinPath is pathlib's a / b: b when it is absolute, with "." parts and repeated slashes dropped and ".."
// kept.
func joinPath(a, b string) string {
	if !filepath.IsAbs(b) {
		b = a + "/" + b
	}
	return purePath(b)
}

func purePath(p string) string {
	parts := []string{}
	for _, part := range strings.Split(p, "/") {
		if part != "" && part != "." {
			parts = append(parts, part)
		}
	}
	joined := strings.Join(parts, "/")
	if strings.HasPrefix(p, "/") {
		return "/" + joined
	}
	if joined == "" {
		return "."
	}
	return joined
}

// absolute is pathlib's Path.absolute(): the path joined to the working folder, not resolved.
func absolute(p string) string {
	if filepath.IsAbs(p) {
		return purePath(p)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return purePath(p)
	}
	return joinPath(cwd, p)
}

var unsafeShell = regexp.MustCompile(`[^\w@%+=:,./-]`)

func shlexQuote(s string) string {
	if s == "" {
		return "''"
	}
	if !unsafeShell.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

func shlexJoin(argv []string) string {
	quoted := make([]string, len(argv))
	for i, a := range argv {
		quoted[i] = shlexQuote(a)
	}
	return strings.Join(quoted, " ")
}

// sendWhileRunning is what a harness without live messages can't do for a session that still runs.
const sendWhileRunning = "send a prompt to a session that's still running"

const resumeArgs = "give a resumed session new arguments: add --fresh to start a new session with them"

// checkResumeArgs refuses args that resuming a session on h would drop.
func checkResumeArgs(h harness.Harness, args []string) error {
	if _, keeps := h.(harness.ArgsKeeper); keeps && len(args) > 0 {
		return errs.New("E010", h.Name(), resumeArgs)
	}
	return nil
}

// relaunch brings a task's session back on account: in the task's folder, after setup when that folder is gone,
// with the continue_message. It resumes current where the harness can, unless fresh, and else starts a new session.
// It gives the folder and the session.
func relaunch(b *app.Barn, task *model.Task, current *model.SessionRef, account model.Account, h harness.Harness,
	probe model.Probe, fresh bool, args []string) (string, model.SessionRef, error) {
	on, previous := account.On(), ""
	if current != nil {
		previous = current.ID
	}
	at := task.State.Folder
	if at == "" {
		at = task.WorkDirKey()
	}
	if at == "" || !isDir(at) {
		var err error
		if at, err = setup(b, task, on, previous, "", task.Path); err != nil {
			return "", model.SessionRef{}, err
		}
	}
	prompt, err := b.Hooks.RunStepFor("continue_message", stepEvent("continue_message", task, on, "work_dir", at), previous, none)
	if err != nil {
		return "", model.SessionRef{}, err
	}
	spec := model.LaunchSpec{Account: account, Folder: at, Prompt: orDefault(prompt, DefaultHandoff, task),
		Name: task.Name, Args: launchArgs(b, task, on, args)}
	if !fresh && current != nil {
		if current.Unreachable {
			return "", model.SessionRef{}, unreachable(*current)
		}
		if !harness.Can(h, "resume", &probe) {
			warnMissing(h, "resume this session")
		} else if ref, err := h.(harness.Resumer).Resume(*current, spec); err == nil {
			return at, ref, nil
		} else if errors.Is(err, harness.ErrRunning) {
			// A session kept running at finish takes the continue_message live.
			if !harness.Can(h, "send", &probe) {
				return "", model.SessionRef{}, errs.New("E010", h.Name(), sendWhileRunning)
			}
			return at, *current, h.(harness.Sender).Send(*current, spec)
		} else if e, ok := barnError(err); ok && e.Code == "E010" {
			warn("%s %s", e.Code, e.Message)
		} else {
			return "", model.SessionRef{}, err
		}
	}
	ref, err := h.Launch(spec)
	return at, ref, err
}

// Restored is what Restore did with one task: Outcome is "restored", "running" when its session still runs,
// "unknown" when Barn can't tell, with Err saying why, or "failed", with Err.
type Restored struct {
	Task    *model.Task
	Outcome string
	Err     error
}

// Restore brings back the session of each task in progress, or of each one named, that no longer runs, such as
// after a reboot. A task stays in progress, and its time since start runs on. It checks every name before it
// restores any, and goes on after a task fails. Without names, it leaves out the tasks on a harness that can't
// tell whether a session runs.
func Restore(b *app.Barn, names []string) ([]Restored, error) {
	tasks, err := b.Store.List([]model.Status{model.InProgress})
	if len(names) > 0 {
		tasks, err = nil, nil
		seen := map[string]bool{}
		for _, name := range names {
			task, err := b.Store.Find(name)
			if err != nil {
				return nil, err
			}
			if err := need(task, "restore"); err != nil {
				return nil, err
			}
			if !seen[task.Name] {
				seen[task.Name] = true
				tasks = append(tasks, task)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	results := []Restored{}
	restored := false
	for _, listed := range tasks {
		task, outcome, err := restoreOne(b, listed)
		if len(names) == 0 && outcome == "unknown" && hasCode(err, "E010") {
			continue
		}
		restored = restored || outcome == "restored"
		results = append(results, Restored{Task: task, Outcome: outcome, Err: err})
	}
	if restored && b.Started != nil {
		b.Started()
	}
	return results, nil
}

// restoreOne reads the task again, since another command may have changed it while restore worked on an earlier
// one, and gives it as it is now, with the outcome.
func restoreOne(b *app.Barn, listed *model.Task) (*model.Task, string, error) {
	task := b.Store.Load(listed.Path)
	current := task.State.Current()
	if current == nil {
		return task, "failed", errs.New("E013", task.Name)
	}
	previous := *current
	h, err := b.Harness(previous.Harness)
	if err != nil {
		return task, "failed", err
	}
	if _, ok := h.(harness.StatusReader); !ok {
		return task, "unknown", cantTell(h)
	}
	if err := need(task, "restore"); err != nil {
		return task, "failed", err
	}
	if err := b.Store.CheckWritable(task); err != nil {
		return task, "failed", err
	}
	on := previous.On()
	account, err := b.Account(on)
	if err != nil {
		return task, "failed", err
	}
	probe, err := h.Probe(account)
	if err != nil {
		return task, "failed", err
	}
	if !harness.Can(h, "status", &probe) {
		return task, "unknown", cantTell(h)
	}
	if previous.Unreachable {
		return task, "failed", unreachable(previous)
	}
	running, err := h.(harness.StatusReader).Running(previous)
	if err != nil {
		return task, "unknown", err
	}
	if running[0] {
		return task, "running", nil
	}
	if err := probeProblem(probe, on); err != nil {
		return task, "failed", err
	}
	undo, err := useRecipes(b, task)
	if err != nil {
		return task, "failed", err
	}
	defer undo()
	if err := checkLaunch(b, task, on, "restore"); err != nil {
		return task, "failed", err
	}
	at, ref, err := relaunch(b, task, &previous, account, h, probe, false, nil)
	if err != nil {
		return task, "failed", err
	}
	state := &task.State
	state.On, state.Folder = on, at
	if ref.ID == previous.ID {
		state.Sessions[len(state.Sessions)-1] = ref
	} else {
		state.Sessions = append(state.Sessions, ref)
	}
	if err := b.Store.SaveState(task); err != nil {
		return task, "failed", err
	}
	data := withSession(where(task), task)
	data.Set("previous_session_id", previous.ID)
	b.Hooks.Emit(model.Event{Kind: "task.restored", Source: "barn", At: clock.Now(), Task: task.Name, Account: on, Data: data})
	return task, "restored", nil
}

func cantTell(h harness.Harness) error {
	return errs.New("E010", h.Name(), "tell whether a session runs")
}
