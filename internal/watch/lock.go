package watch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/frontmatter"
	"github.com/Aydin-ab/barn/internal/model"
)

// Lock is the OS lock on <state>/watch.lock that a barn watch holds for its whole run. The OS frees it when the
// process dies. The file itself stays, with the last holder in it: removing it would let two watchers each lock a
// file of their own.
type Lock struct {
	file       *os.File
	background bool
}

// Holder is the process that watch.lock names, and its log, "" when it was started by hand. Older is whether an
// older Barn started it, one that can't read the files this Barn writes.
type Holder struct {
	Pid   int
	Log   string
	Older bool
}

// schemas are the formats of the files Barn writes. A watcher's lock names them, so that a newer Barn can tell
// a watcher that can't read its files.
var schemas = model.NewDict("sidecar", model.TaskStateSchemaVersion, "event", model.EventSchemaVersion)

// older is whether a lock's schemas are older than this Barn's. A lock from before Barn recorded them has none. A
// newer watcher reads this Barn's files, so it isn't older.
func older(v any) bool {
	theirs, ok := v.(*model.Dict)
	if !ok {
		return true
	}
	for _, item := range schemas.Items() {
		if n, ok := theirs.Get(item.Key).(int); !ok || n < item.Value.(int) {
			return true
		}
	}
	return false
}

func (h Holder) String() string {
	switch {
	case h.Pid == 0:
		return "process unknown"
	case h.Log == "":
		return fmt.Sprintf("process %d, started by hand, no log", h.Pid)
	}
	return fmt.Sprintf("process %d, log %s", h.Pid, h.Log)
}

const (
	lockTries = 5
	lockPause = 10 * time.Millisecond
)

func lockPath(b *app.Barn) string { return filepath.Join(b.Config.StateDir, "watch.lock") }

// LogPath is where a background barn watch writes its output.
func LogPath(b *app.Barn) string { return filepath.Join(b.Config.StateDir, "watch.log") }

// flock locks f without waiting for another watcher, and gives false when one holds it. It tries for a moment,
// since a command that only looks holds the lock for an instant.
func flock(f *os.File, how int) (bool, error) {
	for try := 1; ; try++ {
		err := syscall.Flock(int(f.Fd()), how|syscall.LOCK_NB)
		switch {
		case err == nil:
			return true, nil
		case !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR):
			return false, &os.PathError{Op: "flock", Path: f.Name(), Err: err}
		case try == lockTries:
			return false, nil
		}
		time.Sleep(lockPause)
	}
}

// take opens and locks watch.lock, making the state folder as needed. It gives nil when a watcher holds it.
func take(b *app.Barn) (*Lock, error) {
	if err := frontmatter.MkdirPrivate(b.Config.StateDir, b.Config.StateDir); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(lockPath(b), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if ok, err := flock(f, syscall.LOCK_EX); !ok {
		f.Close()
		return nil, err
	}
	return &Lock{file: f}, nil
}

// Acquire locks watch.lock for this process and writes its pid there, with its log when Barn started it in the
// background. It gives E016 when a watcher holds it.
func Acquire(b *app.Barn, background bool) (*Lock, error) {
	lock, err := take(b)
	if err != nil {
		return nil, err
	}
	if lock == nil {
		return nil, errs.New("E016", readHolder(b))
	}
	lock.background = background
	var log any
	if background {
		log = LogPath(b)
	}
	text := model.Dumps(model.NewDict("pid", os.Getpid(), "log", log, "schemas", schemas)) + "\n"
	if err = lock.file.Truncate(0); err == nil {
		_, err = lock.file.WriteAt([]byte(text), 0)
	}
	if err != nil {
		lock.Release()
		return nil, err
	}
	return lock, nil
}

// InBackground is whether Barn started this watcher: it then prints to watch.log.
func InBackground(b *app.Barn) bool {
	out, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	info, err := os.Stat(LogPath(b))
	return err == nil && os.SameFile(out, info)
}

// Release frees the lock. Releasing it again, or a nil lock, does nothing.
func (l *Lock) Release() {
	if l != nil {
		l.file.Close()
	}
}

// lost is whether watch.lock is no longer the file this lock is on, as when the state folder was deleted: another
// watcher could then lock the new one.
func (l *Lock) lost() bool {
	if l == nil {
		return false
	}
	mine, err := l.file.Stat()
	if err != nil {
		return true
	}
	now, err := os.Stat(l.file.Name())
	return err != nil || !os.SameFile(mine, now)
}

func readHolder(b *app.Barn) Holder {
	text, err := os.ReadFile(lockPath(b))
	if err != nil {
		return Holder{}
	}
	data, err := model.LoadsDict(string(text))
	if err != nil {
		return Holder{}
	}
	pid, _ := data.Get("pid").(int)
	log, _ := data.Get("log").(string)
	return Holder{pid, log, older(data.Get("schemas"))}
}

// Running is whether a barn watch holds the lock. It makes no file.
func Running(b *app.Barn) (bool, error) {
	f, err := os.Open(lockPath(b))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	free, err := flock(f, syscall.LOCK_SH)
	return !free && err == nil, err
}
