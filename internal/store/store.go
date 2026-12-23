// Package store is the tasks folder: <root>/<name>/ for each task, with TASK.md and the .barn.json sidecar, which
// holds the task's status.
package store

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/frontmatter"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

const (
	Sidecar  = ".barn.json"
	TaskFile = "TASK.md"
)

var (
	nameRule      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	statusOrder   = map[model.Status]int{model.InProgress: 0, model.Todo: 1, model.Done: 2}
	priorityOrder = map[string]int{"high": 0, "medium": 1, "low": 2}
	priorities    = []string{"low", "medium", "high"}
	keyOrder      = []string{"type", "created", "priority", "source", "due", "depends_on", "repo", "branch", "branches", "worktree", "folder"}
)

// Tests replace these to see or break the rename and the write.
var (
	rename      = os.Rename
	writeAtomic = frontmatter.WriteAtomic
)

// Problem is one finding of Validate; Level is "error" or "warning".
type Problem struct {
	Level   string
	Message string
}

type TaskStore struct {
	Root        string
	badSidecars map[string]bool
	deps        map[string][]string // each task folder's depends_on, read once for Validate's cycle check
}

func NewTaskStore(root string) *TaskStore {
	return &TaskStore{Root: root}
}

// EnsureLayout creates the root.
func (s *TaskStore) EnsureLayout() error {
	return os.MkdirAll(s.Root, 0o777)
}

// PathFor is the folder of the task named name, whatever its status.
func (s *TaskStore) PathFor(name string) string {
	return filepath.Join(s.Root, name)
}

// Folders are the task folders in these statuses (all when nil), grouped by status in that order and by name
// within one: directories in the root, or links to them, whose names don't start with a dot and that hold a
// TASK.md or a sidecar, or nothing at all. Barn leaves any other folder there alone. A folder's status is its
// sidecar's, to do when it has none.
func (s *TaskStore) Folders(statuses []model.Status) ([]string, error) {
	for _, status := range statuses {
		if !validStatus(status) {
			return nil, errs.New("E000", fmt.Sprintf("unknown status %q", status))
		}
	}
	order := statuses
	if order == nil {
		order = model.Statuses
	}
	entries, err := os.ReadDir(s.Root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	type folder struct {
		path string
		rank int
	}
	var found []folder
	for _, e := range entries {
		path := filepath.Join(s.Root, e.Name())
		if strings.HasPrefix(e.Name(), ".") || !isDir(e, path) || !isTaskFolder(path) {
			continue
		}
		if rank := slices.Index(order, statusAt(path)); rank >= 0 {
			found = append(found, folder{path, rank})
		}
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].rank < found[j].rank })
	out := make([]string, len(found))
	for i, f := range found {
		out[i] = f.path
	}
	return out, nil
}

// StatusOf is the status of the task folder at path: its sidecar's, to do when it has none or Barn can't read
// it.
func (s *TaskStore) StatusOf(path string) model.Status {
	return statusAt(path)
}

// isTaskFolder is whether the folder at path is Barn's: it holds a TASK.md or a sidecar, or it's empty, as an
// intake's folder is until the intake writes it.
func isTaskFolder(path string) bool {
	if isFile(filepath.Join(path, TaskFile)) || exists(filepath.Join(path, Sidecar)) {
		return true
	}
	entries, err := os.ReadDir(path)
	return err == nil && len(entries) == 0
}

// statusAt is the status in the sidecar at path: to do when there is no sidecar, or one Barn can't read.
func statusAt(path string) model.Status {
	if state, err := readState(path); err == nil && state.Status != "" {
		return state.Status
	}
	return model.Todo
}

