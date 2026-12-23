package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/frontmatter"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/testutil"
)

const none = "\x00none"

// writeTask writes a task folder with this frontmatter, and a sidecar with its status unless it's to do.
func writeTask(t *testing.T, root, status, name, fmText string, body ...string) string {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	b := "# " + name + "\n"
	if len(body) > 0 && body[0] != "" {
		b = body[0]
	}
	writeFile(t, filepath.Join(path, "TASK.md"), "---\n"+fmText+"---\n"+b)
	if status != "todo" {
		writeFile(t, filepath.Join(path, Sidecar), `{"schema_version": 1, "status": "`+status+`"}`)
	}
	return path
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

// fm is frontmatter with type: coding and created: 2026-12-01, then keys and values in pairs; a value of
// none drops the key.
func fm(pairs ...string) string {
	keys := []string{"type", "created"}
	values := map[string]string{"type": "coding", "created": "2026-12-01"}
	for i := 0; i < len(pairs); i += 2 {
		if _, ok := values[pairs[i]]; !ok {
			keys = append(keys, pairs[i])
		}
		values[pairs[i]] = pairs[i+1]
	}
	var b strings.Builder
	for _, k := range keys {
		if values[k] != none {
			fmt.Fprintf(&b, "%s: %s\n", k, values[k])
		}
	}
	return b.String()
}

func newStore(t *testing.T) *TaskStore {
	t.Helper()
	testutil.Isolated(t)
	s := NewTaskStore(filepath.Join(t.TempDir(), "Tasks"))
	if err := s.EnsureLayout(); err != nil {
		t.Fatal(err)
	}
	return s
}

func code(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func message(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Message
	}
	return ""
}

// must is v, or a panic that fails the test when err is set.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func names(tasks []*model.Task) []string {
	out := []string{}
	for _, task := range tasks {
		out = append(out, task.Name)
	}
	return out
}

