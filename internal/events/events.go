// Package events is the event log: one JSON event per line in <state>/events.jsonl.
package events

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"iter"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/frontmatter"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// EventLog is the log at Path.
type EventLog struct {
	Path string
	// readEnd is where the last Read's last whole line ended; Follow starts there, so an event appended
	// between the two isn't missed.
	readEnd int64
	read    bool
}

// NewEventLog is the log at path.
func NewEventLog(path string) *EventLog { return &EventLog{Path: path} }

func parse(line string) (model.Event, bool) {
	d, err := model.LoadsDict(line)
	if err != nil {
		return model.Event{}, false
	}
	e, err := model.EventFromDict(d)
	return e, err == nil
}

func matches(e model.Event, task string) bool {
	return task == "" || e.Task == task
}

// Append adds one line, creating the folder and file as needed; E015 when it can't.
func (l *EventLog) Append(event model.Event) error {
	line := model.Dumps(event.ToDict()) + "\n"
	if err := frontmatter.MkdirPrivate(filepath.Dir(l.Path), filepath.Dir(l.Path)); err != nil {
		return errs.New("E015", "can't write "+l.Path+": "+strerror(err))
	}
	f, err := os.OpenFile(l.Path, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return errs.New("E015", "can't write "+l.Path+": "+strerror(err))
	}
	if info, serr := f.Stat(); serr == nil && info.Mode().Perm()&0o077 != 0 {
		err = f.Chmod(0o600)
	}
	if err == nil {
		var cut bool
		if cut, err = endsCut(f); err == nil {
			if cut {
				line = "\n" + line
			}
			_, err = f.WriteString(line)
		}
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return errs.New("E015", "can't write "+l.Path+": "+strerror(err))
	}
	return nil
}

// endsCut is whether f's last line has no newline, as when a command was killed mid-write. The next
// event then starts on a line of its own, so only the cut line is lost.
func endsCut(f *os.File) (bool, error) {
	info, err := f.Stat()
	if err != nil || info.Size() == 0 {
		return false, err
	}
	last := make([]byte, 1)
	if _, err := f.ReadAt(last, info.Size()-1); err != nil {
		return false, err
	}
	return last[0] != '\n', nil
}

// Read is the events, oldest first, of task when it isn't "", the last n of them (all of them when n is nil).
// Lines that don't parse are skipped.
func (l *EventLog) Read(n *int, task string) ([]model.Event, error) {
	if n != nil {
		return l.readLast(*n, task)
	}
	data, err := os.ReadFile(l.Path)
	if errors.Is(err, fs.ErrNotExist) {
		l.readEnd, l.read = 0, true
		return []model.Event{}, nil
	}
	if err != nil {
		return nil, errs.New("E015", "can't read "+l.Path+": "+strerror(err))
	}
	l.readEnd, l.read = int64(bytes.LastIndexByte(data, '\n')+1), true
	events := []model.Event{}
	for _, line := range splitLines(run.DecodeReplace(data)) {
		if e, ok := parse(line); ok && matches(e, task) {
			events = append(events, e)
		}
	}
	return events, nil
}

// tailBlock is how much readLast reads at a time.
var tailBlock = 1 << 16

// readLast is Read's last n, reading the log backwards a block at a time and stopping once it has them.
func (l *EventLog) readLast(n int, task string) ([]model.Event, error) {
	f, err := os.Open(l.Path)
	if errors.Is(err, fs.ErrNotExist) {
		l.readEnd, l.read = 0, true
		return []model.Event{}, nil
	}
	if err != nil {
		return nil, errs.New("E015", "can't read "+l.Path+": "+strerror(err))
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, errs.New("E015", "can't read "+l.Path+": "+strerror(err))
	}
	var found []model.Event
	// take parses one stretch between line feeds, last line first.
	take := func(stretch []byte) {
		lines := splitLines(run.DecodeReplace(stretch))
		for i := len(lines) - 1; i >= 0 && len(found) < n; i-- {
			if e, ok := parse(lines[i]); ok && matches(e, task) {
				found = append(found, e)
			}
		}
	}
	pos, sawEnd := info.Size(), false
	var carry []byte
	for pos > 0 && (len(found) < n || !sawEnd) {
		size := int64(min(int64(tailBlock), pos))
		pos -= size
		data := make([]byte, size, size+int64(len(carry)))
		if _, err := f.ReadAt(data, pos); err != nil && !errors.Is(err, io.EOF) {
			return nil, errs.New("E015", "can't read "+l.Path+": "+strerror(err))
		}
		data = append(data, carry...)
		for {
			i := bytes.LastIndexByte(data, '\n')
			if i < 0 {
				break
			}
			if !sawEnd {
				l.readEnd, sawEnd = pos+int64(i)+1, true
			}
			take(data[i+1:])
			data = data[:i]
		}
		carry = data
	}
	if pos == 0 {
		take(carry)
	}
	if !sawEnd {
		l.readEnd = 0
	}
	l.read = true
	slices.Reverse(found)
	if found == nil {
		found = []model.Event{}
	}
	return found, nil
}

// Follow yields new events as they're appended, checking every poll (half a second when 0), until the
// caller stops ranging. After a Read it starts where that Read ended; otherwise at the end of the file.
func (l *EventLog) Follow(task string, poll time.Duration) iter.Seq[model.Event] {
	if poll <= 0 {
		poll = 500 * time.Millisecond
	}
	return func(yield func(model.Event) bool) {
		offset := l.readEnd
		if !l.read {
			if info, err := os.Stat(l.Path); err == nil {
				offset = info.Size()
			}
		}
		var pending []byte
		for {
			var size int64
			if info, err := os.Stat(l.Path); err == nil {
				size = info.Size()
			}
			if size < offset {
				offset, pending = 0, nil
			}
			if size > offset {
				chunk := readAt(l.Path, offset, min(size-offset, followChunk))
				offset += int64(len(chunk))
				lines := bytes.Split(append(pending, chunk...), []byte("\n"))
				pending = append([]byte(nil), lines[len(lines)-1]...)
				for _, line := range lines[:len(lines)-1] {
					if e, ok := parse(run.DecodeReplace(line)); ok && matches(e, task) {
						if !yield(e) {
							return
						}
					}
				}
				continue
			}
			time.Sleep(poll)
		}
	}
}

// followChunk bounds what Follow reads at a time.
const followChunk = 1 << 20

func readAt(path string, offset, n int64) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	buf := make([]byte, n)
	got, _ := io.ReadFull(io.NewSectionReader(f, offset, n), buf)
	return buf[:got]
}

// splitLines splits text at line breaks as Python's str.splitlines does.
func splitLines(text string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(text); {
		r, size := rune(text[i]), 1
		if r >= 0x80 {
			r, size = utf8.DecodeRuneInString(text[i:])
		}
		switch r {
		case '\n', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
			lines = append(lines, text[start:i])
			start = i + size
		case '\r':
			lines = append(lines, text[start:i])
			if i+1 < len(text) && text[i+1] == '\n' {
				size++
			}
			start = i + size
		}
		i += size
	}
	if start < len(text) {
		lines = append(lines, text[start:])
	}
	return lines
}

// strerror is an OS error's text as Python's strerror: "Not a directory".
func strerror(err error) string {
	var no syscall.Errno
	if errors.As(err, &no) {
		text := no.Error()
		if text != "" {
			return strings.ToUpper(text[:1]) + text[1:]
		}
	}
	return err.Error()
}
