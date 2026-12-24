package errs

import "testing"

func TestDidYouMeanSuggestsOnlyACloseName(t *testing.T) {
	known := []string{"open", "launch", "on_limit", "task.started", "task.finished", "Work"}
	for name, want := range map[string]string{
		"opne": "open", "on_limits": "on_limit", "onlimit": "on_limit", "task.finsihed": "task.finished",
		"task.start": "task.started", "work": "Work", "LAUNCH": "launch",
		"open": "", "launch": "", "op": "", "x": "", "": "", "task.done": "",
	} {
		if want != "" {
			want = ` (did you mean "` + want + `"?)`
		}
		if got := DidYouMean(name, known); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
	if got := Near("abd", []string{"abcd", "abc", "xyz"}, 1); got != "abcd" {
		t.Errorf("the first of several as close: %q", got)
	}
	if got := Near("sorce", []string{"source"}, 0); got != "" {
		t.Errorf("past most: %q", got)
	}
}
