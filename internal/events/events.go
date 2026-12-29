// Package events is the event log: one JSON event per line in <state>/events.jsonl.
package events

import (
	"bufio"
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
	// readEnd is where the last Read's last whole line ended. Follow starts there, so an event appended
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

// Append adds one line, creating the folder and file as needed. E015 when it can't.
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

// Read is task's last n events, oldest first: all of them when n is nil, and every task's when task is "".
// Lines that don't parse are skipped.
func (l *EventLog) Read(n *int, task string) ([]model.Event, error) {
	if n != nil {
		return l.readLast(*n, task)
	}
	f, err := os.Open(l.Path)
	if errors.Is(err, fs.ErrNotExist) {
		l.readEnd, l.read = 0, true
		return []model.Event{}, nil
	}
	if err != nil {
		return nil, errs.New("E015", "can't read "+l.Path+": "+strerror(err))
	}
	defer f.Close()
	events := []model.Event{}
	end, err := eachLine(f, func(line []byte) {
		for _, text := range splitLines(run.DecodeReplace(line)) {
			if e, ok := parse(text); ok && matches(e, task) {
				events = append(events, e)
			}
		}
	})
	if err != nil {
		return nil, errs.New("E015", "can't read "+l.Path+": "+strerror(err))
	}
	l.readEnd, l.read = end, true
	return events, nil
}

// eachLine calls fn with each line of r up to maxLine, without its line feed, the last one even when no line
// feed ends it, and skips a longer one without holding it whole. It gives the offset after the last line feed.
func eachLine(r io.Reader, fn func(line []byte)) (int64, error) {
	br := bufio.NewReaderSize(r, 64<<10)
	var pos, end int64
	var line []byte
	long := false
	for {
		chunk, err := br.ReadSlice('\n')
		pos += int64(len(chunk))
		switch {
		case errors.Is(err, bufio.ErrBufferFull):
			if !long {
				if line = append(line, chunk...); len(line) > maxLine {
					line, long = nil, true
				}
			}
		case err == nil:
			end = pos
			if line = append(line, chunk[:len(chunk)-1]...); !long && len(line) <= maxLine {
				fn(line)
			}
			line, long = line[:0], false
		case errors.Is(err, io.EOF):
			if line = append(line, chunk...); !long && len(line) > 0 && len(line) <= maxLine {
				fn(line)
			}
			return end, nil
		default:
			return end, err
		}
	}
}

// maxLine caps a line Barn reads from the log: a longer one is skipped without being held whole. Barn's own
// events stay far below it, the longest carrying one command-line argument.
var maxLine = 16 << 20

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
		if len(stretch) > maxLine {
			return
		}
		lines := splitLines(run.DecodeReplace(stretch))
		for i := len(lines) - 1; i >= 0 && len(found) < n; i-- {
			if e, ok := parse(lines[i]); ok && matches(e, task) {
				found = append(found, e)
			}
		}
	}
	pos, sawEnd := info.Size(), false
	var carry []byte
	// long is whether the carry was dropped for passing maxLine, so the stretch up to the next line feed
	// back belongs to a line too long to read.
	long := false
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
			if long {
				long = false
			} else {
				take(data[i+1:])
			}
			data = data[:i]
		}
		if carry = data; len(carry) > maxLine {
			carry, long = nil, true
		}
	}
	if pos == 0 && !long {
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
// caller stops ranging. It starts where the last Read ended, else at the end of the file.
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
		long := false
		for {
			var size int64
			if info, err := os.Stat(l.Path); err == nil {
				size = info.Size()
			}
			if size < offset {
				offset, pending, long = 0, nil, false
			}
			if size > offset {
				chunk := readAt(l.Path, offset, min(size-offset, followChunk))
				offset += int64(len(chunk))
				lines := bytes.Split(append(pending, chunk...), []byte("\n"))
				last, complete := lines[len(lines)-1], lines[:len(lines)-1]
				if long && len(complete) > 0 {
					complete, long = complete[1:], false
				}
				if long || len(last) > maxLine {
					pending, long = nil, true
				} else {
					pending = append([]byte(nil), last...)
				}
				for _, line := range complete {
					if len(line) > maxLine {
						continue
					}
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
