package events

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/testutil"
)

// barn events -n reads the log from its end, so a huge log costs no more than its last lines.
func TestReadLastNDoesNotLoadTheWholeLog(t *testing.T) {
	testutil.Isolated(t)
	path := filepath.Join(t.TempDir(), "events.jsonl")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(64 << 20); err != nil {
		t.Fatal(err)
	}
	f.Close()
	log := NewEventLog(path)
	appendTo(t, path, "\n")
	for i := range 5 {
		log.Append(ev("task.created", string(rune('a'+i)), i))
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	got := mustRead(t, log, intp(2), "", "")
	runtime.ReadMemStats(&after)
	if kinds(got) != "task.created task.created" || got[0].Task != "d" || got[1].Task != "e" {
		t.Fatal(got)
	}
	if used := after.TotalAlloc - before.TotalAlloc; used > 4<<20 {
		t.Fatalf("allocated %d bytes for 2 events", used)
	}
}

// Reading the last n from the end gives what reading it all and keeping the last n gives, block by block.
func TestReadLastNMatchesReadingItAll(t *testing.T) {
	testutil.Isolated(t)
	old := tailBlock
	t.Cleanup(func() { tailBlock = old })
	var b strings.Builder
	for i := range 12 {
		b.WriteString(model.Dumps(ev([]string{"task.created", "task.started", "harness.limit"}[i%3], string(rune('a'+i%4)), i).ToDict()))
		b.WriteString([]string{"\n", "\r\n", "\n\n", "\nnot json\n", "\n\xff\xfe\n", "\x0b"}[i%6])
	}
	text := b.String()
	for _, tail := range []string{"", `{"schema_version": 1, "kind": "task.sta`} {
		path := filepath.Join(t.TempDir(), "events.jsonl")
		if err := os.WriteFile(path, []byte(text+tail), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, block := range []int{1, 3, 7, 64, 1 << 16} {
			tailBlock = block
			for _, filter := range [][2]string{{"", ""}, {"task.*", ""}, {"", "b"}, {"nope", ""}} {
				whole := NewEventLog(path)
				all := mustRead(t, whole, nil, filter[0], filter[1])
				for n := -1; n <= len(all)+2; n++ {
					want := all[max(0, len(all)-max(n, 0)):]
					if n <= 0 {
						want = nil
					}
					last := NewEventLog(path)
					got := mustRead(t, last, intp(n), filter[0], filter[1])
					if len(got) != len(want) {
						t.Fatalf("block %d %v n %d: got %d, want %d", block, filter, n, len(got), len(want))
					}
					for i := range got {
						if model.Dumps(got[i].ToDict()) != model.Dumps(want[i].ToDict()) {
							t.Fatalf("block %d n %d: event %d differs", block, n, i)
						}
					}
					if last.readEnd != whole.readEnd || !last.read {
						t.Fatalf("block %d n %d: readEnd %d, want %d", block, n, last.readEnd, whole.readEnd)
					}
				}
			}
		}
	}
}
