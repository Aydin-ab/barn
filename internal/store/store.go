// Package store is the tasks folder: <root>/<name>/ for each task, with TASK.md and the .barn.json sidecar, which
// holds the task's status.
package store

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/Aydin-ab/barn/internal/clock"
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
	nameRule    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	statusOrder = map[model.Status]int{model.InProgress: 0, model.Todo: 1, model.Done: 2}
	keyOrder    = []string{"work_dir"}
)

// Tests replace these to see or break the rename and the write.
var (
	rename      = os.Rename
	writeAtomic = frontmatter.WriteAtomic
)

// Problem is one finding of Validate. Level is "error" or "warning".
type Problem struct {
	Level   string
	Message string
}

type TaskStore struct {
	Root string
	// Parked holds the sidecar of each task whose intake is still running, so the intake's folder stays empty.
	Parked string
	// SignIn is the sign-in folder the config lists for each account of a harness. A session's sidecar records the
	// folder it runs in, which could name any folder and have the harness run with that folder's settings, so each
	// session takes the listed folder that is the recorded one, as the config writes it. A nil SignIn keeps
	// sessions as recorded.
	SignIn      func(harness string) map[string]string
	mu          sync.Mutex
	badSidecars map[string]bool
}

// MaxFileSize caps what Barn reads of a TASK.md or a sidecar.
const MaxFileSize = 1 << 20

var errTooLarge = errors.New("larger than 1 MiB")

// ReadFile reads the TASK.md or sidecar at path, refusing one over MaxFileSize.
func ReadFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxFileSize {
		return nil, errTooLarge
	}
	return data, nil
}

