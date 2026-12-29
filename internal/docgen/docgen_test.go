package docgen_test

import (
	"testing"

	. "github.com/Aydin-ab/barn/internal/docgen"
)

func TestTablePadsEachColumn(t *testing.T) {
	got := Table([][]string{{"Key", "Meaning"}, {"`interval`", "How often…"}})
	want := "| Key        | Meaning    |\n| ---------- | ---------- |\n| `interval` | How often… |\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// Code puts what a sentence names in code into code spans, once, and leaves its words alone.
func TestCodeMarksWhatTheTextNamesInCode(t *testing.T) {
	for in, want := range map[string]string{
		"$XDG_STATE_HOME/barn by default, else ~/.local/state/barn.":         "`$XDG_STATE_HOME/barn` by default, else `~/.local/state/barn`.",
		"The account barn start uses without --account, as harness:account.": "The account `barn start` uses without `--account`, as `harness:account`.",
		`such as "focus" or "alice/plan". recipes/ next to the config`:       "such as `\"focus\"` or `\"alice/plan\"`. `recipes/` next to the config",
		"Its CLAUDE_CONFIG_DIR, used as $BARN_INPUT_<NAME> in TASK.md":       "Its `CLAUDE_CONFIG_DIR`, used as `$BARN_INPUT_<NAME>` in `TASK.md`",
		`one string each, such as ["--model", "opus"], every 5m or 2h40m50s`: "one string each, such as `[\"--model\", \"opus\"]`, every `5m` or `2h40m50s`",
		"the check_finish step, the task's folder, 100% of a 5-hour window":  "the `check_finish` step, the task's folder, 100% of a 5-hour window",
		"The command, run by /bin/sh -c in the task's folder":                "The command, run by `/bin/sh -c` in the task's folder",
		"barn recipe list, then barn recipe new or barn cookbook check":      "`barn recipe list`, then `barn recipe new` or `barn cookbook check`",
	} {
		if got := Code(in); got != want {
			t.Errorf("Code(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}

func TestAnchorIsTheDocsBuildsHeadingID(t *testing.T) {
	for title, want := range map[string]string{
		"`barn status` (`barn`)": "barn-status-barn",
		"`[accounts.<harness>]`": "accountsharness",
		"Usage columns":          "usage-columns",
		"`recipe.toml`":          "recipetoml",
	} {
		if got := Anchor(title); got != want {
			t.Errorf("Anchor(%q) = %q, want %q", title, got, want)
		}
	}
}

func TestRegionReplacesOnlyBetweenItsMarkers(t *testing.T) {
	page := "# T\n\n<!-- generated:keys -->\n\nold\n\n<!-- /generated:keys -->\n\nkept\n"
	got, err := Region(page, "keys", "| new |\n")
	if want := "# T\n\n<!-- generated:keys -->\n\n| new |\n\n<!-- /generated:keys -->\n\nkept\n"; err != nil || got != want {
		t.Errorf("got %q %v", got, err)
	}
	if _, err := Region(page, "nope", "x"); err == nil {
		t.Error("a missing region isn't an error")
	}
}