func isDir(e fs.DirEntry, path string) bool {
	if e.Type()&fs.ModeSymlink == 0 {
		return e.IsDir()
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func (s *TaskStore) taken(name string) bool {
	return exists(s.PathFor(name))
}

// MaxName is the longest task name a new task can have.
const MaxName = 64

func (s *TaskStore) checkNew(name string) error {
	if !nameRule.MatchString(name) {
		return errs.New("E011", name, "a task name is lowercase letters, digits and dashes")
	}
	if len(name) > MaxName {
		return errs.New("E011", name[:MaxName]+"…", fmt.Sprintf("a task name is at most %d characters", MaxName))
	}
	if validStatus(model.Status(name)) {
		return errs.New("E011", name, "a task name can't be todo, in-progress or done")
	}
	if s.taken(name) {
		return errs.New("E003", name)
	}
	return nil
}

func dotName(name string) bool { return name == "" || name == "." || name == ".." }

// exact is the folder named exactly name on disk, or "". With tasksOnly, a folder with no TASK.md doesn't
// count: it isn't a task yet, as an intake may still be writing it.
func (s *TaskStore) exact(name string, tasksOnly bool) (string, error) {
	if dotName(name) {
		return "", nil
	}
	paths, err := s.Folders(nil)
	if err != nil {
		return "", err
	}
	for _, p := range paths {
		if filepath.Base(p) == name && (!tasksOnly || isFile(filepath.Join(p, TaskFile))) {
			return p, nil
		}
	}
	return "", nil
}

// FindExact is the task folder named exactly name, TASK.md or not, so rm can clear a failed intake; E001
// when there is none.
func (s *TaskStore) FindExact(name string) (*model.Task, error) {
	path, err := s.exact(name, false)
	if err != nil {
		return nil, err
	}
	if path == "" {
		return nil, errs.New("E001", name)
	}
	return s.Load(path), nil
}

// Find is the task with this name, or the only one starting with it; E001 or E002. Folders with no TASK.md
// are skipped, as List skips them.
func (s *TaskStore) Find(name string) (*model.Task, error) {
	if dotName(name) {
		return nil, errs.New("E001", name)
	}
	path, err := s.exact(name, true)
	if err != nil {
		return nil, err
	}
	if path != "" {
		return s.Load(path), nil
	}
	// A folder named exactly name but with no TASK.md yet is that name's, not a prefix of another task's.
	if folder, err := s.exact(name, false); err != nil {
		return nil, err
	} else if folder != "" {
		return nil, errs.New("E001", name)
	}
	all, err := s.Folders(nil)
	if err != nil {
		return nil, err
	}
	var matches []string
	for _, p := range all {
		if strings.HasPrefix(filepath.Base(p), name) && isFile(filepath.Join(p, TaskFile)) {
			matches = append(matches, p)
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return filepath.Base(matches[i]) < filepath.Base(matches[j]) })
	switch len(matches) {
	case 0:
		return nil, errs.New("E001", name)
	case 1:
		return s.Load(matches[0]), nil
	}
	names := make([]string, len(matches))
	for i, p := range matches {
		names[i] = filepath.Base(p)
	}
	return nil, errs.New("E002", name, strings.Join(names, ", "))
}

// List is the tasks in these statuses (all when nil), sorted for the board. Folders without TASK.md are
// skipped.
func (s *TaskStore) List(statuses []model.Status) ([]*model.Task, error) {
	paths, err := s.Folders(statuses)
	if err != nil {
		return nil, err
	}
	tasks := []*model.Task{}
	for _, p := range paths {
		if isFile(filepath.Join(p, TaskFile)) {
			tasks = append(tasks, s.Load(p))
		}
	}
	sort.SliceStable(tasks, func(i, j int) bool { return less(tasks[i], tasks[j]) })
	return tasks, nil
}

func less(a, b *model.Task) bool {
	if x, y := statusOrder[a.Status], statusOrder[b.Status]; x != y {
		return x < y
	}
	if x, y := priorityOrder[a.Priority()], priorityOrder[b.Priority()]; x != y {
		return x < y
	}
	if c := compareDates(a.Due(), b.Due()); c != 0 {
		return c < 0
	}
	if c := compareDates(a.Created(), b.Created()); c != 0 {
		return c < 0
	}
	return a.Name < b.Name
}

// compareDates orders dates first, earliest first, then every value that isn't a date, as equal.
func compareDates(a, b any) int {
	x, aok := a.(model.Date)
	y, bok := b.(model.Date)
	switch {
	case aok && bok:
		return cmpDate(x, y)
	case aok:
		return -1
	case bok:
		return 1
	}
	return 0
}

func cmpDate(x, y model.Date) int {
	if x.Year != y.Year {
		return x.Year - y.Year
	}
	if x.Month != y.Month {
		return int(x.Month) - int(y.Month)
	}
	return x.Day - y.Day
}

// Create makes a new task, to do, with TASK.md; E003 when the name is taken.
// It is built under a dot name and renamed into place, so a failure leaves nothing behind.
func (s *TaskStore) Create(name string, meta *model.Dict, body string) (task *model.Task, err error) {
	s.deps = nil
	if err := s.checkNew(name); err != nil {
		return nil, err
	}
	if !utf8.ValidString(body) || !validUTF8(meta) {
		return nil, errs.New("E000", "TASK.md text isn't valid UTF-8")
	}
	data := []byte(frontmatter.Join(meta, body))
	if err := s.EnsureLayout(); err != nil {
		return nil, err
	}
	target := s.PathFor(name)
	token := make([]byte, 4)
	if _, err := rand.Read(token); err != nil {
		return nil, err
	}
	building := filepath.Join(filepath.Dir(target), "."+name+"."+hex.EncodeToString(token)+".new")
	if err := os.Mkdir(building, 0o777); err != nil {
		return nil, err
	}
	done := false
	defer func() {
		if !done {
			os.RemoveAll(building)
		}
	}()
	if err := writeAtomic(filepath.Join(building, TaskFile), data); err != nil {
		return nil, err
	}
	if s.taken(name) {
		return nil, errs.New("E003", name)
	}
	if err := rename(building, target); err != nil {
		return nil, errs.New("E003", name)
	}
	done = true
	return s.Load(target), nil
}

// MakeFolder makes an empty task folder, for a custom intake step to fill; E003 when taken.
func (s *TaskStore) MakeFolder(name string) (string, error) {
	s.deps = nil
	if err := s.checkNew(name); err != nil {
		return "", err
	}
	if err := s.EnsureLayout(); err != nil {
		return "", err
	}
	path := s.PathFor(name)
	if err := os.Mkdir(path, 0o777); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return "", errs.New("E003", name)
		}
		return "", err
	}
	return path, nil
}

