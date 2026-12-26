package commands_test

import (
	"testing"

	"github.com/Aydin-ab/barn/internal/model"
)

func TestAttachSessionJSONNamesTheCommandAndItsFolder(t *testing.T) {
	b, _ := lifecycleBarn(t)
	barn(t, "start", "fix-auth", "--no-open")
	barn(t, "finish", "fix-auth")
	code, data := runJSON(t, "attach", "fix-auth", "--session", "f0001")
	argv, _ := data.Get("attach").([]any)
	task, err := b.Store.Find("fix-auth")
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 || len(argv) == 0 || argv[len(argv)-1] != "print('attached f0001')" || data.Get("work_dir") != task.Path {
		t.Fatalf("%d %s", code, model.Dumps(data))
	}
}

func TestAttachSessionThatMatchesNoneIsE013(t *testing.T) {
	lifecycleBarn(t)
	barn(t, "start", "fix-auth", "--no-open")
	if code, _, errOut := barn(t, "attach", "fix-auth", "--session", "zz"); code != 1 || errOut != "barn: E013 fix-auth has no session: no id starts with \"zz\"\n" {
		t.Fatalf("%d %q", code, errOut)
	}
}
