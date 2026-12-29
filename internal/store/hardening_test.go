package store

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/Aydin-ab/barn/internal/model"
)

func TestLoadIsSafeFromSeveralGoroutines(t *testing.T) {
	s := newStore(t)
	bad := writeTask(t, s.Root, "in_progress", "bad", fm())
	writeFile(t, filepath.Join(bad, Sidecar), "{")
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 200 {
				s.CheckWritable(s.Load(bad))
			}
		}()
	}
	wg.Wait()
	if err := s.CheckWritable(s.Load(bad)); code(err) != "E011" {
		t.Errorf("%v", err)
	}
}

// Barn reads neither a TASK.md nor a sidecar over MaxFileSize: the task loads with no frontmatter or body, and
// the sidecar counts as unreadable, so Barn won't change it.
func TestFilesOverTheCapAreNotRead(t *testing.T) {
	s := newStore(t)
	path := writeTask(t, s.Root, "in_progress", "big", fm(), "# big\n"+strings.Repeat("x", MaxFileSize))
	task := s.Load(path)
	if task.Body != "" || task.Meta.Len() != 0 {
		t.Errorf("body of %d bytes, meta %s", len(task.Body), model.Dumps(task.Meta))
	}
	problems, err := s.Validate(task)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || problems[0].Message != "can't read TASK.md: larger than 1 MiB" {
		t.Errorf("%v", problems)
	}
	writeFile(t, filepath.Join(path, Sidecar), `{"schema_version": 1, "status": "in_progress", "work_dir": "`+strings.Repeat("x", MaxFileSize)+`"}`)
	if err := s.CheckWritable(s.Load(path)); code(err) != "E011" {
		t.Errorf("a sidecar over the cap: %v", err)
	}
}

func TestAFileAtTheCapIsRead(t *testing.T) {
	s := newStore(t)
	head := "---\n" + fm() + "---\n"
	path := writeTask(t, s.Root, "todo", "full", fm(), strings.Repeat("x", MaxFileSize-len(head)))
	if task := s.Load(path); len(task.Body) != MaxFileSize-len(head) || task.Meta.Get("type") != "coding" {
		t.Errorf("body of %d bytes, meta %s", len(task.Body), model.Dumps(task.Meta))
	}
}

// A naive time in a hand-edited sidecar is local time. One in a daylight-saving gap keeps its clock time, with
// the offset from before the gap, and a naive zero time stays unset.
func TestNaiveTimesKeepTheirMeaning(t *testing.T) {
	la, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	old := time.Local
	time.Local = la
	t.Cleanup(func() { time.Local = old })
	s := newStore(t)
	path := writeTask(t, s.Root, "in_progress", "naive", fm())
	writeFile(t, filepath.Join(path, Sidecar), `{"schema_version": 1, "status": "in_progress", `+
		`"created_at": "2026-03-08T02:30:00", "started_at": "0001-01-01T00:00:00", "finished_at": "2026-07-01T09:00:00"}`)
	task := s.Load(path)
	if !task.State.StartedAt.IsZero() {
		t.Errorf("a naive zero time reads as %v", task.State.StartedAt)
	}
	if err := s.SaveState(task); err != nil {
		t.Fatal(err)
	}
	d, err := model.LoadsDict(readFile(t, filepath.Join(path, Sidecar)))
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{
		"created_at":  "2026-03-08T02:30:00-08:00",
		"started_at":  nil,
		"finished_at": "2026-07-01T09:00:00-07:00",
	} {
		if got := d.Get(key); got != want {
			t.Errorf("%s: %v, want %v", key, got, want)
		}
	}
}

