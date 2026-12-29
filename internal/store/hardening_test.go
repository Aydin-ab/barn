package store

import (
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

// Barn takes a session's sign-in folder from config, not from the sidecar, and drops it for an account config
// doesn't have: a sidecar naming another folder would have the harness run with that folder's settings. A
// recorded folder that is the configured one, written another way, stays as recorded.
func TestSessionsUseTheConfiguredSignInFolder(t *testing.T) {
	s := newStore(t)
	home := filepath.Dir(s.Root)
	t.Setenv("HOME", home)
	work := filepath.Join(home, ".claude-work")
	s.SignIn = func(on string) (string, bool) {
		if on == "claude-code:work" {
			return work, true
		}
		return "", false
	}
	path := writeTask(t, s.Root, "in_progress", "trust", fm())
	writeFile(t, filepath.Join(path, Sidecar), `{"schema_version": 1, "status": "in_progress", "sessions": [`+
		`{"harness": "claude-code", "account": "claude-code:work", "id": "a", "extra": {"config_dir": "/tmp/elsewhere"}},`+
		`{"harness": "claude-code", "account": "claude-code:work", "id": "b", "extra": {"config_dir": "~/.claude-work/"}},`+
		`{"harness": "claude-code", "account": "claude-code:gone", "id": "c", "extra": {"config_dir": "/tmp/elsewhere"}}]}`)
	sessions := s.Load(path).State.Sessions
	if len(sessions) != 3 {
		t.Fatalf("%d sessions", len(sessions))
	}
	if got := sessions[0].Extra.Get("config_dir"); got != work {
		t.Errorf("another folder: %v", got)
	}
	if got := sessions[1].Extra.Get("config_dir"); got != "~/.claude-work/" {
		t.Errorf("the configured folder written another way: %v", got)
	}
	if sessions[2].Extra.Has("config_dir") {
		t.Errorf("an account config doesn't have: %v", sessions[2].Extra.Get("config_dir"))
	}
}
