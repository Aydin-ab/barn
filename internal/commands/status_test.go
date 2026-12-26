package commands_test

import (
	"bytes"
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

func berlin(t *testing.T) {
	t.Helper()
	zone, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	saved := time.Local
	time.Local = zone
	t.Setenv("TZ", "Europe/Berlin")
	t.Cleanup(func() { time.Local = saved })
}

// overviewBarn is the barn fixture of test_status_cmd.py and test_accounts_cmd.py: tmp/Tasks, then accounts
// appended to the config.
func overviewBarn(t *testing.T, accounts func(tmp string) string) *app.Barn {
	t.Helper()
	testutil.Isolated(t)
	tmp := t.TempDir()
	path := filepath.Join(tmp, "config.toml")
	write(t, path, `tasks_dir = "`+filepath.Join(tmp, "Tasks")+`"`+"\n"+accounts(tmp))
	cfg, err := config.LoadConfig(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	b := app.FromConfig(cfg, &run.ScriptedRunner{Script: map[string][]run.Completed{}})
	commands.SetLoad(t, b)
	return b
}

func statusBarn(t *testing.T) *app.Barn {
	t.Helper()
	berlin(t)
	return overviewBarn(t, func(tmp string) string {
		return "[accounts.fake]\nwork = \"" + filepath.Join(tmp, "fw") + "\"\n"
	})
}

func fakeFolder(t *testing.T, b *app.Barn) string {
	t.Helper()
	h, err := b.Harness("fake")
	if err != nil {
		t.Fatal(err)
	}
	return h.(interface{ Folder() string }).Folder()
}

func fillBoard(t *testing.T, b *app.Barn) {
	t.Helper()
	st := b.Store
	meta := func(pairs ...any) *model.Dict {
		return model.NewDict(append([]any{"type", "other", "created", model.Date{Year: 2026, Month: 12, Day: 1}}, pairs...)...)
	}
	created, err := st.Create("running", meta(), "")
	if err != nil {
		t.Fatal(err)
	}
	running, err := st.SetStatus(created, model.InProgress)
	if err != nil {
		t.Fatal(err)
	}
	running.State.On = "fake:work"
	running.State.StartedAt = clock.Now().Add(-45 * time.Minute)
	running.State.Sessions = []model.SessionRef{{Harness: "fake", Account: "work", ID: "f0001", Extra: model.NewDict(), StartedAt: running.State.StartedAt}}
	if err := st.SaveState(running); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(fakeFolder(t, b), "sessions", "f0001.json"), `{"state": "running"}`)
	if _, err := st.Create("next", meta("priority", "high", "depends_on", []any{"running"}), ""); err != nil {
		t.Fatal(err)
	}
	created, err = st.Create("shipped", meta(), "")
	if err != nil {
		t.Fatal(err)
	}
	done, err := st.SetStatus(created, model.Done)
	if err != nil {
		t.Fatal(err)
	}
	done.State.FinishedAt = clock.Now().Add(-24 * time.Hour)
	if err := st.SaveState(done); err != nil {
		t.Fatal(err)
	}
	usage := model.Usage{Windows: []model.UsageWindow{{Name: "5-hour", UsedPct: 40, ResetsAt: clock.Now().Add(2 * time.Hour), Status: "allowed"}}, ReadAt: clock.Now()}
	write(t, filepath.Join(fakeFolder(t, b), "usage-work.json"), model.Dumps(usage.CacheJSON()))
}

func TestStatusText(t *testing.T) {
	for _, argv := range [][]string{{}, {"status"}} {
		t.Run(strings.Join(argv, " "), func(t *testing.T) {
			b := statusBarn(t)
			fillBoard(t, b)
			code, out, _ := barn(t, argv...)
			running := b.Store.PathFor("running")
			want := "In progress\n" +
				"  Task     Account    Folder" + strings.Repeat(" ", len(running)-6) + "  Since\n" +
				"  running  fake:work  " + running + "  45m\n" +
				"\n" +
				"To do\n" +
				"  Task\n" +
				"  next\n" +
				"\n" +
				"Done\n" +
				"  Task     Finished\n" +
				"  shipped  Thu 23:00\n" +
				"\n" +
				"Accounts\n" +
				"  Account    Signed in  5-hour           Limit\n" +
				"  fake:work  yes        40% · Sat 01:00\n"
			if code != 0 || out != want {
				t.Errorf("got %d\n%s\nwant\n%s", code, out, want)
			}
		})
	}
}

// Status cuts the board to the width it's given: here the folder keeps its last 12 characters after the ….
func TestStatusFitsArgsWidth(t *testing.T) {
	b := statusBarn(t)
	fillBoard(t, b)
	var out bytes.Buffer
	if code, err := commands.Status(&commands.Args{Command: "status", Stdout: &out, Width: 42}); code != 0 || err != nil {
		t.Fatal(code, err)
	}
	running := b.Store.PathFor("running")
	want := "In progress\n" +
		"  Task     Account    Folder         Since\n" +
		"  running  fake:work  …" + running[len(running)-12:] + "  45m\n"
	if !strings.HasPrefix(out.String(), want) {
		t.Errorf("got\n%s\nwant\n%s", out.String(), want)
	}
}

func TestStatusJSON(t *testing.T) {
	b := statusBarn(t)
	fillBoard(t, b)
	code, data := runJSON(t, "status")
	if keys := []any{"api_version", "generated_at", "in_progress", "todo", "done", "accounts"}; code != 0 || !reflect.DeepEqual(data.Keys(), keys) {
		t.Fatalf("got %d %v", code, data.Keys())
	}
	if data.Get("generated_at") != "2026-12-18T23:00:00+01:00" {
		t.Errorf("generated_at: %v", data.Get("generated_at"))
	}
	inProgress := data.Get("in_progress").([]any)
	if len(inProgress) != 1 || dig(inProgress, 0, "name") != "running" {
		t.Errorf("in_progress: %s", model.Dumps(inProgress))
	}
	if dig(inProgress, 0, "elapsed_seconds") != 2700 || dig(inProgress, 0, "session_id") != "f0001" {
		t.Errorf("in_progress: %s", model.Dumps(inProgress))
	}
	if next := dig(data, "todo", 0).(*model.Dict); next.Get("name") != "next" || !reflect.DeepEqual(next.Keys(), []any{"name", "created_at"}) {
		t.Errorf("todo: %s", model.Dumps(next))
	}
	if got := model.Dumps(data.Get("done")); got != `[{"name": "shipped", "finished_at": "2026-12-17T23:00:00+01:00", "modified_at": null}]` {
		t.Errorf("done: %s", got)
	}
	if dig(data, "accounts", 0, "id") != "fake:work" || dig(data, "accounts", 0, "usage", "windows", 0, "used_percent") != 40.0 {
		t.Errorf("accounts: %s", model.Dumps(data.Get("accounts")))
	}
}

func TestStatusEmpty(t *testing.T) {
	b := statusBarn(t)
	b.Config.Accounts = model.NewDict()
	want := "In progress\n  Nothing in progress.\n\nTo do\n  Nothing to do.\n\n" +
		"Done\n  Nothing done yet.\n\nAccounts\n  No accounts in config.\n"
	if code, out, _ := barn(t, "status"); code != 0 || out != want {
		t.Errorf("got %d %q", code, out)
	}
}

func TestStatusShowsAnAccountWhoseUsageReadFailsAsUnknown(t *testing.T) {
	b := statusBarn(t)
	write(t, filepath.Join(fakeFolder(t, b), "usage-work.json"), "{not json")
	code, out, errOut := barn(t, "status")
	if code != 0 || !strings.HasSuffix(out, "Accounts\n  Account    Signed in  Usage    Limit\n  fake:work  yes        unknown\n") {
		t.Fatalf("got %d\n%s", code, out)
	}
	if !strings.HasPrefix(errOut, "barn: warning: fake:work: reading usage failed: ") {
		t.Fatalf("stderr %q", errOut)
	}
	code, data := runJSON(t, "status")
	if code != 0 || dig(data, "accounts", 0, "id") != "fake:work" || dig(data, "accounts", 0, "usage") != nil {
		t.Fatalf("got %d %s", code, model.Dumps(data.Get("accounts")))
	}
}