// NewTaskStore is the store of the tasks folder root. It parks intakes' sidecars in stateDir's intakes folder. An
// empty stateDir parks none.
func NewTaskStore(root, stateDir string) *TaskStore {
	s := &TaskStore{Root: root}
	if stateDir != "" {
		s.Parked = filepath.Join(stateDir, "intakes")
	}
	return s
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
		if strings.HasPrefix(e.Name(), ".") || !isDir(e, path) || !s.isTaskFolder(path) {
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

// isTaskFolder is whether the folder at path is Barn's: it holds a TASK.md or a sidecar, it's empty, or its intake
// has a parked sidecar.
func (s *TaskStore) isTaskFolder(path string) bool {
	if isFile(filepath.Join(path, TaskFile)) || exists(filepath.Join(path, Sidecar)) {
		return true
	}
	if entries, err := os.ReadDir(path); err == nil && len(entries) == 0 {
		return true
	}
	_, ok := s.parked(path)
	return ok
}

// parkedFile is where Barn parks the sidecar for the folder at path: one file per tasks folder, however its path is
// spelled, and name, so stores that share a state folder keep their own.
func (s *TaskStore) parkedFile(path string) string {
	name := filepath.Base(path)
	root := filepath.Clean(s.Root)
	if real, err := resolve(s.Root); err == nil {
		root = real
	}
	sum := sha256.Sum256([]byte(filepath.Join(root, name)))
	return filepath.Join(s.Parked, name+"-"+hex.EncodeToString(sum[:6])+".json")
}

// folderID names the folder at path itself, by its inode, so a folder put in its place doesn't match. Not by its
// device too, which can change across a reboot or a remount. A link isn't a folder.
func folderID(path string) (string, bool) {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return "", false
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", false
	}
	return fmt.Sprint(uint64(st.Ino)), true
}

// parked is the sidecar parked for the intake of the folder at path, if it has one. One whose folder is gone or was
// replaced is stale, so parked deletes it.
func (s *TaskStore) parked(path string) (model.TaskState, bool) {
	if s.Parked == "" {
		return model.TaskState{}, false
	}
	file := s.parkedFile(path)
	data, err := ReadFile(file)
	if err != nil {
		return model.TaskState{}, false
	}
	d, err := model.LoadsDict(string(data))
	if err != nil {
		return model.TaskState{}, false
	}
	if id, ok := folderID(path); !ok || d.Get("folder") != id {
		os.Remove(file)
		return model.TaskState{}, false
	}
	stateDict, _ := d.Get("state").(*model.Dict)
	if stateDict == nil {
		return model.TaskState{}, false
	}
	state, err := model.TaskStateFromDict(stateDict)
	if err != nil {
		return model.TaskState{}, false
	}
	state.CreatedAt = local(state.CreatedAt)
	return state, true
}

func (s *TaskStore) park(path string, state model.TaskState) error {
	if s.Parked == "" {
		return nil
	}
	id, ok := folderID(path)
	if !ok {
		return errs.New("E001", filepath.Base(path))
	}
	if err := os.MkdirAll(s.Parked, 0o700); err != nil {
		return err
	}
	d := model.NewDict("path", filepath.Clean(path), "folder", id, "state", state.ToDict())
	return writeAtomic(s.parkedFile(path), []byte(model.DumpsIndent(d, 2)+"\n"))
}

func (s *TaskStore) unpark(path string) {
	if _, ok := s.parked(path); ok {
		os.Remove(s.parkedFile(path))
	}
}

// Park saves the picks of a task whose intake was still running: in its parked sidecar, or in its sidecar once a
// command has written one. It writes only to the same intake's record, matched by its creation time, so nothing for
// a task that's gone, a folder put in its place or a new intake of the same name.
func (s *TaskStore) Park(task *model.Task) error {
	if s.Parked == "" {
		return s.SaveState(task)
	}
	unlock, err := lockPath(task.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer unlock()
	if !exists(filepath.Join(task.Path, Sidecar)) {
		if parked, ok := s.parked(task.Path); !ok || !parked.CreatedAt.Equal(task.State.CreatedAt) {
			return nil
		}
		return s.park(task.Path, task.State)
	}
	state, err := readState(task.Path)
	if err != nil || !state.CreatedAt.Equal(task.State.CreatedAt) {
		return nil
	}
	if len(state.Recipes) == 0 && len(state.NoRecipes) == 0 {
		state.Recipes, state.NoRecipes = task.State.Recipes, task.State.NoRecipes
	}
	if err := writeState(task.Path, state); err != nil {
		return err
	}
	s.unpark(task.Path)
	return nil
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

// FindExact is the task folder named exactly name, TASK.md or not, so barn remove can clear a failed intake. It
// gives E001 when there is none.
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

// Find is the task with this name, or the only one starting with it, else E001 or E002. Folders with no TASK.md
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
	// A task with no creation time, such as one made by hand, sorts after the others.
	if x, y := a.State.CreatedAt, b.State.CreatedAt; !x.Equal(y) {
		return !x.IsZero() && (y.IsZero() || x.Before(y))
	}
	return a.Name < b.Name
}

// Create makes a new task, to do, with TASK.md. It gives E003 when the name is taken. It is built under a dot name
// and renamed into place, so a failure leaves nothing behind.
func (s *TaskStore) Create(name string, meta *model.Dict, body string) (task *model.Task, err error) {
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
	if err := writeState(building, model.TaskState{Status: model.Todo, CreatedAt: clock.Now()}); err != nil {
		return nil, err
	}
	if s.taken(name) {
		return nil, errs.New("E003", name)
	}
	if err := rename(building, target); err != nil {
		return nil, errs.New("E003", name)
	}
	done = true
	if s.Parked != "" {
		os.Remove(s.parkedFile(target))
	}
	return s.Load(target), nil
}

// MakeFolder makes an empty task folder for a custom intake step to fill. It gives E003 when the name is taken.
func (s *TaskStore) MakeFolder(name string) (string, error) {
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
	if err := s.park(path, model.TaskState{Status: model.Todo, CreatedAt: clock.Now()}); err != nil {
		os.Remove(path)
		return "", err
	}
	return path, nil
}

// Made moves the parked sidecar of an intake's task into its folder once the intake is done, whatever the intake
// left there. A time already recorded stays, and a sidecar Barn can't read keeps the parked one for later.
func (s *TaskStore) Made(path string) error {
	parked, ok := s.parked(path)
	if !ok {
		return nil
	}
	if info, err := os.Lstat(path); err != nil || !info.IsDir() {
		s.unpark(path)
		return nil
	}
	unlock, err := lockPath(path)
	if err != nil {
		return err
	}
	defer unlock()
	state, err := readState(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		state = parked
	case err != nil:
		return nil
	case !state.CreatedAt.IsZero():
		s.unpark(path)
		return nil
	default:
		state.CreatedAt = parked.CreatedAt
	}
	if err := writeState(path, state); err != nil {
		return err
	}
	s.unpark(path)
	return nil
}

// Load reads the task at path: TASK.md and the sidecar. An unreadable TASK.md or frontmatter reads as a body
// only, and an unreadable sidecar as a never-started task that CheckWritable refuses.
func (s *TaskStore) Load(path string) *model.Task {
	path = filepath.Clean(path)
	meta := &model.Dict{}
	text := ""
	if data, err := ReadFile(filepath.Join(path, TaskFile)); err == nil {
		text = run.DecodeReplace(data)
	}
	body := text
	if m, b, err := frontmatter.Split(text); err == nil {
		meta, body = m, b
	}
	state := model.TaskState{}
	bad := false
	if exists(filepath.Join(path, Sidecar)) {
		if st, err := readState(path); err == nil {
			state = st
		} else {
			bad = true
		}
	} else if parked, ok := s.parked(path); ok {
		state = parked
	}
	s.markBad(filepath.Clean(path), bad)
	if s.SignIn != nil {
		for i := range state.Sessions {
			s.signIn(&state.Sessions[i])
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
	data, err := ReadFile(filepath.Join(path, Sidecar))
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
	state.CreatedAt, state.StartedAt, state.FinishedAt = local(state.CreatedAt), local(state.StartedAt), local(state.FinishedAt)
	for i := range state.Sessions {
		state.Sessions[i].StartedAt = local(state.Sessions[i].StartedAt)
	}
	return state, nil
}

// local reads a time with no UTC offset, from a hand-edited sidecar, as local time. A zero time stays unset.
func local(t time.Time) time.Time {
	if t.Location() != model.Naive || t.IsZero() {
		return t
	}
	u := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.Local)
	if wall(u).Equal(wall(t)) {
		return u
	}
	// The clock time falls in a daylight-saving gap: keep it, with the offset from a day before.
	name, before := wall(t).Add(-24 * time.Hour).In(time.Local).Zone()
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.FixedZone(name, before))
}

// wall is t's clock time read as UTC.
func wall(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
}

// SetStatus records the task's new status in its sidecar, under the task's lock, and gives the task as it now
// is. The folder stays where it is. E004 when another command changed the status since the task was read,
// E001 when its folder is gone.
func (s *TaskStore) SetStatus(task *model.Task, to model.Status) (*model.Task, error) {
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
	s.unpark(current.Path)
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

// diskStatus is the status in the sidecar at path, to do when there is none, or an error when it can't be read.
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

// markBad records whether the sidecar of the task at key is unreadable, for CheckWritable.
func (s *TaskStore) markBad(key string, bad bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !bad {
		delete(s.badSidecars, key)
		return
	}
	if s.badSidecars == nil {
		s.badSidecars = map[string]bool{}
	}
	s.badSidecars[key] = true
}

// signIn sets ref's config_dir to the folder the config lists for its harness that is the one the sidecar records,
// its own account's first, as the config writes it. A session with no recorded folder takes its account's. One
// whose recorded folder the config doesn't list, such as after its account was removed or moved, loses its
// config_dir and is unreachable.
func (s *TaskStore) signIn(ref *model.SessionRef) {
	if ref.Extra == nil {
		ref.Extra = &model.Dict{}
	}
	folders := s.SignIn(ref.Harness)
	recorded, _ := ref.Extra.Get("config_dir").(string)
	names := slices.Sorted(maps.Keys(folders))
	if i := slices.Index(names, ref.Account); i > 0 {
		names = append([]string{ref.Account}, slices.Delete(names, i, i+1)...)
	}
	for _, name := range names {
		if recorded == "" && name != ref.Account {
			break
		}
		if recorded == "" || sameFolder(recorded, folders[name]) {
			ref.Extra.Set("config_dir", folders[name])
			return
		}
	}
	ref.Extra.Delete("config_dir")
	ref.Unreachable, ref.Unlisted = true, recorded
}

// sameFolder is whether a and b are one folder, after ~: the same file when both exist, as the kernel resolves
// them, links and case included, else the same cleaned path. It only picks which listed folder to use, so a
// recorded path that resolves elsewhere is never handed to the harness.
func sameFolder(a, b string) bool {
	a, b = model.ExpandUser(a), model.ExpandUser(b)
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	if errA == nil && errB == nil {
		return os.SameFile(ia, ib)
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

func writeState(path string, state model.TaskState) error {
	text := model.DumpsIndent(state.ToDict(), 2) + "\n"
	return writeAtomic(filepath.Join(path, Sidecar), []byte(text))
}

// CheckWritable is E011 when the task's sidecar couldn't be read, so SaveState would refuse it.
func (s *TaskStore) CheckWritable(task *model.Task) error {
	s.mu.Lock()
	bad := s.badSidecars[filepath.Clean(task.Path)]
	s.mu.Unlock()
	if bad {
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
	if err := writeState(task.Path, task.State); err != nil {
		return err
	}
	s.unpark(task.Path)
	return nil
}

func (s *TaskStore) Validate(task *model.Task) ([]Problem, error) {
	problems := []Problem{}
	errorf := func(message string) { problems = append(problems, Problem{"error", message}) }
	warning := func(message string) { problems = append(problems, Problem{"warning", message}) }

	if meta := checkFile(filepath.Join(task.Path, TaskFile), errorf); meta != nil {
		if v := meta.Get("work_dir"); v != nil {
			if _, isText := v.(string); !isText {
				errorf(fmt.Sprintf("work_dir %s isn't a path", repr(v)))
			}
		}
		for _, key := range meta.Keys() {
			if k, ok := key.(string); ok {
				if near := NearKey(k); near != "" {
					warning("unknown key " + k + " (did you mean " + near + "?)")
				}
			}
		}
	}

	if exists(filepath.Join(task.Path, Sidecar)) {
		if _, err := readState(task.Path); err != nil {
			errorf(fmt.Sprintf("%s is unreadable (%s); Barn shows the task as to do and won't change it until you fix or remove the file", Sidecar, err))
		}
	}
	return problems, nil
}

// repr is Python's repr() of a plain value.
func repr(v any) string {
	s := model.PyStr([]any{v})
	return s[1 : len(s)-1]
}

// checkFile is TASK.md's frontmatter, or nil after reporting why there's none.
func checkFile(taskMD string, errorf func(string)) *model.Dict {
	data, err := ReadFile(taskMD)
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
		return &model.Dict{}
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

// Remove deletes the task's folder only when it is a real folder, not a link, at <root>/<name> once every link is
// resolved. It gives E001 otherwise.
func (s *TaskStore) Remove(task *model.Task) error {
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
	if info, err := os.Lstat(expected); err != nil || !info.IsDir() || !s.isTaskFolder(expected) {
		return errs.New("E001", task.Name)
	}
	_, parked := s.parked(expected)
	if err := os.RemoveAll(expected); err != nil {
		return err
	}
	if parked {
		os.Remove(s.parkedFile(expected))
	}
	return nil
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

func isDirPath(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