// KeepFailedIntake gives the folder of an intake that failed a sidecar, unless it has a TASK.md or one already,
// so it stays Barn's and barn rm clears it, whatever the intake left there.
func (s *TaskStore) KeepFailedIntake(path string) {
	if isDirPath(path) && !isFile(filepath.Join(path, TaskFile)) && !exists(filepath.Join(path, Sidecar)) {
		writeState(path, model.TaskState{Status: model.Todo})
	}
}

// Load reads the task at path: TASK.md and the sidecar. An unreadable TASK.md or frontmatter reads as a body
// only, and an unreadable sidecar as a never-started task that CheckWritable refuses.
func (s *TaskStore) Load(path string) *model.Task {
	path = filepath.Clean(path)
	meta := &model.Dict{}
	text := ""
	if data, err := os.ReadFile(filepath.Join(path, TaskFile)); err == nil {
		text = run.DecodeReplace(data)
	}
	body := text
	if m, b, err := frontmatter.Split(text); err == nil {
		meta, body = m, b
	}
	state := model.TaskState{}
	key := filepath.Clean(path)
	if s.badSidecars == nil {
		s.badSidecars = map[string]bool{}
	}
	delete(s.badSidecars, key)
	if exists(filepath.Join(path, Sidecar)) {
		if st, err := readState(path); err == nil {
			state = st
		} else {
			s.badSidecars[key] = true
		}
	}
	status := model.Todo
	if state.Status != "" {
		status = state.Status
	}
	return &model.Task{
		Name:   filepath.Base(path),
		Status: status,
		Path:   path,
		Meta:   meta,
		Body:   body,
		State:  state,
	}
}

func readState(path string) (model.TaskState, error) {
	data, err := os.ReadFile(filepath.Join(path, Sidecar))
	if err != nil {
		return model.TaskState{}, err
	}
	if !utf8.Valid(data) {
		_, _, err := frontmatter.Read(filepath.Join(path, Sidecar))
		if err == nil {
			err = errors.New("invalid UTF-8")
		}
		return model.TaskState{}, err
	}
	d, err := model.LoadsDict(string(data))
	if err != nil {
		return model.TaskState{}, err
	}
	state, err := model.TaskStateFromDict(d)
	if err != nil {
		return state, err
	}
	state.StartedAt, state.FinishedAt = local(state.StartedAt), local(state.FinishedAt)
	for i := range state.Sessions {
		state.Sessions[i].StartedAt = local(state.Sessions[i].StartedAt)
	}
	return state, nil
}

