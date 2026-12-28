package commands_test

import (
	"os"
	"testing"
)

// A filesystem lookup could let rm reach a lookalike folder that APFS folds to the typed name. Names match
// exactly, so each of these is E001 and the folder stays.
func TestRmNeverReachesALookalikeFolder(t *testing.T) {
	for _, c := range [][2]string{{"straße", "strasse"}, {"maße", "masse"}, {"ﬁx-auth", "fix-auth"},
		{"fix-auth", "ﬁx-auth"}, {"ſix", "six"}, {"six", "ſix"}, {"σx", "ςx"},
		{"µx", "μx"}, {"café", "café"}} {
		b := tasksBarn(t, nil, "")
		path := writeTaskMD(t, b, "todo", c[0], "---\ntype: coding\ncreated: 2026-12-01\n---\n# x\n")
		barn(t, "remove", c[1], "--json")
		if _, err := os.Stat(path); err != nil {
			t.Errorf("barn remove %q deleted %q", c[1], c[0])
		}
	}
}

func TestRmKeepsTheDependentsGuardAcrossUnicodeForms(t *testing.T) {
	const nfc, nfd = "café", "café"
	b := tasksBarn(t, nil, "")
	path := writeTaskMD(t, b, "todo", nfd, "---\ntype: coding\ncreated: 2026-12-01\n---\n# base\n")
	writeTaskMD(t, b, "todo", "user", "---\ntype: coding\ncreated: 2026-12-01\ndepends_on:\n- "+nfc+"\n---\n# user\n")
	barn(t, "remove", nfc, "--json")
	if _, err := os.Stat(path); err != nil {
		t.Errorf("rm deleted %q past the dependents guard", nfd)
	}
}
