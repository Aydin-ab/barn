package cli

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/testutil"
)

func TestCookbookTakesWhatEachActionNeeds(t *testing.T) {
	testutil.Isolated(t)
	for _, c := range []struct {
		argv []string
		want string
	}{
		{[]string{"cookbook", "add"}, "the following arguments are required: repo"},
		{[]string{"cookbook", "add", "r", "n", "x"}, "unrecognized arguments: x"},
		{[]string{"cookbook", "remove"}, "the following arguments are required: name"},
		{[]string{"cookbook", "remove", "a", "b"}, "unrecognized arguments: b"},
		{[]string{"cookbook", "update", "-f"}, "argument -f/--force: not allowed with action update"},
		{[]string{"cookbook", "add", "r", "--force"}, "argument -f/--force: not allowed with action add"},
		{[]string{"cookbook", "rm", "a"}, "argument action: invalid choice: 'rm'"},
	} {
		code, out, errOut := call(c.argv...)
		if code != 2 || out != "" || !strings.Contains(errOut, "barn cookbook: error: "+c.want) {
			t.Errorf("%v: %d %q", c.argv, code, errOut)
		}
	}
	for _, c := range []struct {
		argv  []string
		repo  string
		books []string
		force bool
	}{
		{[]string{"cookbook", "add", "https://github.com/a/b.git"}, "https://github.com/a/b.git", nil, false},
		{[]string{"cookbook", "add", "../b", "mine"}, "../b", []string{"mine"}, false},
		{[]string{"cookbook", "update"}, "", nil, false},
		{[]string{"cookbook", "update", "a", "b"}, "", []string{"a", "b"}, false},
		{[]string{"cookbook", "remove", "-f", "a"}, "", []string{"a"}, true},
	} {
		a, code, errOut := parsed(t, c.argv...)
		if code != -1 || a.Command != "cookbook" || a.Action != c.argv[1] || a.Repo != c.repo || !slices.Equal(a.Cookbooks, c.books) || a.Force != c.force {
			t.Errorf("%v: %d %s %+v", c.argv, code, errOut, a)
		}
	}
}

func TestCookbookOffersCookbookNames(t *testing.T) {
	dir := completeWorld(t)
	writeFile(t, filepath.Join(dir, "cookbooks", "bob", "README.md"), "")
	writeFile(t, filepath.Join(dir, "cookbooks", "Not_One", "README.md"), "")
	flags := []string{"-h\tshow this help message and exit", "--help\tshow this help message and exit", "--json\tprint JSON for scripts",
		"--config\tuse this config file instead of BARN_CONFIG or the default path"}
	for _, c := range []struct {
		words []string
		want  []string
	}{
		{[]string{"cookbook", "update", ""}, []string{"alice\t", "bob\t"}},
		{[]string{"cookbook", "update", "alice", ""}, []string{"bob\t"}},
		{[]string{"cookbook", "remove", ""}, []string{"alice\t", "bob\t"}},
		{[]string{"cookbook", "remove", "alice", ""}, append(slices.Clone(flags), "-f\tdelete it even when its recipes are in use",
			"--force\tdelete it even when its recipes are in use")},
		{[]string{"cookbook", "add", ""}, flags},
	} {
		if found, more := tab(t, c.words...); !slices.Equal(found, c.want) || more != ":0" {
			t.Errorf("%q: %q %s", c.words, found, more)
		}
	}
}

// A positional that takes several values keeps completing after its first: barn restore's tasks, as cookbook update's
// names.
func TestAListArgumentKeepsCompleting(t *testing.T) {
	completeWorld(t)
	first, _ := tab(t, "restore", "")
	second, more := tab(t, "restore", "fix", "")
	if len(first) == 0 || !slices.Equal(first, second) || more != ":0" {
		t.Errorf("%q %q %s", first, second, more)
	}
}