func dirNames(t *testing.T, path string) []string {
	t.Helper()
	entries := must(os.ReadDir(path))
	out := []string{}
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func todoMeta(kv ...any) *model.Dict { return model.NewDict(kv...) }

func TestEnsureLayoutMakesOnlyTheRoot(t *testing.T) {
	s := newStore(t)
	if got := dirNames(t, s.Root); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestCreateWritesTaskMd(t *testing.T) {
	s := newStore(t)
	meta := todoMeta("type", "coding", "created", model.Date{Year: 2026, Month: 12, Day: 18}, "priority", "high", "zz", 1)
	task := must(s.Create("fix-auth", meta, "# fix-auth\n"))
	if task.Status != model.Todo || task.Path != filepath.Join(s.Root, "fix-auth") {
		t.Fatal(task.Status, task.Path)
	}
	if isDirPath(filepath.Join(task.Path, "refs")) {
		t.Fatal("refs was made")
	}
	if !model.Equal(task.Meta.Keys(), []any{"type", "created", "priority", "zz"}) || task.Body != "# fix-auth\n" {
		t.Fatal(task.Meta.Keys(), task.Body)
	}
}

func TestCreateAndMakeFolderRefuseBadNames(t *testing.T) {
	for _, name := range []string{"Fix", "-x", "a_b", "a b", "", "a/b", "..", "x\n"} {
		t.Run(fmt.Sprintf("%q", name), func(t *testing.T) {
			s := newStore(t)
			if _, err := s.Create(name, &model.Dict{}, ""); code(err) != "E011" {
				t.Fatal("create", err)
			}
			if _, err := s.MakeFolder(name); code(err) != "E011" {
				t.Fatal("make_folder", err)
			}
		})
	}
}

func TestCreateRefusesATakenNameInAnyStatus(t *testing.T) {
	s := newStore(t)
	writeTask(t, s.Root, "done", "fix-auth", fm())
	if _, err := s.Create("fix-auth", todoMeta("type", "other"), ""); code(err) != "E003" {
		t.Fatal(err)
	}
	if _, err := s.MakeFolder("fix-auth"); code(err) == "" {
		t.Fatal(err)
	}
}

func TestMakeFolder(t *testing.T) {
	s := newStore(t)
	path := must(s.MakeFolder("x1"))
	if !isDirPath(path) || isDirPath(filepath.Join(path, "refs")) || exists(filepath.Join(path, "TASK.md")) {
		t.Fatal(path)
	}
}

func TestFindExactThenPrefix(t *testing.T) {
	s := newStore(t)
	writeTask(t, s.Root, "todo", "fix", fm())
	writeTask(t, s.Root, "in-progress", "fix-auth", fm())
	writeTask(t, s.Root, "done", "write-docs", fm())
	if must(s.Find("fix")).Name != "fix" {
		t.Fatal("fix")
	}
	if must(s.Find("fix-a")).Status != model.InProgress {
		t.Fatal("fix-a")
	}
	if must(s.Find("wr")).Status != model.Done {
		t.Fatal("wr")
	}
}

func TestFindSkipsFoldersWithNoTaskFile(t *testing.T) {
	s := newStore(t)
	writeTask(t, s.Root, "todo", "deploy", fm())
	mkdir(t, filepath.Join(s.Root, "deploy-old"))
	must(s.MakeFolder("fix-notes"))
	if _, err := s.Find("fix-notes"); code(err) != "E001" {
		t.Fatalf("fix-notes: %v", err)
	}
	if _, err := s.Find("fix"); code(err) != "E001" {
		t.Fatalf("fix: %v", err)
	}
	if got := must(s.Find("depl")); got.Name != "deploy" {
		t.Fatalf("depl: %s", got.Name)
	}
	if got := must(s.FindExact("fix-notes")); got.Name != "fix-notes" {
		t.Fatalf("FindExact: %s", got.Name)
	}
}

func TestFindNeverTakesAnIntakeFolderAsAPrefix(t *testing.T) {
	s := newStore(t)
	must(s.MakeFolder("foo"))
	writeTask(t, s.Root, "in-progress", "foo-bar", fm())
	if got, err := s.Find("foo"); code(err) != "E001" {
		t.Fatalf("Find(foo) gave %v %v, not E001", got, err)
	}
	if got := must(s.Find("foo-b")); got.Name != "foo-bar" {
		t.Fatalf("foo-b: %s", got.Name)
	}
}

func TestFindNoneAndSeveral(t *testing.T) {
	s := newStore(t)
	writeTask(t, s.Root, "todo", "fix-auth", fm())
	writeTask(t, s.Root, "done", "fix-build", fm())
	if _, err := s.Find("nope"); code(err) != "E001" {
		t.Fatal(err)
	}
	_, err := s.Find("fix")
	if code(err) != "E002" || !strings.Contains(message(err), "fix-auth, fix-build") {
		t.Fatal(err)
	}
}

func TestListSortingAndSkips(t *testing.T) {
	s := newStore(t)
	writeTask(t, s.Root, "todo", "low-one", fm("priority", "low"))
	writeTask(t, s.Root, "todo", "high-late", fm("priority", "high", "due", "2027-01-10"))
	writeTask(t, s.Root, "todo", "high-soon", fm("priority", "high", "due", "2026-12-20"))
	writeTask(t, s.Root, "todo", "high-nodue-old", fm("priority", "high", "created", "2026-11-01"))
	writeTask(t, s.Root, "todo", "high-nodue-new", fm("priority", "high", "created", "2026-12-02"))
	writeTask(t, s.Root, "todo", "med-b", fm())
	writeTask(t, s.Root, "todo", "med-a", fm("priority", none))
	writeTask(t, s.Root, "in-progress", "working", fm("priority", "low"))
	writeTask(t, s.Root, "done", "finished", fm("priority", "high"))
	mkdir(t, filepath.Join(s.Root, "no-task-md"))
	mkdir(t, filepath.Join(s.Root, ".hidden"))
	want := []string{"working", "high-soon", "high-late", "high-nodue-old", "high-nodue-new", "med-a", "med-b", "low-one", "finished"}
	if got := names(must(s.List(nil))); !slices.Equal(got, want) {
		t.Fatal(got)
	}
	if got := names(must(s.List([]model.Status{model.Done}))); !slices.Equal(got, []string{"finished"}) {
		t.Fatal(got)
	}
}

func TestListToleratesBadValues(t *testing.T) {
	s := newStore(t)
	writeTask(t, s.Root, "todo", "a", fm("due", "soon", "priority", "urgent"))
	writeTask(t, s.Root, "todo", "b", fm("due", "2026-12-20"))
	mkdir(t, filepath.Join(s.Root, "c"))
	writeFile(t, filepath.Join(s.Root, "c", "TASK.md"), "---\ntype: [broken\n---\nbody\n")
	if got := names(must(s.List(nil))); !slices.Equal(got, []string{"b", "a", "c"}) {
		t.Fatal(got)
	}
}

func TestList300TasksFast(t *testing.T) {
	s := newStore(t)
	for i := range 300 {
		deps := ""
		if i > 0 {
			deps = fmt.Sprintf("depends_on:\n- task-%03d\n", i-1)
		}
		writeTask(t, s.Root, []string{"todo", "in-progress", "done"}[i%3], fmt.Sprintf("task-%03d", i),
			fm("priority", []string{"low", "medium", "high"}[i%3], "due", fmt.Sprintf("2027-01-%02d", i%28+1))+deps,
			fmt.Sprintf("# task %d\n\n", i)+strings.Repeat("Some text.\n", 20))
	}
	start := time.Now()
	tasks := must(s.List(nil))
	elapsed := time.Since(start)
	if len(tasks) != 300 || elapsed > 1500*time.Millisecond {
		t.Fatal(len(tasks), elapsed)
	}
}

func TestSetStatusKeepsTheFolder(t *testing.T) {
	s := newStore(t)
	task := must(s.Create("fix-auth", todoMeta("type", "coding"), "body\n"))
	moved := must(s.SetStatus(task, model.InProgress))
	if moved.Status != model.InProgress || moved.Path != task.Path || moved.Body != "body\n" {
		t.Fatal(moved.Status, moved.Path, moved.Body)
	}
	if got := s.Load(task.Path).Status; got != model.InProgress {
		t.Fatal(got)
	}
	if got := must(s.List([]model.Status{model.InProgress})); len(got) != 1 || got[0].Name != "fix-auth" {
		t.Fatal(got)
	}
}

func TestSetStatusRefusesAStatusChangedSinceTheRead(t *testing.T) {
	s := newStore(t)
	stale := must(s.Create("fix-auth", todoMeta("type", "coding"), ""))
	must(s.SetStatus(stale, model.InProgress))
	if _, err := s.SetStatus(stale, model.Done); code(err) != "E004" {
		t.Fatal(err)
	}
	if got := s.Load(stale.Path).Status; got != model.InProgress {
		t.Fatal(got)
	}
}

func TestSaveStateKeepsTheStatusOnDisk(t *testing.T) {
	s := newStore(t)
	stale := must(s.Create("fix-auth", todoMeta("type", "coding"), ""))
	must(s.SetStatus(stale, model.InProgress))
	stale.State.On = "fake:a"
	if err := s.SaveState(stale); err != nil {
		t.Fatal(err)
	}
	loaded := s.Load(stale.Path)
	if loaded.Status != model.InProgress || loaded.State.On != "fake:a" || stale.Status != model.InProgress {
		t.Fatal(loaded.Status, loaded.State.On, stale.Status)
	}
}

func TestOnlyOneOfManyStatusChangesWins(t *testing.T) {
	s := newStore(t)
	task := must(s.Create("fix-auth", todoMeta("type", "coding"), ""))
	var wg sync.WaitGroup
	results := make(chan error, 20)
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := NewTaskStore(s.Root).SetStatus(task, model.InProgress)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	won := 0
	for err := range results {
		switch code(err) {
		case "":
			won++
		case "E004":
		default:
			t.Fatal(err)
		}
	}
	if won != 1 {
		t.Fatal(won)
	}
}

func TestAFolderWithNoSidecarIsToDo(t *testing.T) {
	s := newStore(t)
	mkdir(t, filepath.Join(s.Root, "by-hand"))
	writeFile(t, filepath.Join(s.Root, "by-hand", "TASK.md"), "---\ntype: other\n---\n")
	if got := must(s.Find("by-hand")).Status; got != model.Todo {
		t.Fatal(got)
	}
	writeFile(t, filepath.Join(s.Root, "by-hand", Sidecar), `{"schema_version": 1, "status": "doing"}`)
	task := must(s.Find("by-hand"))
	if task.Status != model.Todo || code(s.CheckWritable(task)) != "E011" {
		t.Fatal(task.Status)
	}
	if _, err := s.SetStatus(task, model.InProgress); code(err) != "E011" {
		t.Fatal(err)
	}
}

func TestSidecarRoundTrip(t *testing.T) {
	s := newStore(t)
	task := must(s.Create("fix-auth", todoMeta("type", "coding"), ""))
	if !model.Equal(task.State.ToDict(), (&model.TaskState{}).ToDict()) {
		t.Fatal(task.State)
	}
	ref := model.SessionRef{Harness: "claude-code", Account: "work", ID: "46457969",
		Extra: model.NewDict("session_id", "4645-x"), StartedAt: clock.Now()}
	task.State = model.TaskState{On: "claude-code:work", Folder: "/w", StartedAt: clock.Now(), Sessions: []model.SessionRef{ref}}
	if err := s.SaveState(task); err != nil {
		t.Fatal(err)
	}
	data := must(model.LoadsDict(readFile(t, filepath.Join(task.Path, Sidecar))))
	if !model.Equal(data.Get("schema_version"), 1) || data.Get("started_at") != "2026-12-18T23:00:00+01:00" {
		t.Fatal(data)
	}
	want := task.State.ToDict()
	if got := s.Load(task.Path).State.ToDict(); !model.Equal(got, want) {
		t.Fatal(got)
	}
	if got := dirNames(t, task.Path); !slices.Equal(got, []string{Sidecar, "TASK.md"}) {
		t.Fatal(got)
	}
	moved := must(s.SetStatus(task, model.InProgress))
	if moved.State.Status != model.InProgress {
		t.Fatal(moved.State.Status)
	}
	moved.State.Status = model.Todo
	if got := moved.State.ToDict(); !model.Equal(got, want) {
		t.Fatal(got)
	}
}

func TestUnreadableSidecarLoadsAsEmptyAndIsAnError(t *testing.T) {
	s := newStore(t)
	task := must(s.Create("fix-auth", todoMeta("type", "coding", "created", model.Date{Year: 2026, Month: 12, Day: 1}), ""))
	writeFile(t, filepath.Join(task.Path, Sidecar), "{not json")
	loaded := s.Load(task.Path)
	if !model.Equal(loaded.State.ToDict(), (&model.TaskState{}).ToDict()) {
		t.Fatal(loaded.State)
	}
	found := must(s.Validate(loaded))
	if len(found) != 1 || found[0].Level != "error" || !strings.Contains(found[0].Message, Sidecar) {
		t.Fatal(found)
	}
}

func problems(t *testing.T, s *TaskStore, path string) []Problem {
	t.Helper()
	return must(s.Validate(s.Load(path)))
}

func TestValidateAGoodTask(t *testing.T) {
	s := newStore(t)
	writeTask(t, s.Root, "done", "base", fm())
	path := writeTask(t, s.Root, "todo", "good",
		fm("priority", "low", "due", "2027-01-01", "source", "typed by user", "repo", "r", "branch", "b", "folder", "~/w")+
			"depends_on:\n- base\nbranches:\n- x\nworktree: w\nteam: infra\n")
	if got := problems(t, s, path); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestTypeAndCreatedAreOptionalAndTypeIsAnyText(t *testing.T) {
	s := newStore(t)
	for name, frontmatter := range map[string]string{
		"chore":   fm("type", "chore"),
		"no-type": fm("type", none),
		"bare":    fm("type", none, "created", none, "priority", "low"),
		"empty":   fm("type", "", "created", ""),
		"nulls":   fm("type", "null", "created", "~"),
	} {
		if got := problems(t, s, writeTask(t, s.Root, "todo", name, frontmatter)); len(got) != 0 {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestATaskWithoutCreatedSortsAfterTheDatedOnes(t *testing.T) {
	s := newStore(t)
	writeTask(t, s.Root, "todo", "a-undated", fm("created", none))
	writeTask(t, s.Root, "todo", "b-empty", fm("created", ""))
	writeTask(t, s.Root, "todo", "z-late", fm("created", "2026-12-20"))
	writeTask(t, s.Root, "todo", "y-early", fm("created", "2026-01-02"))
	if got := names(must(s.List(nil))); !slices.Equal(got, []string{"y-early", "z-late", "a-undated", "b-empty"}) {
		t.Fatal(got)
	}
}

func TestValidateWarnsAboutDependsOnItselfOrACycle(t *testing.T) {
	s := newStore(t)
	self := writeTask(t, s.Root, "todo", "self", fm()+"depends_on:\n- self\n")
	a := writeTask(t, s.Root, "todo", "a", fm()+"depends_on:\n- b\n")
	writeTask(t, s.Root, "in-progress", "b", fm()+"depends_on:\n- c\n")
	writeTask(t, s.Root, "done", "c", fm()+"depends_on:\n- a\n- self\n")
	free := writeTask(t, s.Root, "todo", "free", fm()+"depends_on:\n- self\n- c\n")
	if got := problems(t, s, self); !slices.Equal(got, []Problem{{"warning", "depends_on names this task"}}) {
		t.Errorf("self: %v", got)
	}
	if got := problems(t, s, a); !slices.Equal(got, []Problem{{"warning", "depends_on makes a cycle: a → b → c → a"}}) {
		t.Errorf("a: %v", got)
	}
	if got := problems(t, s, free); len(got) != 0 {
		t.Errorf("free: %v", got)
	}
}

// The cycle check reads each other task's TASK.md once per store, however long the chain.
func TestValidateReadsEachTaskOnceForTheCycleCheck(t *testing.T) {
	s := newStore(t)
	const n = 400
	name := func(i int) string { return fmt.Sprintf("t%03d", i%n) }
	for i := 0; i < n; i++ {
		writeTask(t, s.Root, "todo", name(i), fm()+"depends_on:\n- "+name(i+1)+"\n")
	}
	reads := 0
	old := readMeta
	readMeta = func(folder string) (*model.Dict, bool) { reads++; return old(folder) }
	t.Cleanup(func() { readMeta = old })
	tasks := must(s.List(nil))
	for _, task := range tasks {
		found := must(s.Validate(task))
		if len(found) != 1 || !strings.HasPrefix(found[0].Message, "depends_on makes a cycle: "+task.Name+" → ") ||
			strings.Count(found[0].Message, "→") != n {
			t.Fatalf("%s: %v", task.Name, found)
		}
	}
	if reads != n {
		t.Errorf("%d reads for %d tasks", reads, n)
	}
}

func TestValidateRereadsAfterTheStoreWrites(t *testing.T) {
	s := newStore(t)
	a := writeTask(t, s.Root, "todo", "a", fm()+"depends_on:\n- b\n")
	writeTask(t, s.Root, "todo", "b", fm())
	if got := problems(t, s, a); len(got) != 0 {
		t.Fatal(got)
	}
	writeTask(t, s.Root, "todo", "b", fm()+"depends_on:\n- a\n")
	moved := must(s.SetStatus(s.Load(filepath.Join(s.Root, "b")), model.InProgress))
	if got := problems(t, s, a); !slices.Equal(got, []Problem{{"warning", "depends_on makes a cycle: a → b → a"}}) {
		t.Fatalf("after %s moved: %v", moved.Name, got)
	}
}

func TestValidateErrors(t *testing.T) {
	cases := []struct{ frontmatter, expected string }{
		{fm("type", "3"), "type 3 isn't text"},
		{fm("type", "[a, b]"), "type ['a', 'b'] isn't text"},
		{fm("priority", "urgent"), "priority 'urgent'"},
		{fm("created", "yesterday"), "created 'yesterday'"},
		{fm("created", "3"), "created 3 isn't a date"},
		{fm("due", ""), "due None isn't a date"},
		{fm("due", "next week"), "due 'next week'"},
		{fm("due", "2027-13-01"), "frontmatter isn't YAML"},
		{fm("due", "2027-01-01 10:00:00"), "due datetime"},
		{fm("depends_on", "other"), "depends_on isn't a list"},
		{fm() + "depends_on:\n- 3\n", "depends_on isn't a list"},
	}
	for _, c := range cases {
		t.Run(c.expected, func(t *testing.T) {
			s := newStore(t)
			path := writeTask(t, s.Root, "todo", "t", c.frontmatter)
			found := problems(t, s, path)
			if !slices.ContainsFunc(found, func(p Problem) bool {
				return p.Level == "error" && strings.HasPrefix(p.Message, c.expected)
			}) {
				t.Fatal(found)
			}
		})
	}
}

func TestValidateMissingTaskMdAndFrontmatter(t *testing.T) {
	s := newStore(t)
	mkdir(t, filepath.Join(s.Root, "empty"))
	if got := problems(t, s, filepath.Join(s.Root, "empty")); !slices.Equal(got, []Problem{{"error", "no TASK.md"}}) {
		t.Fatal(got)
	}
	mkdir(t, filepath.Join(s.Root, "plain"))
	writeFile(t, filepath.Join(s.Root, "plain", "TASK.md"), "# plain\n")
	if got := problems(t, s, filepath.Join(s.Root, "plain")); !slices.Equal(got, []Problem{{"error", "no frontmatter"}}) {
		t.Fatal(got)
	}
	mkdir(t, filepath.Join(s.Root, "bad"))
	writeFile(t, filepath.Join(s.Root, "bad", "TASK.md"), "---\ntype: [x\n---\n")
	if got := problems(t, s, filepath.Join(s.Root, "bad")); len(got) == 0 || got[0].Level != "error" {
		t.Fatal(got)
	}
}

func TestValidateFlagsOnlyLikelyTyposOfKeysItReads(t *testing.T) {
	cases := []struct{ key, want string }{
		{"team", ""}, {"owner", ""}, {"dev", ""}, {"project", ""},
		{"Priority", "priority"}, {"prioirty", "priority"}, {"tpye", "type"}, {"depend_on", "depends_on"},
		{"brnach", "branch"}, {"fodler", "folder"}, {"repos", "repo"},
	}
	for _, c := range cases {
		s := newStore(t)
		path := writeTask(t, s.Root, "todo", "t", fm(c.key, "x"))
		var want []Problem
		if c.want != "" {
			want = []Problem{{"warning", "unknown key " + c.key + " (did you mean " + c.want + "?)"}}
		}
		if got := problems(t, s, path); !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", c.key, got, want)
		}
	}
}

func TestValidateKeepsNonStringKeysSilent(t *testing.T) {
	s := newStore(t)
	path := writeTask(t, s.Root, "todo", "yr", fm()+"2026: q1 goal\nyes: maybe\n")
	if got := problems(t, s, path); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestNearKeySkipsKeysOfAnotherLength(t *testing.T) {
	start := time.Now()
	if got := NearKey(strings.Repeat("x", 1<<20)); got != "" {
		t.Fatalf("got %q", got)
	}
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Errorf("a 1 MiB key took %v", elapsed)
	}
}

func TestNearKeyOfAKnownKeyAllocatesNothing(t *testing.T) {
	for _, k := range keyOrder {
		if n := testing.AllocsPerRun(10, func() {
			if got := NearKey(k); got != "" {
				t.Errorf("%s: got %q", k, got)
			}
		}); n != 0 {
			t.Errorf("%s: %v allocations", k, n)
		}
	}
}

func TestValidateWarnings(t *testing.T) {
	s := newStore(t)
	path := writeTask(t, s.Root, "todo", "t", fm("prioirty", "high")+"depends_on:\n- ghost\n")
	want := []Problem{{"warning", "unknown key prioirty (did you mean priority?)"}, {"warning", "depends_on: no task named ghost"}}
	if got := problems(t, s, path); !slices.Equal(got, want) {
		t.Fatal(got)
	}
}

func TestWaitingOn(t *testing.T) {
	s := newStore(t)
	writeTask(t, s.Root, "done", "done-dep", fm())
	writeTask(t, s.Root, "todo", "todo-dep", fm())
	path := writeTask(t, s.Root, "todo", "t", fm()+"depends_on:\n- done-dep\n- todo-dep\n- missing\n")
	if got := must(s.WaitingOn(s.Load(path))); !slices.Equal(got, []string{"todo-dep", "missing"}) {
		t.Fatal(got)
	}
	other := s.Load(writeTask(t, s.Root, "todo", "s", fm("depends_on", "x")))
	if got := must(s.WaitingOn(other)); !slices.Equal(got, []string{"x"}) {
		t.Fatal(got)
	}
}

func TestRemove(t *testing.T) {
	s := newStore(t)
	task := must(s.Create("fix-auth", todoMeta("type", "coding"), ""))
	if err := s.Remove(task); err != nil {
		t.Fatal(err)
	}
	if exists(task.Path) || !isDirPath(s.Root) {
		t.Fatal("not removed")
	}
}

func TestRemoveRefusesAPathOutsideTheRoot(t *testing.T) {
	s := newStore(t)
	outside := filepath.Join(t.TempDir(), "elsewhere", "todo", "x")
	mkdir(t, outside)
	if err := s.Remove(s.Load(outside)); err == nil || !exists(outside) {
		t.Fatal(err)
	}
}

// Review of #139

func TestDependsOnIsReadTolerantly(t *testing.T) {
	s := newStore(t)
	one := s.Load(writeTask(t, s.Root, "todo", "one", fm("depends_on", "base")))
	nums := s.Load(writeTask(t, s.Root, "todo", "nums", fm()+"depends_on:\n- 3\n- base\n"))
	odd := s.Load(writeTask(t, s.Root, "todo", "odd", fm()+"depends_on:\n  a: 1\n"))
	writeTask(t, s.Root, "done", "base", fm())
	if !slices.Equal(one.DependsOn(), []string{"base"}) || !slices.Equal(nums.DependsOn(), []string{"3", "base"}) ||
		len(odd.DependsOn()) != 0 {
		t.Fatal(one.DependsOn(), nums.DependsOn(), odd.DependsOn())
	}
	if got := must(s.WaitingOn(one)); len(got) != 0 {
		t.Fatal(got)
	}
	if got := must(s.WaitingOn(nums)); !slices.Equal(got, []string{"3"}) {
		t.Fatal(got)
	}
	found := problems(t, s, writeTask(t, s.Root, "todo", "s", fm("depends_on", "ghost")))
	if !slices.Contains(found, Problem{"warning", "depends_on: no task named ghost"}) {
		t.Fatal(found)
	}
}

func TestDependentsCountUnreadableDependsOnAndTaskMd(t *testing.T) {
	s := newStore(t)
	writeTask(t, s.Root, "done", "base", fm())
	writeTask(t, s.Root, "done", "old", fm("depends_on", "base"))
	if got := must(s.Dependents("base")); len(got) != 0 {
		t.Fatal(got)
	}
	writeTask(t, s.Root, "todo", "as-str", fm("depends_on", "base"))
	writeTask(t, s.Root, "todo", "as-dict", fm()+"depends_on:\n  a: 1\n")
	mkdir(t, filepath.Join(s.Root, "broken"))
	writeFile(t, filepath.Join(s.Root, "broken", "TASK.md"), "---\ntype: [x\n---\n")
	writeTask(t, s.Root, "todo", "other", fm("depends_on", "elsewhere"))
	if got := must(s.Dependents("base")); !slices.Equal(got, []string{"as-dict", "as-str", "broken"}) {
		t.Fatal(got)
	}
}

func TestFindMatchesOnlyFolderNamesOnDisk(t *testing.T) {
	for _, name := range []string{"", ".", "..", "FIX", "Fix-auth", "../todo/fix-auth", "todo/fix-auth"} {
		t.Run(fmt.Sprintf("%q", name), func(t *testing.T) {
			s := newStore(t)
			writeTask(t, s.Root, "todo", "fix-auth", fm())
			if _, err := s.Find(name); code(err) != "E001" {
				t.Fatal(err)
			}
		})
	}
}

func TestFindGivesTheOnDiskName(t *testing.T) {
	s := newStore(t)
	writeTask(t, s.Root, "todo", "fix-auth", fm())
	writeTask(t, s.Root, "done", "fix", fm())
	if got := must(s.Find("fix")).Path; got != filepath.Join(s.Root, "fix") {
		t.Fatal(got)
	}
	task := must(s.Find("fix-"))
	if task.Name != "fix-auth" || task.Path != filepath.Join(s.Root, "fix-auth") {
		t.Fatal(task.Name, task.Path)
	}
}

func TestRemoveRefusesSymlinksAndMismatchedPaths(t *testing.T) {
	s := newStore(t)
	outside := filepath.Join(t.TempDir(), "precious")
	mkdir(t, outside)
	writeFile(t, filepath.Join(outside, "TASK.md"), "---\ntype: other\n---\n")
	link := filepath.Join(s.Root, "linked")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(s.Load(link)); code(err) != "E001" || !exists(filepath.Join(outside, "TASK.md")) {
		t.Fatal(err)
	}
	task := must(s.Create("real", todoMeta("type", "other"), ""))
	elsewhere := filepath.Join(t.TempDir(), "real")
	mkdir(t, elsewhere)
	moved := *task
	moved.Path = elsewhere
	if err := s.Remove(&moved); code(err) != "E001" || !exists(elsewhere) || !exists(task.Path) {
		t.Fatal(err)
	}
}

func TestRemoveRefusesANameThatLeavesItsStatusFolder(t *testing.T) {
	s := newStore(t)
	task := must(s.Create("real", todoMeta("type", "other"), ""))
	for _, name := range []string{"", ".", "..", "../todo/real", "real/"} {
		bad := *task
		bad.Name = name
		if err := s.Remove(&bad); code(err) != "E001" || !exists(task.Path) {
			t.Fatal(name, err)
		}
	}
	whole := *task
	whole.Name, whole.Path = "", s.Root
	if err := s.Remove(&whole); code(err) != "E001" || !exists(task.Path) {
		t.Fatal(err)
	}
}

func TestCreateLeavesNothingWhenItFails(t *testing.T) {
	s := newStore(t)
	writeAtomic = func(string, []byte) error { return syscall.ENOSPC }
	t.Cleanup(func() { writeAtomic = frontmatter.WriteAtomic })
	if _, err := s.Create("y", todoMeta("type", "other"), ""); !errors.Is(err, syscall.ENOSPC) {
		t.Fatal(err)
	}
	if got := dirNames(t, s.Root); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestCreateBuildsUnderADotNameAndRenames(t *testing.T) {
	s := newStore(t)
	type call struct{ src, dst string }
	var seen []call
	rename = func(src, dst string) error {
		seen = append(seen, call{filepath.Base(src), dst})
		return os.Rename(src, dst)
	}
	t.Cleanup(func() { rename = os.Rename })
	must(s.Create("fix-auth", todoMeta("type", "other"), ""))
	if len(seen) != 1 || !strings.HasPrefix(seen[0].src, ".fix-auth.") || !strings.HasSuffix(seen[0].src, ".new") ||
		seen[0].dst != filepath.Join(s.Root, "fix-auth") {
		t.Fatal(seen)
	}
}

func TestSaveStateRefusesAnUnreadableSidecar(t *testing.T) {
	s := newStore(t)
	task := must(s.Create("fix-auth", todoMeta("type", "coding"), ""))
	sidecar := filepath.Join(task.Path, Sidecar)
	writeFile(t, sidecar, "{not json")
	loaded := s.Load(task.Path)
	loaded.State = model.TaskState{On: "fake:a"}
	err := s.SaveState(loaded)
	if code(err) != "E011" || !strings.Contains(message(err), ".barn.json is unreadable; fix or remove it") {
		t.Fatal(err)
	}
	if got := readFile(t, sidecar); got != "{not json" {
		t.Fatal(got)
	}
	if err := os.Remove(sidecar); err != nil {
		t.Fatal(err)
	}
	fresh := s.Load(task.Path)
	fresh.State = model.TaskState{On: "fake:a"}
	if err := s.SaveState(fresh); err != nil {
		t.Fatal(err)
	}
	if got := s.Load(task.Path).State.On; got != "fake:a" {
		t.Fatal(got)
	}
}

func TestSetStatusTurnsOsErrorsIntoBarnErrors(t *testing.T) {
	s := newStore(t)
	task := must(s.Create("fix-auth", todoMeta("type", "coding"), ""))
	if err := os.RemoveAll(task.Path); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetStatus(task, model.Done); code(err) != "E001" {
		t.Fatal(err)
	}

	task = must(s.Create("full", todoMeta("type", "coding"), ""))
	writeAtomic = func(string, []byte) error { return syscall.ENOSPC }
	t.Cleanup(func() { writeAtomic = frontmatter.WriteAtomic })
	if _, err := s.SetStatus(task, model.Done); err == nil || s.Load(task.Path).Status != model.Todo {
		t.Fatal(err)
	}
}

// Regression cases

func TestCheckWritable(t *testing.T) {
	testutil.Isolated(t)
	s := NewTaskStore(filepath.Join(t.TempDir(), "Tasks"))
	task := must(s.Create("a", todoMeta("type", "coding"), ""))
	if err := s.CheckWritable(task); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(task.Path, Sidecar), "{x")
	bad := s.Load(task.Path)
	err := s.CheckWritable(bad)
	if code(err) != "E011" || !strings.Contains(message(err), ".barn.json is unreadable; fix or remove it") {
		t.Fatal(err)
	}
}

func TestBomIsIgnored(t *testing.T) {
	s := newStore(t)
	path := filepath.Join(s.Root, "a")
	mkdir(t, filepath.Join(path, "refs"))
	writeFile(t, filepath.Join(path, "TASK.md"), "\ufeff---\ntype: coding\ncreated: 2026-12-01\npriority: high\n---\n# a\n")
	task := must(s.Find("a"))
	if task.Priority() != "high" || task.Body != "# a\n" {
		t.Fatal(task.Priority(), task.Body)
	}
	if got := problems(t, s, path); len(got) != 0 {
		t.Fatal(got)
	}
}

var badValues = []string{
	"due: next week\n",
	"created: \"2026-12-01\"\n",
	"priority: [high]\n",
	"folder: 123\n",
	"folder: ''\n",
}

func TestBadValuesListShowStartFinishRm(t *testing.T) {
	for _, line := range badValues {
		t.Run(line, func(t *testing.T) {
			s := newStore(t)
			path := filepath.Join(s.Root, "a")
			mkdir(t, filepath.Join(path, "refs"))
			writeFile(t, filepath.Join(path, "TASK.md"), "---\ntype: coding\n"+line+"---\n# a\n")
			if got := names(must(s.List(nil))); !slices.Equal(got, []string{"a"}) {
				t.Fatal(got)
			}
			task := must(s.Find("a"))
			task.ToJSON()
			found := problems(t, s, path)
			hasError := slices.ContainsFunc(found, func(p Problem) bool { return p.Level == "error" })
			if !hasError && !strings.HasPrefix(line, "folder") {
				t.Fatal(found)
			}
			moved := must(s.SetStatus(task, model.InProgress))
			if err := s.SaveState(moved); err != nil {
				t.Fatal(err)
			}
			done := must(s.SetStatus(moved, model.Done))
			if err := s.Remove(done); err != nil || exists(done.Path) {
				t.Fatal(err)
			}
		})
	}
}

func TestBadValuesAsPlainText(t *testing.T) {
	s := newStore(t)
	path := writeTask(t, s.Root, "todo", "a", "type: coding\ndue: next week\ncreated: soon\npriority: [high]\n")
	writeTask(t, s.Root, "todo", "b", "type: coding\ndue: 2026-12-20\n")
	if got := names(must(s.List(nil))); !slices.Equal(got, []string{"b", "a"}) {
		t.Fatal(got)
	}
	want := []Problem{
		{"error", "priority ['high'] isn't one of low, medium, high"},
		{"error", "created 'soon' isn't a date (YYYY-MM-DD)"},
		{"error", "due 'next week' isn't a date (YYYY-MM-DD)"},
	}
	if got := problems(t, s, path); !slices.Equal(got, want) {
		t.Fatal(got)
	}
}

func TestValidateReportsAnUnreadableTaskMd(t *testing.T) {
	s := newStore(t)
	path := filepath.Join(s.Root, "a")
	mkdir(t, path)
	writeFile(t, filepath.Join(path, "TASK.md"), "---\ntype: coding\n---\n\xff\n")
	want := []Problem{{"error", "can't read TASK.md: 'utf-8' codec can't decode byte 0xff in position 21: invalid start byte"}}
	if got := problems(t, s, path); !slices.Equal(got, want) {
		t.Fatal(got)
	}
	mkdir(t, filepath.Join(s.Root, "d", "TASK.md"))
	want = []Problem{{"error", fmt.Sprintf("can't read TASK.md: [Errno 21] Is a directory: '%s'", filepath.Join(s.Root, "d", "TASK.md"))}}
	if got := problems(t, s, filepath.Join(s.Root, "d")); !slices.Equal(got, want) {
		t.Fatal(got)
	}
}

func TestLoadReplacesBadUTF8InTheBody(t *testing.T) {
	s := newStore(t)
	path := filepath.Join(s.Root, "a")
	mkdir(t, path)
	writeFile(t, filepath.Join(path, "TASK.md"), "---\ntype: coding\n---\nx\xffy\n")
	task := s.Load(path)
	if task.Body != "x\ufffdy\n" || task.Type() != "coding" {
		t.Fatal(task.Body)
	}
}

func TestFindReportsAnUnreadableStatusFolder(t *testing.T) {
	s := newStore(t)
	writeTask(t, s.Root, "done", "fix-auth", fm())
	if err := os.RemoveAll(s.Root); err != nil {
		t.Fatal(err)
	}
	writeFile(t, s.Root, "")
	if _, err := s.Find("fix"); err == nil || code(err) != "" {
		t.Fatal(err)
	}
}

func TestRemoveRefusesAnUnknownStatus(t *testing.T) {
	s := newStore(t)
	victim := filepath.Join(filepath.Dir(s.Root), "victim")
	mkdir(t, filepath.Join(victim, "precious"))
	if err := s.Remove(&model.Task{Name: "victim", Status: "..", Path: victim}); code(err) != "E001" {
		t.Fatalf("got %v, want E001", err)
	}
	if _, err := os.Stat(filepath.Join(victim, "precious")); err != nil {
		t.Fatal("a folder outside the tasks root was removed")
	}
}

func TestRemoveRefusesALoadedFolderOutsideTheStatuses(t *testing.T) {
	s := newStore(t)
	stuff := filepath.Join(s.Root, "notes", "stuff")
	mkdir(t, stuff)
	if err := s.Remove(s.Load(stuff)); code(err) != "E001" {
		t.Fatalf("got %v, want E001", err)
	}
	if _, err := os.Stat(stuff); err != nil {
		t.Fatal("notes/stuff was removed")
	}
}

func TestMoveRefusesAnUnknownStatus(t *testing.T) {
	s := newStore(t)
	a, err := s.Create("alpha", model.NewDict("type", "other"), "b\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetStatus(a, "../elsewhere"); err == nil {
		t.Fatal("moved a task out of the tasks tree")
	}
	if _, err := os.Stat(a.Path); err != nil {
		t.Fatal("the task left todo")
	}
}

func TestRemoveRefusesDotDotThroughASymlink(t *testing.T) {
	s := newStore(t)
	elsewhere := t.TempDir()
	deep := filepath.Join(elsewhere, "deep")
	mkdir(t, deep)
	mkdir(t, filepath.Join(elsewhere, "foo"))
	if err := os.Symlink(deep, filepath.Join(s.Root, "link")); err != nil {
		t.Fatal(err)
	}
	foo, err := s.Create("foo", model.NewDict("type", "other"), "b\n")
	if err != nil {
		t.Fatal(err)
	}
	crafted := &model.Task{Name: "foo", Status: model.Todo, Path: s.Root + "/link/../foo"}
	if err := s.Remove(crafted); code(err) != "E001" {
		t.Fatalf("got %v, want E001", err)
	}
	if !exists(foo.Path) || !exists(filepath.Join(elsewhere, "foo")) {
		t.Fatal("a folder was removed")
	}
}

func TestCreateRefusesTextThatIsntUTF8(t *testing.T) {
	s := newStore(t)
	if _, err := s.Create("bad-meta", model.NewDict("type", "other", "source", "a\xffb"), "body\n"); err == nil {
		t.Fatal("created a task from frontmatter that isn't UTF-8")
	}
	if _, err := s.Create("bad-body", model.NewDict("type", "other"), "body \xff end\n"); err == nil {
		t.Fatal("created a task from a body that isn't UTF-8")
	}
	for _, name := range []string{"bad-meta", "bad-body"} {
		if _, err := os.Stat(s.PathFor(name)); err == nil {
			t.Fatalf("%s was created", name)
		}
	}
}

// localZone makes time.Local a fixed +05:00 for the test.
func localZone(t *testing.T) *time.Location {
	t.Helper()
	old := time.Local
	time.Local = time.FixedZone("test", 5*3600)
	t.Cleanup(func() { time.Local = old })
	return time.Local
}

func TestNaiveSidecarTimesReadAsLocalTime(t *testing.T) {
	local := localZone(t)
	s := newStore(t)
	path := writeTask(t, s.Root, "in-progress", "fix-auth", fm())
	writeFile(t, filepath.Join(path, Sidecar), `{"started_at": "2026-12-18T20:55:00", "finished_at": "2026-12-18T21:00:00",`+
		` "sessions": [{"harness": "fake", "account": "a", "id": "s1", "started_at": "2026-12-18T20:55:00"},`+
		` {"harness": "fake", "account": "a", "id": "s2", "started_at": "2026-12-18T20:56:00+01:00"}]}`)
	state := s.Load(path).State
	want := time.Date(2026, 12, 18, 20, 55, 0, 0, local)
	if !state.StartedAt.Equal(want) || state.StartedAt.Location() != local || !state.FinishedAt.Equal(want.Add(5*time.Minute)) {
		t.Fatal(state.StartedAt, state.FinishedAt)
	}
	if got := state.Sessions[0].StartedAt; !got.Equal(want) || got.Location() != local {
		t.Fatal(got)
	}
	if got := model.IsoFormat(state.Sessions[1].StartedAt); got != "2026-12-18T20:56:00+01:00" {
		t.Fatal(got)
	}
}

// otherForm is name in the other Unicode normalization form, when the filesystem finds a folder by either.
func otherForm(t *testing.T, nfc, nfd string) {
	t.Helper()
	dir := t.TempDir()
	mkdir(t, filepath.Join(dir, nfd))
	if _, err := os.Lstat(filepath.Join(dir, nfc)); err != nil {
		t.Skip("this filesystem doesn't match names across normalization forms")
	}
}
func TestValidateErrorsOnAWrongTypedFolder(t *testing.T) {
	s := newStore(t)
	for _, value := range []string{"123", "[/tmp/x]", "{a: 1}", "true"} {
		path := writeTask(t, s.Root, "todo", "t", fm("folder", value))
		want := []Problem{{"error", "folder " + repr(s.Load(path).Meta.Get("folder")) + " isn't a path"}}
		if got := problems(t, s, path); !slices.Equal(got, want) {
			t.Fatal(value, got)
		}
	}
	for _, value := range []string{"/tmp/x", "~/x", "''", "null"} {
		path := writeTask(t, s.Root, "todo", "t", fm("folder", value))
		if got := problems(t, s, path); len(got) != 0 {
			t.Fatal(value, got)
		}
	}
}

func TestNewNamesAreAtMost64Characters(t *testing.T) {
	s := newStore(t)
	if _, err := s.Create(strings.Repeat("a", MaxName), todoMeta(), "# a\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(strings.Repeat("b", MaxName+1), todoMeta(), "# b\n"); code(err) != "E011" || !strings.Contains(message(err), "a task name is at most 64 characters") {
		t.Fatal(err)
	}
	if _, err := s.MakeFolder(strings.Repeat("c", MaxName+1)); code(err) != "E011" {
		t.Fatal(err)
	}
}

func TestALongNameFromBeforeTheCapStillMovesAndDeletes(t *testing.T) {
	s := newStore(t)
	name := strings.Repeat("d", MaxName+30)
	writeTask(t, s.Root, "todo", name, "type: coding\n")
	task := must(s.Find(name))
	for _, to := range []model.Status{model.InProgress, model.Done, model.InProgress, model.Todo} {
		var err error
		if task, err = s.SetStatus(task, to); err != nil {
			t.Fatal(to, err)
		}
	}
	if err := s.Remove(task); err != nil {
		t.Fatal(err)
	}
}

func oldLayout(t *testing.T, root string) {
	t.Helper()
	for _, f := range []struct{ status, name string }{{"todo", "a"}, {"in-progress", "b"}, {"done", "c"}} {
		mkdir(t, filepath.Join(root, f.status, f.name))
		writeFile(t, filepath.Join(root, f.status, f.name, "TASK.md"), "---\ntype: other\n---\n")
	}
	writeFile(t, filepath.Join(root, "in-progress", "b", Sidecar), `{"schema_version": 1, "on": "fake:a"}`)
}

func TestMigrateMovesEachTaskUpAndKeepsItsStatus(t *testing.T) {
	s := newStore(t)
	oldLayout(t, s.Root)
	if moved := must(s.Migrate()); moved != 3 {
		t.Fatal(moved)
	}
	if got := dirNames(t, s.Root); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Fatal(got)
	}
	for name, want := range map[string]model.Status{"a": model.Todo, "b": model.InProgress, "c": model.Done} {
		if got := must(s.Find(name)); got.Status != want {
			t.Fatal(name, got.Status)
		}
	}
	if got := s.Load(filepath.Join(s.Root, "b")).State.On; got != "fake:a" {
		t.Fatal(got)
	}
	if moved := must(s.Migrate()); moved != 0 {
		t.Fatal("a second run moved", moved)
	}
}

func TestMigrateMovesNothingWhenANameClashes(t *testing.T) {
	s := newStore(t)
	oldLayout(t, s.Root)
	mkdir(t, filepath.Join(s.Root, "done", "a"))
	writeFile(t, filepath.Join(s.Root, "done", "a", "TASK.md"), "---\ntype: other\n---\n")
	moved, err := s.Migrate()
	if code(err) != "E017" || moved != 0 || !strings.Contains(message(err), "a is in both todo/ and done/") {
		t.Fatal(moved, err)
	}
	if got := dirNames(t, s.Root); !slices.Equal(got, []string{"done", "in-progress", "todo"}) {
		t.Fatal(got)
	}
}

func TestMigrateLeavesFoldersThatArentTasks(t *testing.T) {
	s := newStore(t)
	oldLayout(t, s.Root)
	mkdir(t, filepath.Join(s.Root, "todo", "notes"))
	writeFile(t, filepath.Join(s.Root, "todo", "notes", "readme.txt"), "mine")
	must(s.Migrate())
	if !isDirPath(filepath.Join(s.Root, "todo", "notes")) || exists(filepath.Join(s.Root, "notes")) {
		t.Fatal(dirNames(t, s.Root))
	}
}

func TestMigrateLeavesATaskNamedLikeAStatus(t *testing.T) {
	s := newStore(t)
	writeTask(t, s.Root, "in-progress", "done", fm())
	mkdir(t, filepath.Join(s.Root, "done", "sub"))
	writeFile(t, filepath.Join(s.Root, "done", "sub", "TASK.md"), "---\ntype: other\n---\n")
	if moved := must(s.Migrate()); moved != 0 || !exists(filepath.Join(s.Root, "done", "sub", "TASK.md")) {
		t.Fatal(moved)
	}
}

func TestMigrateCutShortPicksUpWhereItStopped(t *testing.T) {
	s := newStore(t)
	oldLayout(t, s.Root)
	calls := 0
	rename = func(src, dst string) error {
		if calls++; calls == 2 {
			return syscall.EIO
		}
		return os.Rename(src, dst)
	}
	t.Cleanup(func() { rename = os.Rename })
	if moved, err := s.Migrate(); err == nil || moved != 1 {
		t.Fatal(moved, err)
	}
	rename = os.Rename
	if moved := must(s.Migrate()); moved != 2 {
		t.Fatal(moved)
	}
	for name, want := range map[string]model.Status{"a": model.Todo, "b": model.InProgress, "c": model.Done} {
		if got := must(s.Find(name)); got.Status != want {
			t.Fatal(name, got.Status)
		}
	}
}

func TestFoldersOutsideBarnAreLeftAlone(t *testing.T) {
	s := newStore(t)
	mkdir(t, filepath.Join(s.Root, "archive"))
	writeFile(t, filepath.Join(s.Root, "archive", "notes.txt"), "keep me")
	if got := must(s.Folders(nil)); len(got) != 0 {
		t.Fatal(got)
	}
	if _, err := s.FindExact("archive"); code(err) != "E001" {
		t.Fatal(err)
	}
	crafted := &model.Task{Name: "archive", Status: model.Todo, Path: filepath.Join(s.Root, "archive")}
	if err := s.Remove(crafted); code(err) != "E001" || !exists(filepath.Join(s.Root, "archive", "notes.txt")) {
		t.Fatal(err)
	}
}

func TestMakeFolderMakesAnEmptyFolderThatCounts(t *testing.T) {
	s := newStore(t)
	path := must(s.MakeFolder("half"))
	if got := dirNames(t, path); len(got) != 0 {
		t.Fatal(got)
	}
	if got := must(s.FindExact("half")); got.Path != path || got.Status != model.Todo {
		t.Fatal(got)
	}
	writeFile(t, filepath.Join(path, "partial.txt"), "x")
	if _, err := s.FindExact("half"); code(err) != "E001" {
		t.Fatal(err)
	}
	s.KeepFailedIntake(path)
	if got := must(s.FindExact("half")); got.Path != path {
		t.Fatal(got)
	}
}

func TestNewNamesCantBeAStatus(t *testing.T) {
	s := newStore(t)
	for _, name := range []string{"todo", "in-progress", "done"} {
		if _, err := s.Create(name, todoMeta(), ""); code(err) != "E011" || !strings.Contains(message(err), "can't be todo, in-progress or done") {
			t.Fatal(name, err)
		}
		if _, err := s.MakeFolder(name); code(err) != "E011" {
			t.Fatal(name, err)
		}
	}
}

func TestMigrateRemovesEmptyStatusFolders(t *testing.T) {
	s := newStore(t)
	for _, status := range []string{"todo", "in-progress", "done"} {
		mkdir(t, filepath.Join(s.Root, status))
	}
	if moved := must(s.Migrate()); moved != 0 {
		t.Fatal(moved)
	}
	if got := dirNames(t, s.Root); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestMigrateLeavesTasksNamedLikeAStatus(t *testing.T) {
	s := newStore(t)
	mkdir(t, filepath.Join(s.Root, "todo", "a"))
	writeFile(t, filepath.Join(s.Root, "todo", "a", "TASK.md"), "---\ntype: other\n---\n")
	elsewhere := filepath.Join(t.TempDir(), "done")
	mkdir(t, elsewhere)
	writeFile(t, filepath.Join(elsewhere, "TASK.md"), "---\ntype: other\n---\n")
	if err := os.Symlink(elsewhere, filepath.Join(s.Root, "done")); err != nil {
		t.Fatal(err)
	}
	writeTask(t, s.Root, "todo", "in-progress", fm())
	if moved := must(s.Migrate()); moved != 1 {
		t.Fatal(moved)
	}
	if got := dirNames(t, s.Root); !slices.Equal(got, []string{"a", "done", "in-progress"}) {
		t.Fatal(got)
	}
	if info, err := os.Lstat(filepath.Join(s.Root, "done")); err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Fatal("the linked task named done is gone")
	}
	if !exists(filepath.Join(s.Root, "in-progress", "TASK.md")) {
		t.Fatal("the task named in-progress is gone")
	}
}

func TestMigrateMovesTheRecordedFolderToo(t *testing.T) {
	s := newStore(t)
	old := filepath.Join(s.Root, "in-progress", "b")
	mkdir(t, filepath.Join(old, "sub"))
	writeFile(t, filepath.Join(old, "TASK.md"), "---\ntype: other\n---\n")
	writeFile(t, filepath.Join(old, Sidecar), `{"schema_version": 1, "folder": "`+filepath.Join(old, "sub")+`"}`)
	must(s.Migrate())
	if got := s.Load(filepath.Join(s.Root, "b")).State.Folder; got != filepath.Join(s.Root, "b", "sub") {
		t.Fatal(got)
	}
}

func TestMigrateRefusesNamesThatDifferOnlyInCase(t *testing.T) {
	s := newStore(t)
	for _, p := range []string{"todo/foo", "done/Foo"} {
		mkdir(t, filepath.Join(s.Root, p))
		writeFile(t, filepath.Join(s.Root, p, "TASK.md"), "---\ntype: other\n---\n")
	}
	moved, err := s.Migrate()
	if code(err) != "E017" || moved != 0 || !strings.Contains(message(err), "foo in todo/ and Foo in done/ differ only in case") {
		t.Fatal(moved, err)
	}
	if got := dirNames(t, s.Root); !slices.Equal(got, []string{"done", "todo"}) {
		t.Fatal(got)
	}
}

func TestConcurrentMigrationsMoveEachTaskOnce(t *testing.T) {
	s := newStore(t)
	oldLayout(t, s.Root)
	var wg sync.WaitGroup
	moved := make(chan int, 4)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n, err := NewTaskStore(s.Root).Migrate()
			if err != nil {
				t.Error(err)
			}
			moved <- n
		}()
	}
	wg.Wait()
	close(moved)
	total := 0
	for n := range moved {
		total += n
	}
	if total != 3 {
		t.Fatal(total)
	}
	if got := dirNames(t, s.Root); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Fatal(got)
	}
}
