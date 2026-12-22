package frontmatter

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
)

const taskMD = "---\ntype: coding\ncreated: 2026-12-01\npriority: high\nsource:\n- https://example.com/issue/1\n- typed by user\n" +
	"due: 2026-12-24\ndepends_on:\n- set-up-ci\nzz_custom: keep me\naa_other: 3\n---\n# fix-auth\n\n" +
	"Body with  trailing spaces \x20\nand a CRLF line\r\nand no final newline"

func keys(d *model.Dict) string {
	var out []string
	for _, k := range d.Keys() {
		out = append(out, k.(string))
	}
	return strings.Join(out, ",")
}

func mustSplit(t *testing.T, text string) (*model.Dict, string) {
	t.Helper()
	meta, body, err := Split(text)
	if err != nil {
		t.Fatal(err)
	}
	return meta, body
}

func TestSplitReadsKeysInOrderWithDates(t *testing.T) {
	meta, body := mustSplit(t, taskMD)
	if keys(meta) != "type,created,priority,source,due,depends_on,zz_custom,aa_other" {
		t.Fatalf("got %s", keys(meta))
	}
	if created, ok := meta.Get("created").(model.Date); !ok || created != (model.Date{Year: 2026, Month: 12, Day: 1}) {
		t.Fatalf("got %#v", meta.Get("created"))
	}
	if !model.Equal(meta.Get("depends_on"), []any{"set-up-ci"}) || meta.Get("aa_other") != 3 {
		t.Fatalf("got %s", model.Dumps(meta))
	}
	if !strings.HasPrefix(body, "# fix-auth\n") || !strings.HasSuffix(body, "and no final newline") {
		t.Fatalf("got %q", body)
	}
	if !strings.Contains(body, "\r\n") || !strings.Contains(body, "spaces  \n") {
		t.Fatalf("got %q", body)
	}
}

func TestRoundTripKeepsUnknownKeysOrderAndBody(t *testing.T) {
	meta, body := mustSplit(t, taskMD)
	path := filepath.Join(t.TempDir(), "TASK.md")
	if err := Write(path, meta, body); err != nil {
		t.Fatal(err)
	}
	meta2, body2, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if keys(meta2) != keys(meta) || !model.Equal(meta2, meta) || body2 != body {
		t.Fatalf("got %s %q", model.Dumps(meta2), body2)
	}
	data, _ := os.ReadFile(path)
	if !strings.HasSuffix(string(data), body) || Join(meta2, body2) != string(data) {
		t.Fatalf("got %q", data)
	}
	if string(data) != taskMD {
		t.Fatalf("Python writes the same text back; got %q", data)
	}
}

func TestNoFrontmatter(t *testing.T) {
	for _, text := range []string{"# just text\n", "---\nunterminated: yes\n"} {
		meta, body := mustSplit(t, text)
		if meta.Len() != 0 || body != text {
			t.Errorf("%q: got %s %q", text, model.Dumps(meta), body)
		}
	}
	if Join(&model.Dict{}, "body") != "body" || Join(nil, "body") != "body" {
		t.Fatal("join of no frontmatter")
	}
}

func TestEmptyFrontmatterAndBody(t *testing.T) {
	meta, body := mustSplit(t, "---\n---\n")
	if meta.Len() != 0 || body != "" {
		t.Fatalf("got %s %q", model.Dumps(meta), body)
	}
	meta, body = mustSplit(t, "---\na: 1\n---")
	if model.Dumps(meta) != `{"a": 1}` || body != "" {
		t.Fatalf("got %s %q", model.Dumps(meta), body)
	}
	meta, body = mustSplit(t, "--- \r\n# only a comment\r\n---\r\nbody")
	if meta.Len() != 0 || body != "body" {
		t.Fatalf("got %s %q", model.Dumps(meta), body)
	}
}

func TestUnicodeIsWrittenAsIs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "TASK.md")
	meta := model.NewDict("type", "writing", "source", "Zoë’s note")
	if err := Write(path, meta, "é\n"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "Zoë’s note") {
		t.Fatalf("got %q", data)
	}
	meta2, body, err := Read(path)
	if err != nil || !model.Equal(meta2, meta) || body != "é\n" {
		t.Fatalf("got %s %q %v", model.Dumps(meta2), body, err)
	}
}

