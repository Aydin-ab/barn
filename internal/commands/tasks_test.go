package commands_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/commands"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
	"github.com/Aydin-ab/barn/internal/testutil"
)

// tasksBarn is the barn fixture: a Barn on tmp/Tasks and tmp/state that every command uses. extra is
// appended to its config.
func tasksBarn(t *testing.T, runner run.Runner, extra string) *app.Barn {
	t.Helper()
	testutil.Isolated(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	write(t, path, `tasks_dir = "`+filepath.Join(dir, "Tasks")+`"`+"\n"+`state_dir = "`+filepath.Join(dir, "state")+`"`+"\n"+extra)
	cfg, err := config.LoadConfig(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if runner == nil {
		runner = run.SubprocessRunner{}
	}
	b := app.FromConfig(cfg, runner)
	commands.SetLoad(t, b)
	return b
}

func emitted(t *testing.T, b *app.Barn) []model.Event {
	t.Helper()
	events, err := b.Log.Read(nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	return events
}

func kinds(events []model.Event) []string {
	out := []string{}
	for _, e := range events {
		out = append(out, e.Kind)
	}
	return out
}

func TestNewDefaultIntake(t *testing.T) {
	b := tasksBarn(t, nil, "")
	code, out, _ := barn(t, "new", "fix-auth", "Fix the login", "--type", "coding", "--due", "2027-01-05")
	if code != 0 || out != "Created fix-auth.\n" {
		t.Fatalf("got %d %q", code, out)
	}
	text, _ := os.ReadFile(filepath.Join(b.Store.Root, "fix-auth", "TASK.md"))
	want := "---\ntype: coding\ncreated: 2026-12-18\npriority: medium\nsource: typed by user\ndue: 2027-01-05\n---\n" +
		"# fix-auth\n\nFix the login\n"
	if string(text) != want {
		t.Errorf("TASK.md: %q", text)
	}
	if isDir(filepath.Join(b.Store.Root, "fix-auth", "refs")) {
		t.Error("refs/ was made")
	}
	events := emitted(t, b)
	if len(events) != 1 || events[0].Kind != "task.created" || events[0].Task != "fix-auth" || events[0].Source != "barn" {
		t.Errorf("events: %+v", events)
	}
}

func TestNewTakesAnyType(t *testing.T) {
	b := tasksBarn(t, nil, "")
	if code, out, errOut := barn(t, "new", "tidy", "--type", "house chores"); code != 0 || out != "Created tidy.\n" {
		t.Fatalf("got %d %q %q", code, out, errOut)
	}
	text, _ := os.ReadFile(filepath.Join(b.Store.Root, "tidy", "TASK.md"))
	if !strings.HasPrefix(string(text), "---\ntype: house chores\ncreated: 2026-12-18\n") {
		t.Errorf("TASK.md: %q", text)
	}
}

func TestNewSaysWhenItAddsASuffix(t *testing.T) {
	tasksBarn(t, nil, "")
	for _, want := range []string{
		"Created write-the-notes.\n",
		"Created write-the-notes-2 (write-the-notes is taken).\n",
		"Created write-the-notes-3 (write-the-notes is taken).\n",
	} {
		if code, out, errOut := barn(t, "new", "write the notes"); code != 0 || out != want {
			t.Errorf("got %d %q %q, want %q", code, out, errOut, want)
		}
	}
}

func TestNewJSONWithLink(t *testing.T) {
	b := tasksBarn(t, nil, "")
	code, data := runJSON(t, "new", "read-paper", "--from", "https://example.com/p", "--priority", "high")
	task := data.Get("task").(*model.Dict)
	if code != 0 || task.Get("name") != "read-paper" || task.Get("status") != "todo" || task.Get("priority") != "high" {
		t.Errorf("got %d %s", code, model.Dumps(task))
	}
	if task.Get("type") != "other" || task.Get("created") != "2026-12-18" || !task.Has("due") || task.Get("due") != nil {
		t.Errorf("got %s", model.Dumps(task))
	}
	found, err := b.Store.Find("read-paper")
	if err != nil || found.Source() != "https://example.com/p" {
		t.Errorf("source: %v %v", found.Source(), err)
	}
}

func TestNewRefusals(t *testing.T) {
	b := tasksBarn(t, nil, "")
	if code, _, _ := barn(t, "new", "Bad_Name"); code != 1 {
		t.Errorf("Bad_Name: %d", code)
	}
	code, _, errOut := barn(t, "new", "x", "--due", "tomorrow")
	if code != 1 || !strings.HasPrefix(errOut, "barn: E011") {
		t.Errorf("due: %d %q", code, errOut)
	}
	barn(t, "new", "x")
	code, _, errOut = barn(t, "new", "x")
	if code != 1 || !strings.HasPrefix(errOut, "barn: E003") {
		t.Errorf("again: %d %q", code, errOut)
	}
	if n := len(emitted(t, b)); n != 1 {
		t.Errorf("%d events", n)
	}
}

func TestNewWithAnIntakeHandler(t *testing.T) {
	runner := &run.ScriptedRunner{Script: map[string][]run.Completed{"sh": {{}}}}
	b := tasksBarn(t, runner, "[steps]\nintake = { shell = \"make-task\" }\n")
	code, data := runJSON(t, "new", "later", "Some idea")
	if code != 0 || !data.Has("task") || data.Get("task") != nil || data.Get("intake") != "running" {
		t.Fatalf("got %d %s", code, model.Dumps(data))
	}
	path := filepath.Join(b.Store.Root, "later")
	if len(runner.Calls) != 1 {
		t.Fatalf("calls: %+v", runner.Calls)
	}
	call := runner.Calls[0]
	event, err := model.LoadsDict(*call.Stdin)
	if err != nil {
		t.Fatal(err)
	}
	if *call.Env["BARN_STEP"] != "intake" || event.Get("kind") != "step.intake" || event.Get("task") != "later" {
		t.Errorf("event: %s", *call.Stdin)
	}
	if got := model.Dumps(event.Get("data")); got != model.Dumps(model.NewDict("text", "Some idea", "link", nil, "type", nil, "priority", nil, "due", nil, "path", path)) {
		t.Errorf("data: %s", got)
	}
	if !isDir(path) || isDir(filepath.Join(path, "refs")) || exists(filepath.Join(path, "TASK.md")) {
		t.Error("the folder isn't as intake left it")
	}
	if events := emitted(t, b); len(events) != 0 {
		t.Errorf("events: %v", kinds(events))
	}
}

func TestNewWithAnIntakeHandlerThatWritesTaskMD(t *testing.T) {
	script := filepath.Join(t.TempDir(), "intake.sh")
	write(t, script, "printf -- '---\\ntype: research\\ncreated: 2026-12-18\\n---\\nhi\\n' > \"$BARN_TASK_PATH/TASK.md\"\n")
	b := tasksBarn(t, nil, "[steps]\nintake = { shell = \"sh "+script+"\" }\n")
	code, data := runJSON(t, "new", "written")
	if code != 0 || dig(data, "task", "type") != "research" {
		t.Fatalf("got %d %s", code, model.Dumps(data))
	}
	events := emitted(t, b)
	if len(events) != 1 || events[0].Kind != "task.created" || events[0].Task != "written" {
		t.Errorf("events: %v", kinds(events))
	}
}

func TestNewWarnsOfALikelyTypoAsAWarning(t *testing.T) {
	script := filepath.Join(t.TempDir(), "intake.sh")
	write(t, script, "printf -- '---\\ntype: research\\ncreated: 2026-12-18\\nprioirty: x\\n---\\nhi\\n' > \"$BARN_TASK_PATH/TASK.md\"\n")
	tasksBarn(t, nil, "[steps]\nintake = { shell = \"sh "+script+"\" }\n")
	code, out, errOut := barn(t, "new", "written")
	if code != 0 || out != "Created written.\n" || errOut != "barn: warning: written: unknown key prioirty (did you mean priority?)\n" {
		t.Errorf("got %d %q %q", code, out, errOut)
	}
}

func TestAFolderWithNoTaskFileIsNotATaskYet(t *testing.T) {
	b := populated(t)
	if _, err := b.Store.MakeFolder("half"); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{{"start", "half", "--no-open"}, {"show", "half"}, {"cd", "half"}} {
		if code, _, errOut := barn(t, argv...); code != 1 || !strings.Contains(errOut, "E001") {
			t.Errorf("%v: %d %q", argv, code, errOut)
		}
	}
	if code, out, _ := barn(t, "validate", "half"); code != 1 || !strings.Contains(out, "half: error: no TASK.md") {
		t.Errorf("validate: %d %q", code, out)
	}
	if code, _, errOut := barn(t, "rm", "half", "--json"); code != 0 {
		t.Errorf("rm: %d %q", code, errOut)
	}
}

func TestAnIntakeFolderIsNeverAPrefixOfAnotherTask(t *testing.T) {
	b := populated(t)
	if _, err := b.Store.MakeFolder("foo"); err != nil {
		t.Fatal(err)
	}
	now := clock.Now()
	task, err := b.Store.Create("foo-bar", model.NewDict("type", "coding", "created", model.Date{Year: now.Year(), Month: now.Month(), Day: now.Day()}), "# foo-bar\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Store.SetStatus(task, model.InProgress); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{{"finish", "foo"}, {"reset", "foo"}, {"show", "foo"}} {
		if code, _, errOut := barn(t, argv...); code != 1 || !strings.Contains(errOut, "E001") {
			t.Errorf("%v: %d %q", argv, code, errOut)
		}
	}
	if _, err := os.Stat(filepath.Join(b.Store.Root, "foo-bar", "TASK.md")); err != nil {
		t.Fatalf("foo-bar moved: %v", err)
	}
}

func populated(t *testing.T) *app.Barn {
	t.Helper()
	b := tasksBarn(t, nil, "")
	s := b.Store
	now := clock.Now()
	today := model.Date{Year: now.Year(), Month: now.Month(), Day: now.Day()}
	must := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.Create("base", model.NewDict("type", "coding", "created", today), "# base\n"))
	must(s.Create("api", model.NewDict("type", "coding", "created", today, "priority", "high"), ""))
	must(s.Create("ui", model.NewDict("type", "coding", "created", today, "due", today, "depends_on", []any{"api", "base"}), ""))
	base, _ := s.Find("base")
	must(s.SetStatus(base, model.Done))
	api, _ := s.Find("api")
	must(s.SetStatus(api, model.InProgress))
	return b
}

func TestListText(t *testing.T) {
	populated(t)
	code, out, _ := barn(t, "list")
	want := []string{
		"Task  Status       Priority  Due         Waiting on",
		"api   in progress  high",
		"ui    to do        medium    2026-12-18  api",
	}
	if code != 0 || !reflect.DeepEqual(lines(out), want) {
		t.Errorf("got %d %q", code, out)
	}
}

func TestListMarksADependencyWithNoTask(t *testing.T) {
	b := populated(t)
	writeTaskMD(t, b, "todo", "ui", "---\ntype: coding\ndepends_on:\n- api\n- gone\n- base\n---\n# ui\n")
	code, out, _ := barn(t, "list")
	if code != 0 || !strings.Contains(out, "  api, gone (missing)\n") {
		t.Errorf("got %d %q", code, out)
	}
	_, data := runJSON(t, "list")
	if got := model.Dumps(dig(data, "tasks", 1, "missing")); got != `["gone"]` {
		t.Errorf("ui: %s", got)
	}
	if got := model.Dumps(dig(data, "tasks", 0, "missing")); got != `[]` {
		t.Errorf("api: %s", got)
	}
	if code, out, _ := barn(t, "status"); code != 0 || !strings.Contains(out, "api, gone (missing)") {
		t.Errorf("status: %d %q", code, out)
	}
	if _, data := runJSON(t, "status"); model.Dumps(dig(data, "todo", 0, "missing")) != `["gone"]` {
		t.Errorf("status: %s", model.Dumps(data.Get("todo")))
	}
}

func names(tasks any) []string {
	out := []string{}
	for _, task := range tasks.([]any) {
		out = append(out, task.(*model.Dict).Get("name").(string))
	}
	return out
}

func TestListJSONAllAndStatus(t *testing.T) {
	populated(t)
	_, data := runJSON(t, "ls", "--all")
	if got := names(data.Get("tasks")); !reflect.DeepEqual(got, []string{"api", "ui", "base"}) {
		t.Errorf("all: %v", got)
	}
	ui := dig(data, "tasks", 1).(*model.Dict)
	if model.Dumps(ui.Get("waiting_on")) != `["api"]` || model.Dumps(ui.Get("depends_on")) != `["api", "base"]` {
		t.Errorf("ui: %s", model.Dumps(ui))
	}
	_, data = runJSON(t, "list", "--status", "done")
	if got := names(data.Get("tasks")); !reflect.DeepEqual(got, []string{"base"}) {
		t.Errorf("done: %v", got)
	}
}

func TestListEmpty(t *testing.T) {
	tasksBarn(t, nil, "")
	if code, out, errOut := barn(t, "list"); code != 0 || out != "No tasks.\n" || errOut != "" {
		t.Errorf("got %d %q %q", code, out, errOut)
	}
	if _, data := runJSON(t, "list"); model.Dumps(data.Get("tasks")) != "[]" {
		t.Errorf("got %s", model.Dumps(data))
	}
}

func saveState(t *testing.T, b *app.Barn, name string, state model.TaskState) {
	t.Helper()
	task, err := b.Store.Find(name)
	if err != nil {
		t.Fatal(err)
	}
	task.State = state
	if err := b.Store.SaveState(task); err != nil {
		t.Fatal(err)
	}
}

func TestShow(t *testing.T) {
	b := populated(t)
	folder := t.TempDir()
	ref := model.SessionRef{Harness: "fake", Account: "a", ID: "s1", Extra: model.NewDict(), StartedAt: clock.Now().Add(-2*time.Hour - 5*time.Minute)}
	saveState(t, b, "api", model.TaskState{On: "fake:a", Folder: folder, StartedAt: ref.StartedAt, Sessions: []model.SessionRef{ref}})
	code, out, _ := barn(t, "show", "ap")
	got := lines(out)
	want := []string{
		"Task      api",
		"Status    in progress",
		"Account   fake:a",
		"Folder    " + folder,
		"Since     2h 05m",
		"Sessions  2026-12-18 20:55  fake:a  s1",
		"",
		"---",
	}
	if code != 0 || len(got) < 8 || !reflect.DeepEqual(got[:8], want) {
		t.Errorf("got %d %q", code, out)
	}
	_, data := runJSON(t, "show", "ui")
	if dig(data, "meta", "created") != "2026-12-18" || model.Dumps(dig(data, "meta", "depends_on")) != `["api", "base"]` {
		t.Errorf("meta: %s", model.Dumps(data.Get("meta")))
	}
	if dig(data, "task", "name") != "ui" || data.Get("body") != "" || model.Dumps(data.Get("sessions")) != "[]" {
		t.Errorf("ui: %s", model.Dumps(data))
	}
	_, data = runJSON(t, "show", "api")
	if dig(data, "sessions", 0, "id") != "s1" {
		t.Errorf("api: %s", model.Dumps(data))
	}
}

func TestShowListsEverySession(t *testing.T) {
	b := populated(t)
	old := model.SessionRef{Harness: "fake", Account: "long", ID: "4f1c2a9e-0000-4000-8000-000000000000", Extra: model.NewDict(), StartedAt: clock.Now().Add(-3 * time.Hour), Ended: "switched"}
	cur := model.SessionRef{Harness: "fake", Account: "b", ID: "s2", Extra: model.NewDict(), StartedAt: clock.Now().Add(-30 * time.Minute)}
	saveState(t, b, "api", model.TaskState{On: "fake:b", StartedAt: old.StartedAt, Sessions: []model.SessionRef{old, cur}})
	_, out, _ := barn(t, "show", "api")
	got := lines(out)
	for i, line := range got {
		if strings.HasPrefix(line, "Sessions") {
			want := []string{"Sessions  2026-12-18 20:00  fake:long  4f1c2a…  switched", "          2026-12-18 22:30  fake:b     s2"}
			if !reflect.DeepEqual(got[i:i+2], want) {
				t.Errorf("got %q", got[i:i+2])
			}
			return
		}
	}
	t.Errorf("no sessions: %q", out)
}

func TestShowNotStarted(t *testing.T) {
	b := populated(t)
	_, out, _ := barn(t, "show", "ui")
	ui, _ := b.Store.Find("ui")
	want := []string{"Task      ui", "Status    to do", "Account", "Folder    " + ui.Path, ""}
	if got := lines(out); len(got) < 5 || !reflect.DeepEqual(got[:5], want) {
		t.Errorf("got %q", out)
	}
}

func TestShowShortensTheFolderWithTilde(t *testing.T) {
	b := populated(t)
	folder := filepath.Join(os.Getenv("HOME"), "Coding", "app")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	saveState(t, b, "api", model.TaskState{On: "fake:a", Folder: folder})
	_, out, _ := barn(t, "show", "api")
	if got := lines(out); len(got) < 4 || got[3] != "Folder    ~/Coding/app" {
		t.Errorf("got %q", out)
	}
}

func TestShowWithoutAStartTimeHasNoDash(t *testing.T) {
	b := populated(t)
	ref := model.SessionRef{Harness: "fake", Account: "a", ID: "s1", Extra: model.NewDict()}
	saveState(t, b, "api", model.TaskState{On: "fake:a", Sessions: []model.SessionRef{ref}})
	_, out, _ := barn(t, "show", "api")
	if !strings.Contains(out, "\nSessions  unknown  fake:a  s1\n") || strings.Contains(out, " -\n") {
		t.Errorf("got %q", out)
	}
}

func TestFindErrors(t *testing.T) {
	b := populated(t)
	if _, err := b.Store.Create("uiux", model.NewDict("type", "other"), ""); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := barn(t, "cd", "nothing")
	if code != 1 || !strings.HasPrefix(errOut, "barn: E001") {
		t.Errorf("nothing: %d %q", code, errOut)
	}
	if code, _, errOut = barn(t, "show", "b"); code != 0 {
		t.Errorf("b: %d %q", code, errOut)
	}
	if _, err := b.Store.Create("bonus", model.NewDict("type", "other"), ""); err != nil {
		t.Fatal(err)
	}
	code, _, errOut = barn(t, "show", "b")
	if code != 1 || !strings.Contains(errOut, "E002") || !strings.Contains(errOut, "base, bonus") {
		t.Errorf("b again: %d %q", code, errOut)
	}
}

func TestCd(t *testing.T) {
	b := populated(t)
	path := filepath.Join(b.Store.Root, "base")
	if _, out, _ := barn(t, "cd", "base"); out != path+"\n" {
		t.Errorf("got %q", out)
	}
	if _, data := runJSON(t, "cd", "base"); data.Get("path") != path {
		t.Errorf("got %s", model.Dumps(data))
	}
}

func TestValidate(t *testing.T) {
	b := populated(t)
	if code, out, errOut := barn(t, "validate"); code != 0 || out != "All tasks in to do and in progress are valid.\n" || errOut != "" {
		t.Errorf("got %d %q %q", code, out, errOut)
	}
	if code, out, errOut := barn(t, "validate", "ap"); code != 0 || out != "api is valid.\n" || errOut != "" {
		t.Errorf("one task: got %d %q %q", code, out, errOut)
	}
	root := b.Store.Root
	if _, err := b.Store.MakeFolder("empty"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "ui", "TASK.md"), "---\ntype: coding\ncreated: 2026-12-18\nprioirty: x\n---\n")
	code, out, _ := barn(t, "validate")
	if code != 1 || !reflect.DeepEqual(lines(out), []string{"empty: error: no TASK.md", "ui: warning: unknown key prioirty (did you mean priority?)"}) {
		t.Errorf("got %d %q", code, out)
	}
	code, data := runJSON(t, "validate", "ui")
	want := `[{"task": "ui", "problems": [{"level": "warning", "message": "unknown key prioirty (did you mean priority?)"}]}]`
	if code != 0 || model.Dumps(data.Get("results")) != want {
		t.Errorf("got %d %s", code, model.Dumps(data))
	}
}

// validate checks to do and in progress as list does; --status picks one folder and --all every one, and a
// task's name is found in any.
func TestValidateScopes(t *testing.T) {
	b := tasksBarn(t, nil, "")
	for status, name := range map[string]string{"todo": "a", "in-progress": "b", "done": "c"} {
		write(t, filepath.Join(b.Store.Root, name, "TASK.md"), "---\ntype: coding\n---\n")
		write(t, filepath.Join(b.Store.Root, name, ".barn.json"), `{"schema_version": 1, "status": "`+status+`"}`)
	}
	for _, c := range []struct {
		argv, checked []string
		text          string
	}{
		{nil, []string{"a", "b"}, "All tasks in to do and in progress are valid.\n"},
		{[]string{"--status", "todo"}, []string{"a"}, "All tasks in to do are valid.\n"},
		{[]string{"--status", "in-progress"}, []string{"b"}, "All tasks in in progress are valid.\n"},
		{[]string{"--status", "done"}, []string{"c"}, "All tasks in done are valid.\n"},
		{[]string{"--all"}, []string{"a", "b", "c"}, "All tasks in to do, in progress and done are valid.\n"},
		{[]string{"c"}, []string{"c"}, "c is valid.\n"},
	} {
		argv := append([]string{"validate"}, c.argv...)
		expect(t, argv, 0, c.text, "")
		_, data := runJSON(t, argv...)
		var got []string
		for _, r := range data.Get("results").([]any) {
			got = append(got, r.(*model.Dict).Get("task").(string))
		}
		if !reflect.DeepEqual(got, c.checked) {
			t.Errorf("%v: checked %v, want %v", argv, got, c.checked)
		}
	}
	write(t, filepath.Join(b.Store.Root, "c", "TASK.md"), "---\npriority: urgent\n---\n")
	if code, out, _ := barn(t, "validate"); code != 0 {
		t.Errorf("a bad done task: %d %q", code, out)
	}
	if code, out, _ := barn(t, "validate", "--all"); code != 1 || !strings.HasPrefix(out, "c: error: ") {
		t.Errorf("--all: %d %q", code, out)
	}
	if code, out, _ := barn(t, "doctor"); code != 1 || !strings.Contains(out, "urgent") {
		t.Errorf("doctor checks done tasks: %d %q", code, out)
	}
}

func TestRm(t *testing.T) {
	b := populated(t)
	if code, _, _ := barn(t, "rm", "base"); code != 1 {
		t.Errorf("ui depends on base: %d", code)
	}
	code, out, _ := barn(t, "rm", "base", "-f")
	if code != 0 || out != "Removed base.\n" {
		t.Errorf("got %d %q", code, out)
	}
	if exists(filepath.Join(b.Store.Root, "base")) {
		t.Error("base is still there")
	}
	events := emitted(t, b)
	if last := events[len(events)-1]; last.Kind != "task.removed" || last.Task != "base" {
		t.Errorf("last event: %+v", last)
	}
	if _, data := runJSON(t, "rm", "ui"); dig(data, "task", "name") != "ui" {
		t.Errorf("got %s", model.Dumps(data))
	}
}

func TestRmRefusals(t *testing.T) {
	b := populated(t)
	code, _, errOut := barn(t, "rm", "api", "-f")
	if code != 1 || !strings.HasPrefix(errOut, "barn: E004") {
		t.Errorf("api: %d %q", code, errOut)
	}
	code, _, errOut = barn(t, "rm", "base")
	if code != 1 || !strings.HasPrefix(errOut, "barn: E012") {
		t.Errorf("base: %d %q", code, errOut)
	}
	ui, _ := b.Store.Find("ui")
	if _, err := b.Store.SetStatus(ui, model.Done); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := barn(t, "rm", "base"); code != 0 {
		t.Errorf("base after ui is done: %d %q", code, errOut)
	}
	if got := kinds(emitted(t, b)); !reflect.DeepEqual(got, []string{"task.removed"}) {
		t.Errorf("events: %v", got)
	}
}

func TestRmTakesExactNamesOnly(t *testing.T) {
	populated(t)
	code, _, errOut := barn(t, "rm", "bas")
	if code != 1 || !strings.HasPrefix(errOut, "barn: E001") {
		t.Errorf("got %d %q", code, errOut)
	}
	if code, _, _ := barn(t, "cd", "bas"); code != 0 {
		t.Errorf("cd bas: %d", code)
	}
}

func TestRmRefusesWhenADependentCantBeRead(t *testing.T) {
	b := populated(t)
	md := filepath.Join(b.Store.Root, "ui", "TASK.md")
	write(t, md, "---\ntype: [broken\n---\n")
	code, _, errOut := barn(t, "rm", "base")
	if code != 1 || !strings.HasPrefix(errOut, "barn: E012") {
		t.Errorf("broken: %d %q", code, errOut)
	}
	write(t, md, "---\ntype: coding\ndepends_on: base\n---\n")
	if _, _, errOut := barn(t, "rm", "base"); !strings.HasPrefix(errOut, "barn: E012") {
		t.Errorf("a string depends_on: %q", errOut)
	}
	if code, _, _ := barn(t, "rm", "base", "-f"); code != 0 {
		t.Errorf("forced: %d", code)
	}
	if got := kinds(emitted(t, b)); !reflect.DeepEqual(got, []string{"task.removed"}) {
		t.Errorf("events: %v", got)
	}
}

func TestFailedIntakeSaysHowToClearIt(t *testing.T) {
	b := tasksBarn(t, nil, "[steps]\nintake = { shell = \"false\" }\n")
	code, _, errOut := barn(t, "new", "later")
	if code != 1 || errOut != "barn: E009 step intake failed: exit 1; barn rm later clears it\n" {
		t.Errorf("got %d %q", code, errOut)
	}
	if !isDir(filepath.Join(b.Store.Root, "later")) || len(emitted(t, b)) != 0 {
		t.Error("intake's folder should stay, with no event")
	}
	if code, out, errOut := barn(t, "rm", "later"); code != 0 || out != "Removed later.\n" || errOut != "" {
		t.Errorf("rm: %d %q %q", code, out, errOut)
	}
	if exists(filepath.Join(b.Store.Root, "later")) {
		t.Error("later is still there")
	}
}

func TestShowReadsANaiveStartedAtAsLocalTime(t *testing.T) {
	old := time.Local
	time.Local = time.FixedZone("test", 3600)
	t.Cleanup(func() { time.Local = old })
	b := populated(t)
	api, _ := b.Store.Find("api")
	write(t, filepath.Join(api.Path, ".barn.json"), `{"on": "fake:a", "started_at": "2026-12-18T20:55:00",`+
		` "sessions": [{"harness": "fake", "account": "a", "id": "s1", "started_at": "2026-12-18T20:55:00"}]}`)
	code, out, errOut := barn(t, "show", "api")
	got := lines(out)
	want := []string{"Since     2h 05m", "Sessions  2026-12-18 20:55  fake:a  s1"}
	if code != 0 || len(got) < 6 || !reflect.DeepEqual(got[4:6], want) {
		t.Errorf("got %d %q %q", code, out, errOut)
	}
	if code, _ := runJSON(t, "show", "api"); code != 0 {
		t.Errorf("json: %d", code)
	}
}

func TestShowToleratesAVeryLongFolder(t *testing.T) {
	for _, n := range []int{300, 5000} {
		b := populated(t)
		ui, _ := b.Store.Find("ui")
		long := "/" + strings.Repeat("x", n)
		write(t, filepath.Join(ui.Path, "TASK.md"), "---\ntype: coding\ncreated: 2026-12-18\nfolder: "+long+"\n---\n")
		code, out, errOut := barn(t, "show", "ui")
		if got := lines(out); code != 0 || len(got) < 4 || got[3] != "Folder    "+ui.Path {
			t.Errorf("%d: got %d %q %q", n, code, out, errOut)
		}
		saveState(t, b, "ui", model.TaskState{Folder: long})
		if code, out, errOut := barn(t, "show", "ui"); code != 0 || lines(out)[3] != "Folder    "+ui.Path {
			t.Errorf("%d: sidecar: got %d %q %q", n, code, out, errOut)
		}
	}
}

// barn new's --type, --priority and --due reach an intake handler.
func TestNewPassesItsFlagsToAnIntakeHandler(t *testing.T) {
	runner := &run.ScriptedRunner{Script: map[string][]run.Completed{"sh": {{}}}}
	tasksBarn(t, runner, "[steps]\nintake = { shell = \"make-task\" }\n")
	if code, data := runJSON(t, "new", "later", "Some idea", "--type", "coding", "--priority", "high", "--due", "2027-01-15"); code != 0 {
		t.Fatalf("got %d %s", code, model.Dumps(data))
	}
	env := runner.Calls[0].Env
	for name, want := range map[string]string{"BARN_TYPE": "coding", "BARN_PRIORITY": "high", "BARN_DUE": "2027-01-15"} {
		if got := env[name]; got == nil || *got != want {
			t.Errorf("%s = %v, want %q", name, got, want)
		}
	}
}