// An unreachable session keeps its recorded folder through a save, so it stays unreachable, though Barn never hands
// that folder to a harness.
func TestAnUnreachableSessionStaysUnreachableThroughASave(t *testing.T) {
	s := newStore(t)
	s.SignIn = func(string) map[string]string { return map[string]string{"work": t.TempDir()} }
	path := writeTask(t, s.Root, "in_progress", "moved", fm())
	writeFile(t, filepath.Join(path, Sidecar), `{"schema_version": 1, "status": "in_progress", "sessions": [`+
		`{"harness": "claude-code", "account": "claude-code:work", "id": "a", "extra": {"config_dir": "/tmp/elsewhere"}}]}`)
	task := s.Load(path)
	if ref := task.State.Sessions[0]; !ref.Unreachable || ref.Extra.Has("config_dir") {
		t.Fatalf("loaded %+v", ref)
	}
	if err := s.SaveState(task); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readFile(t, filepath.Join(path, Sidecar)), `"config_dir": "/tmp/elsewhere"`) {
		t.Errorf("saved %s", readFile(t, filepath.Join(path, Sidecar)))
	}
	if ref := s.Load(path).State.Sessions[0]; !ref.Unreachable || ref.Extra.Has("config_dir") {
		t.Errorf("reloaded %+v", ref)
	}
}

// On a case-insensitive disk, a listed folder written in other case is the same folder.
func TestAFolderInOtherCaseIsTheSameOnACaseInsensitiveDisk(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "case-dir")
	mkdir(t, dir)
	other := filepath.Join(filepath.Dir(dir), "Case-Dir")
	if _, err := os.Stat(other); err != nil {
		t.Skip("the disk is case-sensitive")
	}
	if !sameFolder(other, dir) {
		t.Error("not the same folder")
	}
}

// Barn hands a harness only a sign-in folder from the config: a session's sidecar could name any folder, and the
// harness would run with that folder's settings. A recorded folder the config lists, even under another account
// or written another way, becomes the config's text. One it doesn't list marks the session unreachable.
func TestSessionsUseTheConfiguredSignInFolder(t *testing.T) {
	s := newStore(t)
	home := filepath.Dir(s.Root)
	t.Setenv("HOME", home)
	work := filepath.Join(home, ".claude-work")
	mkdir(t, work)
	s.SignIn = func(harness string) map[string]string {
		if harness == "claude-code" {
			return map[string]string{"work": work}
		}
		return nil
	}
	path := writeTask(t, s.Root, "in_progress", "trust", fm())
	// l/../../.. lexically climbs out of the task folder to work, but the link makes the kernel stop in the task folder.
	mkdir(t, filepath.Join(path, "e", "a", "b"))
	mkdir(t, filepath.Join(path, ".claude-work"))
	if err := os.Symlink(filepath.Join(path, "e", "a", "b"), filepath.Join(path, "l")); err != nil {
		t.Fatal(err)
	}
	disguised := path + "/l/../../../.claude-work"
	if filepath.Clean(disguised) != work {
		t.Fatalf("the test's path doesn't climb as meant: %s", filepath.Clean(disguised))
	}
	writeFile(t, filepath.Join(path, Sidecar), `{"schema_version": 1, "status": "in_progress", "sessions": [`+
		`{"harness": "claude-code", "account": "claude-code:work", "id": "a", "extra": {"config_dir": "/tmp/elsewhere"}},`+
		`{"harness": "claude-code", "account": "claude-code:work", "id": "b", "extra": {"config_dir": "~/.claude-work/"}},`+
		`{"harness": "claude-code", "account": "claude-code:old", "id": "c", "extra": {"config_dir": "`+work+`"}},`+
		`{"harness": "claude-code", "account": "claude-code:work", "id": "d", "extra": {"config_dir": "`+disguised+`"}},`+
		`{"harness": "claude-code", "account": "claude-code:work", "id": "e"},`+
		`{"harness": "claude-code", "account": "claude-code:gone", "id": "f"}]}`)
	sessions := s.Load(path).State.Sessions
	if len(sessions) != 6 {
		t.Fatalf("%d sessions", len(sessions))
	}
	for i, want := range []struct {
		dir         any
		unreachable bool
	}{{nil, true}, {work, false}, {work, false}, {nil, true}, {work, false}, {nil, true}} {
		ref := sessions[i]
		if got := ref.Extra.Get("config_dir"); got != want.dir || ref.Unreachable != want.unreachable {
			t.Errorf("session %s: config_dir %v, unreachable %v", ref.ID, got, ref.Unreachable)
		}
	}
}
