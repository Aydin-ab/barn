package commands_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/model"
)

// earlierNames are the JSON keys and values Barn renamed to standard ones. None may come back in any output.
var earlierNames = []string{`"at":`, `"since":`, `"finished_estimate":`, `"folder":`, `"on":`, `"used_pct":`, `"meta":`,
	`"session":`, `"previous_session":`, `"ended":`, `"removed":`, `"link":`, `"in-progress"`}

func TestNoJSONOutputUsesAnEarlierName(t *testing.T) {
	b, _ := switchBarn(t)
	barnOK(t, "switch", "fix-auth", "fake:other", "--no-open")
	barnOK(t, "new", "plan-it", "Plan it")
	if _, err := b.Store.Create("shipped", model.NewDict("created", model.Date{Year: 2026, Month: 12, Day: 1}), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Store.SetStatus(must(b.Store.Find("shipped")), model.Done); err != nil {
		t.Fatal(err)
	}
	wants := map[string][]string{
		"status":        {`"generated_at":`, `"elapsed_seconds":`, `"work_dir":`, `"session_id":`, `"modified_at":`, `"id": "fake:work"`},
		"list --all":    {`"frontmatter":`, `"status": "in_progress"`, `"work_dir":`, `"session_id":`},
		"show fix-auth": {`"frontmatter":`, `"end_reason": "switched"`, `"account": "fake:work"`},
		"accounts":      {`"id": "fake:other"`},
		"events":        {`"time":`, `"session_id":`, `"previous_session_id":`, `"work_dir":`},
		"doctor":        {`"checks":`},
	}
	for argv, want := range wants {
		code, out, errOut := barn(t, append(strings.Fields(argv), "--json")...)
		if code > 1 || out == "" {
			t.Fatalf("barn %s --json: %d %q", argv, code, errOut)
		}
		for _, old := range earlierNames {
			if strings.Contains(out, old) {
				t.Errorf("barn %s --json still has %s:\n%s", argv, old, out)
			}
		}
		for _, name := range want {
			if !strings.Contains(out, name) {
				t.Errorf("barn %s --json has no %s:\n%s", argv, name, out)
			}
		}
	}
	if code, out, _ := barn(t, "list", "--status", "in_progress"); code != 0 || !strings.Contains(out, "fix-auth") {
		t.Errorf("%d %q", code, out)
	}
	if code, _, _ := barn(t, "list", "--status", "in-progress"); code != 2 {
		t.Errorf("--status in-progress: %d", code)
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// work_dir in TASK.md, or --work-dir, sets the folder a task's session works in.
func TestWorkDirSetsWhereTheSessionWorks(t *testing.T) {
	b, tmp := regressionBarn(t)
	fromKey, fromFlag := filepath.Join(tmp, "src", "from-key"), filepath.Join(tmp, "src", "from-flag")
	for _, dir := range []string{fromKey, fromFlag} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(b.Config.TasksDir, "keyed", "TASK.md"), "---\ncreated: 2026-12-26\nwork_dir: "+fromKey+"\n---\n# keyed\n")
	if _, data := runJSON(t, "start", "keyed", "--no-open"); dig(data, "task", "work_dir") != fromKey {
		t.Errorf("from the key: %s", model.Dumps(data))
	}
	barnOK(t, "new", "flagged")
	if _, data := runJSON(t, "start", "flagged", "--work-dir", fromFlag, "--no-open"); dig(data, "task", "work_dir") != fromFlag {
		t.Errorf("from the flag: %s", model.Dumps(data))
	}
}