func code(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestBadYAMLIsE011(t *testing.T) {
	_, _, err := Split("---\ntype: [unclosed\n---\n")
	if code(err) != "E011" || !strings.HasPrefix(err.(*errs.Error).Message, "task: TASK.md: frontmatter isn't YAML: ") {
		t.Fatalf("got %v", err)
	}
	_, _, err = Split("---\n- a list\n---\n")
	if code(err) != "E011" || err.(*errs.Error).Message != "task: TASK.md: frontmatter isn't a mapping" {
		t.Fatalf("got %v", err)
	}
	for _, bad := range []string{"a: 2026-13-01\n", "a: !custom x\n", "[1]: x\n", "a: 1\n...\nb: 2\n", "a: &x [*x]\n"} {
		if _, _, err := Split("---\n" + bad + "---\n"); code(err) != "E011" {
			t.Errorf("%q: got %v", bad, err)
		}
	}
	if _, _, err := Split("---\na: 2026-13-01\n---\n"); !strings.HasSuffix(err.Error(), "month must be in 1..12") {
		t.Fatalf("got %v", err)
	}
}

func TestReadNamesTheTaskByItsFolder(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "fix-auth")
	os.Mkdir(folder, 0o755)
	path := filepath.Join(folder, "TASK.md")
	os.WriteFile(path, []byte("---\n- x\n---\n"), 0o644)
	if _, _, err := Read(path); err == nil || err.(*errs.Error).Message != "fix-auth: TASK.md: frontmatter isn't a mapping" {
		t.Fatalf("got %v", err)
	}
	os.WriteFile(path, []byte("---\na: caf\xe9\n---\n"), 0o644)
	if _, _, err := Read(path); err == nil || code(err) != "" || err.Error() != "'utf-8' codec can't decode byte 0xe9 in position 10: invalid continuation byte" {
		t.Fatalf("got %v", err)
	}
	os.WriteFile(path, []byte("caf\xe9"), 0o644)
	if _, _, err := Read(path); err == nil || err.Error() != "'utf-8' codec can't decode byte 0xe9 in position 3: unexpected end of data" {
		t.Fatalf("got %v", err)
	}
	if _, _, err := Read(filepath.Join(folder, "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("got %v", err)
	}
}

func TestBOMIsIgnored(t *testing.T) {
	meta, body := mustSplit(t, "\ufeff---\ntype: x\n---\nbody")
	if model.Dumps(meta) != `{"type": "x"}` || body != "body" {
		t.Fatalf("got %s %q", model.Dumps(meta), body)
	}
	folder := filepath.Join(t.TempDir(), "a")
	os.Mkdir(folder, 0o755)
	path := filepath.Join(folder, "TASK.md")
	os.WriteFile(path, []byte("\ufeff---\ntype: coding\ncreated: 2026-12-01\npriority: high\n---\n# a\n"), 0o644)
	meta, body, err := Read(path)
	if err != nil || meta.Get("priority") != "high" || body != "# a\n" {
		t.Fatalf("got %s %q %v", model.Dumps(meta), body, err)
	}
}

func TestWriteIsAtomicAndLeavesNoTempFile(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "t")
	os.Mkdir(folder, 0o755)
	path := filepath.Join(folder, "TASK.md")
	for _, body := range []string{"one\n", "two\n"} {
		if err := Write(path, model.NewDict("type", "other"), body); err != nil {
			t.Fatal(err)
		}
	}
	entries, _ := os.ReadDir(folder)
	if len(entries) != 1 || entries[0].Name() != "TASK.md" {
		t.Fatalf("got %v", entries)
	}
	if _, body, _ := Read(path); body != "two\n" {
		t.Fatalf("got %q", body)
	}
	if err := Write(filepath.Join(folder, "no", "TASK.md"), model.NewDict("a", 1), ""); err == nil {
		t.Fatal("no error writing into a missing folder")
	}
}