// local reads a time with no UTC offset, from a hand-edited sidecar, as local time.
func local(t time.Time) time.Time {
	if t.Location() != model.Naive {
		return t
	}
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.Local)
}

// SetStatus records the task's new status in its sidecar, under the task's lock, and gives the task as it now
// is. The folder stays where it is. E004 when another command changed the status since the task was read,
// E001 when its folder is gone.
func (s *TaskStore) SetStatus(task *model.Task, to model.Status) (*model.Task, error) {
	s.deps = nil
	if !validStatus(to) || !validStatus(task.Status) {
		return nil, errs.New("E000", fmt.Sprintf("unknown status %q or %q", task.Status, to))
	}
	if err := s.CheckWritable(task); err != nil {
		return nil, err
	}
	unlock, err := lockFolder(task)
	if err != nil {
		return nil, err
	}
	defer unlock()
	current := s.Load(task.Path)
	if err := s.CheckWritable(current); err != nil {
		return nil, err
	}
	if current.Status != task.Status {
		return nil, errs.New("E004", task.Name, current.Status.Label(), task.Status.Label())
	}
	current.State.Status = to
	if err := writeState(current.Path, current.State); err != nil {
		return nil, err
	}
	return s.Load(task.Path), nil
}

// lockFolder takes the task folder's lock, which every write of its sidecar holds, and gives what releases
// it. E001 when the folder is gone.
func lockFolder(task *model.Task) (func(), error) {
	unlock, err := lockPath(task.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errs.New("E001", task.Name)
	}
	return unlock, err
}

// lockPath takes the lock on the folder at path and gives what releases it.
func lockPath(path string) (func(), error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return func() {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}, nil
}

// diskStatus is the status in the sidecar at path, to do when there is none; an error when it can't be read.
func diskStatus(path string) (model.Status, error) {
	if !exists(filepath.Join(path, Sidecar)) {
		return model.Todo, nil
	}
	state, err := readState(path)
	if err != nil {
		return "", err
	}
	if state.Status == "" {
		return model.Todo, nil
	}
	return state.Status, nil
}

func writeState(path string, state model.TaskState) error {
	text := model.DumpsIndent(state.ToDict(), 2) + "\n"
	return writeAtomic(filepath.Join(path, Sidecar), []byte(text))
}

// CheckWritable is E011 when the task's sidecar couldn't be read, so SaveState would refuse it.
func (s *TaskStore) CheckWritable(task *model.Task) error {
	if s.badSidecars[filepath.Clean(task.Path)] {
		return errs.New("E011", task.Name, Sidecar+" is unreadable; fix or remove it")
	}
	return nil
}

// SaveState writes task.State to the sidecar atomically, under the task's lock. It keeps the status on disk,
// which only SetStatus changes, so a command that read the task earlier can't undo another's change.
func (s *TaskStore) SaveState(task *model.Task) error {
	if err := s.CheckWritable(task); err != nil {
		return err
	}
	unlock, err := lockFolder(task)
	if err != nil {
		return err
	}
	defer unlock()
	status, err := diskStatus(task.Path)
	if err != nil {
		return errs.New("E011", task.Name, Sidecar+" is unreadable; fix or remove it")
	}
	task.Status, task.State.Status = status, status
	return writeState(task.Path, task.State)
}