func TestYAMLOneOneValues(t *testing.T) {
	meta, _ := mustSplit(t, "---\na: yes\nb: off\nc: 0x10\nd: 1:30\ne: 1e3\nf: .5\ng: ~\nh: 2026-12-01 10:00:00+01:00\ni: '5'\n---\n")
	want := `{"a": true, "b": false, "c": 16, "d": 90, "e": "1e3", "f": 0.5, "g": null, "h": "2026-12-01 10:00:00+01:00", "i": "5"}`
	if model.Dumps(meta) != want {
		t.Fatalf("got %s", model.Dumps(meta))
	}
}

func TestMatchesPyYAML(t *testing.T) {
	for _, c := range pyyamlGolden {
		meta, body, err := Split("---\n" + c.in + "---\nbody\n")
		if c.err != "" {
			if code(err) != c.err {
				t.Errorf("%q: got %v, want %s", c.in, err, c.err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", c.in, err)
			continue
		}
		if got := Join(meta, body); got != c.joined {
			t.Errorf("%q:\n--got--\n%s--want--\n%s", c.in, got, c.joined)
		}
	}
}

func TestJoinWritesTheReplacementCharacterRaw(t *testing.T) {
	out := Join(model.NewDict("source", "a\x01�b"), "")
	if !strings.Contains(out, "\"a\\x01�b\"") {
		t.Fatalf("got %q, want U+FFFD written raw inside the double quotes, as PyYAML does", out)
	}
}

func TestSplitReadsASlashEscapeAsPyYAMLDoes(t *testing.T) {
	cases := map[string]string{
		"a: \"https:\\/\\/x\"\n":                  `{"a": "https://x"}`,
		"a: \"\\/\"\nb: x\\/y\nc: 'p\\/q'\n":      `{"a": "/", "b": "x\\/y", "c": "p\\/q"}`,
		"x\\/k: \"\\/\"\nl: |\n  m\\/n\n":         `{"x\\/k": "/", "l": "m\\/n\n"}`,
		"a: [\"\\/\", x\\/y, {k\\/: \"v\\/\"}]\n": `{"a": ["/", "x\\/y", {"k\\/": "v/"}]}`,
		"a: x\\/y\nb: \"\\u002F\"\n":              `{"a": "x\\/y", "b": "/"}`,
	}
	for in, want := range cases {
		meta, _, err := Split("---\n" + in + "---\n")
		if err != nil || model.Dumps(meta) != want {
			t.Errorf("%q: got %s %v", in, model.Dumps(meta), err)
		}
	}
	if _, _, err := Split("---\na: x\\u002Fy\nb: \"\\/\"\n---\n"); err == nil {
		t.Error("a literal \\u002F and a slash escape: read")
	}
}

// A Python object tag in the frontmatter is refused as E011 and builds nothing.
func TestAPythonObjectTagIsE011(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "ran")
	for _, tag := range []string{
		"a: !!python/object:os.system {}\n",
		"a: !!python/object/apply:os.system ['touch " + marker + "']\n",
		"a: !!python/name:os.system ''\n",
	} {
		path := filepath.Join(dir, "fix-auth", "TASK.md")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("---\ntype: coding\n"+tag+"---\nbody\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := Read(path); code(err) != "E011" {
			t.Errorf("%q: got %v", tag, err)
		}
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the tag ran", err)
	}
}

// WriteAtomic never writes into the old file, so a write cut short at any point before its rename
// leaves the old file whole; one that fails leaves no temp file.
func TestAnInterruptedWriteLeavesTheOldFileWhole(t *testing.T) {
	folder := t.TempDir()
	path := filepath.Join(folder, ".barn.json")
	if err := WriteAtomic(path, []byte(`{"on": "fake:work"}`+"\n")); err != nil {
		t.Fatal(err)
	}
	old, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if err := WriteAtomic(path, []byte(`{"on": "fake:second"}`+"\n")); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 64)
	n, _ := old.Read(data)
	if string(data[:n]) != `{"on": "fake:work"}`+"\n" {
		t.Fatalf("the old file was written in place: %q", data[:n])
	}

	if err := os.Chmod(folder, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(folder, 0o755) })
	if err := WriteAtomic(path, []byte("half")); err == nil {
		t.Skip("the folder is still writable (running as root?)")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != `{"on": "fake:second"}`+"\n" {
		t.Fatalf("got %q %v", got, err)
	}
	if entries, _ := os.ReadDir(folder); len(entries) != 1 {
		t.Fatalf("left %v", entries)
	}
}