func (s *TaskStore) Validate(task *model.Task) ([]Problem, error) {
	problems := []Problem{}
	errorf := func(message string) { problems = append(problems, Problem{"error", message}) }
	warning := func(message string) { problems = append(problems, Problem{"warning", message}) }

	if meta := checkFile(filepath.Join(task.Path, TaskFile), errorf); meta != nil {
		if v := meta.Get("type"); v != nil {
			if _, isText := v.(string); !isText {
				errorf(fmt.Sprintf("type %s isn't text", repr(v)))
			}
		}
		if v, ok := meta.Lookup("priority"); ok && !oneOf(v, priorities) {
			errorf(fmt.Sprintf("priority %s isn't one of %s", repr(v), strings.Join(priorities, ", ")))
		}
		for _, key := range []string{"created", "due"} {
			if v, ok := meta.Lookup(key); ok && (v != nil || key != "created") {
				if _, isDate := v.(model.Date); !isDate {
					errorf(fmt.Sprintf("%s %s isn't a date (YYYY-MM-DD)", key, repr(v)))
				}
			}
		}
		if v := meta.Get("folder"); v != nil {
			if _, isText := v.(string); !isText {
				errorf(fmt.Sprintf("folder %s isn't a path", repr(v)))
			}
		}
		if v, ok := meta.Lookup("depends_on"); ok && !stringList(v) {
			errorf("depends_on isn't a list of task names")
		}
		for _, key := range meta.Keys() {
			if k, ok := key.(string); ok {
				if near := NearKey(k); near != "" {
					warning("unknown key " + k + " (did you mean " + near + "?)")
				}
			}
		}
		paths, err := s.Folders(nil)
		if err != nil {
			return nil, err
		}
		names := map[string]string{}
		for _, p := range paths {
			names[filepath.Base(p)] = p
		}
		deps, _ := model.DependsOnNames(meta)
		for _, dep := range deps {
			if _, ok := names[dep]; !ok {
				warning("depends_on: no task named " + dep)
			}
		}
		if slices.Contains(deps, task.Name) {
			warning("depends_on names this task")
		}
		if chain := cycle(task.Name, deps, names, s.dependsOn); chain != nil {
			warning("depends_on makes a cycle: " + strings.Join(chain, " → "))
		}
	}

	if exists(filepath.Join(task.Path, Sidecar)) {
		if _, err := readState(task.Path); err != nil {
			errorf(fmt.Sprintf("%s is unreadable (%s); Barn shows the task as to do and won't change it until you fix or remove the file", Sidecar, err))
		}
	}
	return problems, nil
}

// cycle is the first chain of depends_on from name, through other tasks, back to name, or nil; folders maps
// each task's name to its folder, and depsOf gives a folder's depends_on.
func cycle(name string, deps []string, folders map[string]string, depsOf func(string) []string) []string {
	seen := map[string]bool{name: true}
	var walk func(chain []string, deps []string) []string
	walk = func(chain []string, deps []string) []string {
		for _, dep := range deps {
			if dep == name && len(chain) > 1 {
				return append(chain, name)
			}
			path, ok := folders[dep]
			if seen[dep] || !ok {
				continue
			}
			seen[dep] = true
			if found := walk(append(slices.Clip(chain), dep), depsOf(path)); found != nil {
				return found
			}
		}
		return nil
	}
	return walk([]string{name}, deps)
}

// dependsOn is the depends_on of the task in folder, read once per store until it writes a task, or nil when
// its TASK.md can't be read.
func (s *TaskStore) dependsOn(folder string) []string {
	if names, ok := s.deps[folder]; ok {
		return names
	}
	meta, ok := readMeta(folder)
	if !ok {
		return nil
	}
	names, _ := model.DependsOnNames(meta)
	if s.deps == nil {
		s.deps = map[string][]string{}
	}
	s.deps[folder] = names
	return names
}

// readMeta is the frontmatter of the TASK.md in folder; tests count its calls.
var readMeta = func(folder string) (*model.Dict, bool) {
	data, err := os.ReadFile(filepath.Join(folder, TaskFile))
	if err != nil {
		return nil, false
	}
	meta, _, err := frontmatter.Split(run.DecodeReplace(data))
	return meta, err == nil
}

func oneOf(v any, choices []string) bool {
	s, ok := v.(string)
	return ok && slices.Contains(choices, s)
}

func stringList(v any) bool {
	list, ok := v.([]any)
	if !ok {
		return false
	}
	for _, x := range list {
		if _, ok := x.(string); !ok {
			return false
		}
	}
	return true
}

// repr is Python's repr() of a plain value.
func repr(v any) string {
	s := model.PyStr([]any{v})
	return s[1 : len(s)-1]
}

// checkFile is TASK.md's frontmatter, or nil after reporting why there's none.
func checkFile(taskMD string, errorf func(string)) *model.Dict {
	data, err := os.ReadFile(taskMD)
	if errors.Is(err, fs.ErrNotExist) {
		errorf("no TASK.md")
		return nil
	}
	if err != nil {
		errorf("can't read TASK.md: " + osError(err))
		return nil
	}
	if !utf8.Valid(data) {
		_, _, err := frontmatter.Read(taskMD)
		if err == nil {
			err = errors.New("invalid UTF-8")
		}
		errorf("can't read TASK.md: " + err.Error())
		return nil
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	if !frontmatter.Frontmatter.MatchString(text) {
		errorf("no frontmatter")
		return nil
	}
	meta, _, err := frontmatter.Split(text)
	if err != nil {
		var e *errs.Error
		if errors.As(err, &e) {
			_, after, found := strings.Cut(e.Message, "TASK.md: ")
			if found {
				errorf(after)
			} else {
				errorf(e.Message)
			}
		} else {
			errorf(err.Error())
		}
		return nil
	}
	return meta
}

// osError is Python's str() of an OSError: [Errno 13] Permission denied: '/path'.
func osError(err error) string {
	var pe *fs.PathError
	var errno syscall.Errno
	if !errors.As(err, &pe) || !errors.As(pe.Err, &errno) {
		return err.Error()
	}
	text := errno.Error()
	if text != "" {
		text = strings.ToUpper(text[:1]) + text[1:]
	}
	return fmt.Sprintf("[Errno %d] %s: %s", int(errno), text, repr(pe.Path))
}

// WaitingOn is the names in depends_on that aren't done.
func (s *TaskStore) WaitingOn(task *model.Task) ([]string, error) {
	paths, err := s.Folders([]model.Status{model.Done})
	if err != nil {
		return nil, err
	}
	done := map[string]bool{}
	for _, p := range paths {
		done[filepath.Base(p)] = true
	}
	waiting := []string{}
	for _, d := range task.DependsOn() {
		if !done[d] {
			waiting = append(waiting, d)
		}
	}
	return waiting, nil
}

// Missing are the names in task's depends_on that no task in any status has.
func (s *TaskStore) Missing(task *model.Task) ([]string, error) {
	paths, err := s.Folders(nil)
	if err != nil {
		return nil, err
	}
	found := map[string]bool{}
	for _, p := range paths {
		found[filepath.Base(p)] = true
	}
	missing := []string{}
	for _, d := range task.DependsOn() {
		if !found[d] {
			missing = append(missing, d)
		}
	}
	return missing, nil
}

// Dependents are the tasks to do or in progress that depend on name, or may: their depends_on or TASK.md
// can't be read.
func (s *TaskStore) Dependents(name string) ([]string, error) {
	paths, err := s.Folders([]model.Status{model.Todo, model.InProgress})
	if err != nil {
		return nil, err
	}
	found := []string{}
	for _, p := range paths {
		base := filepath.Base(p)
		if base == name || !isFile(filepath.Join(p, TaskFile)) {
			continue
		}
		meta, _, err := frontmatter.Read(filepath.Join(p, TaskFile))
		if err != nil {
			found = append(found, base)
			continue
		}
		deps, ok := model.DependsOnNames(meta)
		if !ok || slices.Contains(deps, name) {
			found = append(found, base)
		}
	}
	sort.Strings(found)
	return found, nil
}

// Remove deletes the task's folder, only when it is a real folder, not a link, at <root>/<name> once every
// link is resolved; E001 otherwise.
func (s *TaskStore) Remove(task *model.Task) error {
	s.deps = nil
	if dotName(task.Name) || strings.ContainsRune(task.Name, filepath.Separator) {
		return errs.New("E001", task.Name)
	}
	root, err := resolve(s.Root)
	if err != nil {
		return errs.New("E001", task.Name)
	}
	expected := root + string(filepath.Separator) + task.Name
	if info, err := os.Lstat(task.Path); err != nil || info.Mode()&fs.ModeSymlink != 0 {
		return errs.New("E001", task.Name)
	}
	actual, err := resolve(task.Path)
	if err != nil || actual != expected {
		return errs.New("E001", task.Name)
	}
	if info, err := os.Lstat(expected); err != nil || !info.IsDir() || !isTaskFolder(expected) {
		return errs.New("E001", task.Name)
	}
	return os.RemoveAll(expected)
}

func resolve(path string) (string, error) {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	return filepath.Abs(real)
}

func validStatus(st model.Status) bool {
	return slices.Contains(model.Statuses, st)
}

func validUTF8(v any) bool {
	switch x := v.(type) {
	case string:
		return utf8.ValidString(x)
	case *model.Dict:
		if x == nil {
			return true
		}
		for _, it := range x.Items() {
			if !validUTF8(it.Key) || !validUTF8(it.Value) {
				return false
			}
		}
	case []any:
		for _, e := range x {
			if !validUTF8(e) {
				return false
			}
		}
	}
	return true
}

// NearKey is the key Barn reads that k is one typo away from, or "" when k is one of them or isn't close: any
// other key is the user's, kept and never flagged.
func NearKey(k string) string {
	if slices.Contains(keyOrder, k) {
		return ""
	}
	return errs.Near(k, keyOrder, 1)
}

// Migrate moves the tasks of Barn's earlier layout, which kept each one in a todo/, in-progress/ or done/
// folder, up into the root, under a lock on the root. Each task's status goes into its sidecar, with its
// recorded folder moved too, before its folder moves, so a run cut short picks up where it stopped. Nothing
// moves when a name, in any case, is in two places or a sidecar can't be read (E017). Folders that hold other
// files but neither TASK.md nor a sidecar stay where they are, and so does a status folder that still holds
// anything; an empty one goes, since no new task can take its name. It gives how many tasks moved.
func (s *TaskStore) Migrate() (int, error) {
	if !slices.ContainsFunc(model.Statuses, func(st model.Status) bool { return isDirPath(filepath.Join(s.Root, string(st))) }) {
		return 0, nil
	}
	unlock, err := lockPath(s.Root)
	if err != nil {
		return 0, err
	}
	defer unlock()
	type move struct {
		name, from, to string
		status         model.Status
	}
	type place struct {
		name   string
		status model.Status
	}
	var moves []move
	var problems []string
	first := map[string]place{}
	for _, status := range model.Statuses {
		dir := filepath.Join(s.Root, string(status))
		if isTaskFolder(dir) {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			path := filepath.Join(dir, e.Name())
			if strings.HasPrefix(e.Name(), ".") || !isDir(e, path) || !isTaskFolder(path) {
				continue
			}
			name := e.Name()
			if other, ok := first[strings.ToLower(name)]; ok {
				if other.name == name {
					problems = append(problems, fmt.Sprintf("%s is in both %s/ and %s/", name, other.status, status))
				} else {
					problems = append(problems, fmt.Sprintf("%s in %s/ and %s in %s/ differ only in case", other.name, other.status, name, status))
				}
			} else if exists(s.PathFor(name)) {
				problems = append(problems, fmt.Sprintf("%s is in %s/ and in the tasks folder itself", name, status))
			}
			if exists(filepath.Join(path, Sidecar)) {
				if _, err := readState(path); err != nil {
					problems = append(problems, fmt.Sprintf("%s/%s/%s is unreadable", status, name, Sidecar))
				}
			}
			first[strings.ToLower(name)] = place{name, status}
			moves = append(moves, move{name, path, s.PathFor(name), status})
		}
	}
	if len(problems) > 0 {
		return 0, errs.New("E017", "can't move the tasks out of todo/, in-progress/ and done/: "+
			strings.Join(problems, "; ")+". Rename, fix or remove these, then run the command again")
	}
	for i, m := range moves {
		state, err := readState(m.from)
		if err != nil {
			state = model.TaskState{}
		}
		state.Status = m.status
		if state.Folder == m.from || strings.HasPrefix(state.Folder, m.from+string(filepath.Separator)) {
			state.Folder = m.to + strings.TrimPrefix(state.Folder, m.from)
		}
		if err := writeState(m.from, state); err != nil {
			return i, errs.New("E017", fmt.Sprintf("can't record the status of %s/%s: %s", m.status, m.name, osError(err)))
		}
		if err := rename(m.from, m.to); err != nil {
			return i, errs.New("E017", fmt.Sprintf("can't move %s out of %s/: %s", m.name, m.status, osError(err)))
		}
	}
	for _, status := range model.Statuses {
		dir := filepath.Join(s.Root, string(status))
		info, err := os.Lstat(dir)
		if err == nil && info.IsDir() && !isFile(filepath.Join(dir, TaskFile)) && !exists(filepath.Join(dir, Sidecar)) {
			os.Remove(dir)
		}
	}
	return len(moves), nil
}

func isDirPath(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
