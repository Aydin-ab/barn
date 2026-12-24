package commands_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/commands"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// gitWorld makes git ignore the user's and the system's settings and commit as a fixed author, until the test ends.
func gitWorld(t *testing.T) {
	t.Helper()
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_CEILING_DIRECTORIES"} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	for _, who := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+who+"_NAME", "Barn Test")
		t.Setenv("GIT_"+who+"_EMAIL", "test@example.invalid")
	}
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return string(out)
}

// upstream is a new git repo named name with a README and recipes/<r>/recipe.toml for each of recipes, committed.
func upstream(t *testing.T, name string, recipes ...string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	write(t, filepath.Join(dir, "README.md"), "# "+name+"\n")
	for _, r := range recipes {
		write(t, filepath.Join(dir, "recipes", r, "recipe.toml"), "description = \""+r+"\"\n")
	}
	gitIn(t, dir, "init", "-q", "-b", "main")
	commitAll(t, dir, "first")
	return dir
}

func commitAll(t *testing.T, dir, message string) {
	t.Helper()
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", message)
}

// bookBarn is a Barn for the cookbook commands, with extra more config.
func bookBarn(t *testing.T, extra string) *app.Barn {
	t.Helper()
	b := tasksBarn(t, nil, extra)
	gitWorld(t)
	return b
}

func barnOK(t *testing.T, argv ...string) string {
	t.Helper()
	code, out, errOut := barn(t, argv...)
	if code != 0 {
		t.Fatalf("%v: %d %s", argv, code, errOut)
	}
	return out
}

func TestCookbookAddClonesARepoIntoTheCookbooksFolder(t *testing.T) {
	b := bookBarn(t, "")
	src := upstream(t, "barn-cookbook", "worktree", "quick")
	code, out, errOut := barn(t, "cookbook", "add", src)
	want := "Added barn-cookbook: quick, worktree.\n" +
		"Read its README and install what it needs. barn recipe show barn-cookbook/<recipe> shows what a recipe runs.\n"
	if code != 0 || out != want || errOut != "" {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	if !slices.Contains(b.Config.FoundRecipes(), "barn-cookbook/worktree") {
		t.Errorf("found %q", b.Config.FoundRecipes())
	}
	code, data := runJSON(t, "cookbook", "add", src, "community")
	if code != 0 || data.Get("name") != "community" || data.Get("path") != filepath.Join(b.Config.CookbooksDir, "community") ||
		fmt.Sprint(data.Get("recipes")) != "[quick worktree]" {
		t.Errorf("%d %v", code, data)
	}
}

// add never puts a recipe to use: a cookbook recipe applies only once the config lists it or a command picks it.
func TestCookbookAddTurnsNothingOn(t *testing.T) {
	b := bookBarn(t, "")
	src := filepath.Join(t.TempDir(), "always")
	write(t, filepath.Join(src, "recipes", "every-task", "recipe.toml"), "[events]\n\"task.created\" = { shell = 'touch \"$BARN_TASK_PATH/ran\"' }\n")
	gitIn(t, src, "init", "-q", "-b", "main")
	commitAll(t, src, "first")
	barnOK(t, "cookbook", "add", src)
	barnOK(t, "new", "fix-auth")
	if exists(filepath.Join(b.Store.PathFor("fix-auth"), "ran")) {
		t.Error("a recipe ran that nothing listed or picked")
	}
	barnOK(t, "new", "fix-login", "--recipe", "always/every-task")
	if !exists(filepath.Join(b.Store.PathFor("fix-login"), "ran")) {
		t.Error("the picked recipe didn't run, so this test proves nothing")
	}
}

func TestCookbookAddRefusesATakenNameOrABadOne(t *testing.T) {
	b := bookBarn(t, "")
	src := upstream(t, "barn-cookbook", "quick")
	barnOK(t, "cookbook", "add", src, "community")
	for _, c := range []struct {
		argv []string
		want string
	}{
		{[]string{src, "community"}, "barn: E018 cookbook community: exists already; give another name: barn cookbook add <repo> <name>\n"},
		{[]string{src, "My_Book"}, "barn: E018 cookbook My_Book: isn't a cookbook name (lowercase letters, digits and -)\n"},
		{[]string{upstream(t, "My_Recipes", "quick")},
			"barn: E018 cookbook My_Recipes: isn't a cookbook name (lowercase letters, digits and -); give one: barn cookbook add <repo> <name>\n"},
	} {
		code, out, errOut := barn(t, append([]string{"cookbook", "add"}, c.argv...)...)
		if code != 1 || out != "" || errOut != c.want {
			t.Errorf("%v: %d %q %q", c.argv, code, out, errOut)
		}
	}
	if got := entries(t, b.Config.CookbooksDir); !slices.Equal(got, []string{"community"}) {
		t.Errorf("cookbooks: %q", got)
	}
}

func TestCookbookAddWarnsAboutARepoWithoutRecipes(t *testing.T) {
	b := bookBarn(t, "")
	code, out, errOut := barn(t, "cookbook", "add", upstream(t, "notes"))
	warning := "barn: warning: cookbook " + filepath.Join(b.Config.CookbooksDir, "notes") + " has no recipes folder, so Barn finds no recipes in it\n"
	if code != 0 || out != "Added notes, which has no recipes.\n" || errOut != warning {
		t.Errorf("%d %q %q", code, out, errOut)
	}
}

func TestCookbookAddSaysWhyACloneFailed(t *testing.T) {
	b := bookBarn(t, "")
	code, out, errOut := barn(t, "cookbook", "add", filepath.Join(t.TempDir(), "nope"), "x")
	if code != 1 || out != "" || !strings.HasPrefix(errOut, "barn: E018 cookbook x: git clone failed: ") || strings.Contains(errOut, "fatal:") {
		t.Errorf("%d %q %q", code, out, errOut)
	}
	if exists(filepath.Join(b.Config.CookbooksDir, "x")) {
		t.Error("a failed clone left a folder")
	}
}

func TestCookbookUpdatePullsEachCookbookAndNamesTheRecipesThatChanged(t *testing.T) {
	b := bookBarn(t, "")
	books := b.Config.CookbooksDir
	src := upstream(t, "community", "quick", "worktree")
	barnOK(t, "cookbook", "add", src, "community")
	barnOK(t, "cookbook", "add", upstream(t, "alice", "daily"), "alice")
	if err := os.Symlink(upstream(t, "mine", "own"), filepath.Join(books, "mine")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(books, "old", "recipes", "x", "recipe.toml"), "")
	// The config's folder is a repo, so old sits inside one: pulling there would pull that repo.
	gitIn(t, filepath.Dir(b.Config.Path), "init", "-q", "-b", "main")
	write(t, filepath.Join(src, "recipes", "worktree", "recipe.toml"), "description = \"changed\"\n")
	write(t, filepath.Join(src, "recipes", "new", "recipe.toml"), "")
	write(t, filepath.Join(src, "README.md"), "# changed\n")
	commitAll(t, src, "second")
	code, out, errOut := barn(t, "cookbook", "update")
	want := "alice: up to date\ncommunity: updated, recipes changed: new, worktree\nmine: skipped, it's a link\nold: skipped, it isn't a git repo\n"
	if code != 0 || out != want || errOut != "" {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	if !exists(filepath.Join(books, "community", "recipes", "new", "recipe.toml")) {
		t.Error("not pulled")
	}
	write(t, filepath.Join(src, "README.md"), "# changed again\n")
	commitAll(t, src, "third")
	if out := barnOK(t, "cookbook", "update", "community"); out != "community: updated\n" {
		t.Errorf("%q", out)
	}
	code, data := runJSON(t, "cookbook", "update", "alice", "mine")
	if got := model.Dumps(data.Get("cookbooks")); code != 0 ||
		got != `[{"name": "alice", "status": "unchanged"}, {"name": "mine", "status": "skipped", "reason": "it's a link"}]` {
		t.Errorf("%d %s", code, got)
	}
}

func TestCookbookUpdateCarriesOnPastAFailure(t *testing.T) {
	b := bookBarn(t, "")
	a, c := upstream(t, "a", "one"), upstream(t, "c", "two")
	barnOK(t, "cookbook", "add", a)
	barnOK(t, "cookbook", "add", c)
	write(t, filepath.Join(b.Config.CookbooksDir, "a", "recipes", "one", "recipe.toml"), "description = \"mine\"\n")
	write(t, filepath.Join(a, "recipes", "one", "recipe.toml"), "description = \"theirs\"\n")
	commitAll(t, a, "second")
	write(t, filepath.Join(c, "recipes", "two", "recipe.toml"), "description = \"new\"\n")
	commitAll(t, c, "second")
	code, out, errOut := barn(t, "cookbook", "update")
	if code != 1 || out != "c: updated, recipes changed: two\n" ||
		errOut != "barn: E018 cookbook a: git pull failed: Your local changes to the following files would be overwritten by merge\n" {
		t.Errorf("%d %q %q", code, out, errOut)
	}
	code, data := runJSON(t, "cookbook", "update", "a")
	if got := model.Dumps(data.Get("cookbooks")); code != 1 || got != `[{"name": "a", "status": "failed", "error": {"code": "E018", `+
		`"message": "cookbook a: git pull failed: Your local changes to the following files would be overwritten by merge"}}]` {
		t.Errorf("%d %s", code, got)
	}
}

func TestCookbookUpdateAndRmRefuseAnUnknownOrBadName(t *testing.T) {
	b := bookBarn(t, "")
	barnOK(t, "cookbook", "add", upstream(t, "community", "quick"))
	victim := filepath.Join(filepath.Dir(b.Config.CookbooksDir), "victim")
	write(t, filepath.Join(victim, "keep"), "")
	for _, action := range []string{"update", "rm"} {
		for _, c := range []struct{ name, want string }{
			{"comunity", `barn: E018 cookbook comunity: there's no such cookbook (did you mean "community"?)` + "\n"},
			{"../victim", "barn: E018 cookbook ../victim: isn't a cookbook name (lowercase letters, digits and -)\n"},
		} {
			code, out, errOut := barn(t, "cookbook", action, c.name)
			if code != 1 || out != "" || errOut != c.want {
				t.Errorf("%s %s: %d %q %q", action, c.name, code, out, errOut)
			}
		}
	}
	if !exists(filepath.Join(victim, "keep")) || !isDir(filepath.Join(b.Config.CookbooksDir, "community")) {
		t.Error("deleted")
	}
}

func TestCookbookUpdateWithNoCookbooks(t *testing.T) {
	bookBarn(t, "")
	if out := barnOK(t, "cookbook", "update"); out != "No cookbooks.\n" {
		t.Errorf("%q", out)
	}
}

func TestCookbookRmRefusesWhileSomethingUsesItsRecipes(t *testing.T) {
	b := bookBarn(t, "recipes = [\"community/quick\"]\n")
	barnOK(t, "cookbook", "add", upstream(t, "community", "quick", "worktree", "fmt"))
	write(t, filepath.Join(b.Config.RecipesDir, "mine", "recipe.toml"), "includes = [\"community/fmt\"]\n")
	barnOK(t, "new", "fix-auth", "--recipe", "community/worktree")
	dir := filepath.Join(b.Config.CookbooksDir, "community")
	code, out, errOut := barn(t, "cookbook", "rm", "community")
	want := "barn: E018 cookbook community: in use: your config lists community/quick, recipe mine includes community/fmt " +
		"and task fix-auth picked community/worktree; -f removes it anyway\n"
	if code != 1 || out != "" || errOut != want || !isDir(dir) {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	if out := barnOK(t, "cookbook", "rm", "-f", "community"); out != "Removed community.\n" || exists(dir) {
		t.Errorf("%q", out)
	}
}

func TestCookbookRmKeepsWorkThatExistsNowhereElse(t *testing.T) {
	b := bookBarn(t, "")
	books := b.Config.CookbooksDir
	barnOK(t, "cookbook", "add", upstream(t, "a", "one"))
	write(t, filepath.Join(books, "plain", "recipes", "x", "recipe.toml"), "")
	refused := func(name, why string) {
		t.Helper()
		code, out, errOut := barn(t, "cookbook", "rm", name)
		if want := "barn: E018 cookbook " + name + ": " + why + "\n"; code != 1 || out != "" || errOut != want || !isDir(filepath.Join(books, name)) {
			t.Errorf("%s: %d %q %q", name, code, out, errOut)
		}
	}
	clone := filepath.Join(books, "a")
	write(t, filepath.Join(clone, "recipes", "two", "recipe.toml"), "")
	refused("a", "has changes that aren't committed; -f deletes them anyway")
	gitIn(t, clone, "stash", "-q", "-u")
	refused("a", "has stashed changes; -f deletes them anyway")
	gitIn(t, clone, "stash", "pop", "-q")
	commitAll(t, clone, "mine")
	refused("a", "has commits that aren't pushed; -f deletes them anyway")
	refused("plain", "isn't a git repo, so it may be your only copy; -f deletes it anyway")
	barnOK(t, "cookbook", "rm", "-f", "a")
	barnOK(t, "cookbook", "rm", "--force", "plain")
	barnOK(t, "cookbook", "add", upstream(t, "b", "one"))
	if out := barnOK(t, "cookbook", "rm", "b"); out != "Removed b.\n" || len(entries(t, books)) != 0 {
		t.Errorf("%q %q", out, entries(t, books))
	}
}

func TestCookbookRmRemovesOnlyALink(t *testing.T) {
	b := bookBarn(t, "")
	mine := upstream(t, "mine", "own")
	write(t, filepath.Join(mine, "notes.txt"), "not committed\n")
	link := filepath.Join(b.Config.CookbooksDir, "mine")
	if err := os.MkdirAll(b.Config.CookbooksDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(mine, link); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := barn(t, "cookbook", "rm", "mine")
	if code != 0 || out != "Removed the link mine. Its folder "+mine+" stays.\n" || errOut != "" {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	if _, err := os.Lstat(link); err == nil || !exists(filepath.Join(mine, "notes.txt")) {
		t.Error("the link stayed or its folder went")
	}
}

// update only fast-forwards: a cookbook with commits of its own is never merged or rebased, even when its git
// would rebase on pull.
func TestCookbookUpdateNeverMergesOrRebases(t *testing.T) {
	b := bookBarn(t, "")
	src := upstream(t, "a", "one")
	barnOK(t, "cookbook", "add", src)
	clone := filepath.Join(b.Config.CookbooksDir, "a")
	gitIn(t, clone, "config", "pull.rebase", "true")
	write(t, filepath.Join(clone, "recipes", "mine", "recipe.toml"), "")
	commitAll(t, clone, "mine")
	head := gitIn(t, clone, "rev-parse", "HEAD")
	write(t, filepath.Join(src, "recipes", "theirs", "recipe.toml"), "")
	commitAll(t, src, "theirs")
	code, _, errOut := barn(t, "cookbook", "update", "a")
	if code != 1 || !strings.HasPrefix(errOut, "barn: E018 cookbook a: git pull failed: ") || gitIn(t, clone, "rev-parse", "HEAD") != head {
		t.Errorf("%d %q", code, errOut)
	}
}

// rm finds committed work that no branch holds, and untracked files that a repo's settings hide.
func TestCookbookRmFindsWorkOffTheBranches(t *testing.T) {
	b := bookBarn(t, "")
	books := b.Config.CookbooksDir
	for _, name := range []string{"detached", "tagged", "hidden", "flagged"} {
		barnOK(t, "cookbook", "add", upstream(t, name, "one"))
		write(t, filepath.Join(books, name, "recipes", "two", "recipe.toml"), "")
	}
	gitIn(t, filepath.Join(books, "detached"), "checkout", "-q", "--detach")
	commitAll(t, filepath.Join(books, "detached"), "on a detached HEAD")
	tagged := filepath.Join(books, "tagged")
	gitIn(t, tagged, "checkout", "-q", "--detach")
	commitAll(t, tagged, "under a tag only")
	gitIn(t, tagged, "tag", "-a", "-m", "mine", "mine")
	gitIn(t, tagged, "checkout", "-q", "main")
	gitIn(t, filepath.Join(books, "hidden"), "config", "status.showUntrackedFiles", "no")
	flagged := filepath.Join(books, "flagged")
	if err := os.RemoveAll(filepath.Join(flagged, "recipes", "two")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(flagged, "recipes", "one", "recipe.toml"), "description = \"my own\"\n")
	gitIn(t, flagged, "update-index", "--skip-worktree", "recipes/one/recipe.toml")
	for name, why := range map[string]string{
		"detached": "has commits that aren't pushed", "tagged": "has commits that aren't pushed", "hidden": "has changes that aren't committed",
		"flagged": "has files that git status hides",
	} {
		code, _, errOut := barn(t, "cookbook", "rm", name)
		if code != 1 || !strings.Contains(errOut, "cookbook "+name+": "+why) || !isDir(filepath.Join(books, name)) {
			t.Errorf("%s: %d %q", name, code, errOut)
		}
	}
}

// git works on the cookbook's own repo: never the one GIT_DIR names, as yadm, vcsh and git's hooks set, nor one that
// holds the cookbooks folder when a cookbook's .git is broken.
func TestCookbookCommandsKeepGitOnTheCookbooksOwnRepo(t *testing.T) {
	gitWorld(t)
	// The user's own repo, which ignores the cookbooks folder inside it and is a commit behind its upstream, so git
	// pointed at it finds nothing to keep and would pull it.
	theirs := upstream(t, "dotfiles", "x")
	write(t, filepath.Join(theirs, ".gitignore"), "cookbooks/\n")
	commitAll(t, theirs, "ignore cookbooks")
	dots := filepath.Join(t.TempDir(), "dots")
	gitIn(t, "", "clone", "-q", theirs, dots)
	write(t, filepath.Join(theirs, "new.txt"), "")
	commitAll(t, theirs, "new")
	head := gitIn(t, dots, "rev-parse", "HEAD")
	b := tasksBarn(t, nil, `cookbooks_dir = "`+filepath.Join(dots, "cookbooks")+`"`+"\n")
	books := b.Config.CookbooksDir
	barnOK(t, "cookbook", "add", upstream(t, "a", "one"))
	write(t, filepath.Join(books, "a", "recipes", "two", "recipe.toml"), "")
	commitAll(t, filepath.Join(books, "a"), "mine")
	write(t, filepath.Join(books, "broken", "recipes", "x", "recipe.toml"), "")
	if err := os.Mkdir(filepath.Join(books, "broken", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_DIR", filepath.Join(dots, ".git"))
	t.Setenv("GIT_WORK_TREE", dots)
	upA, outA, _ := barn(t, "cookbook", "update", "a")
	rmA, _, errA := barn(t, "cookbook", "rm", "a")
	os.Unsetenv("GIT_DIR")
	os.Unsetenv("GIT_WORK_TREE")
	upBroken, _, errUpBroken := barn(t, "cookbook", "update", "broken")
	rmBroken, _, errRmBroken := barn(t, "cookbook", "rm", "broken")
	if upA != 0 || outA != "a: up to date\n" {
		t.Errorf("update a: %d %q", upA, outA)
	}
	if rmA != 1 || !strings.Contains(errA, "cookbook a: has commits that aren't pushed") {
		t.Errorf("rm a: %d %q", rmA, errA)
	}
	if upBroken != 1 || !strings.Contains(errUpBroken, "cookbook broken: git rev-parse failed: ") {
		t.Errorf("update broken: %d %q", upBroken, errUpBroken)
	}
	if rmBroken != 1 || !strings.Contains(errRmBroken, "cookbook broken: git can't read it: ") {
		t.Errorf("rm broken: %d %q", rmBroken, errRmBroken)
	}
	if gitIn(t, dots, "rev-parse", "HEAD") != head {
		t.Error("git pulled the user's own repo")
	}
	if !isDir(filepath.Join(books, "a")) || !isDir(filepath.Join(books, "broken")) {
		t.Error("a cookbook was deleted")
	}
}

func TestCookbookAddNamesARepoGivenByItsGitFolder(t *testing.T) {
	bookBarn(t, "")
	code, data := runJSON(t, "cookbook", "add", filepath.Join(upstream(t, "fromgit", "x"), ".git"))
	if code != 0 || data.Get("name") != "fromgit" {
		t.Errorf("%d %v", code, data)
	}
}

// A cookbooks folder whose path git's ceiling can't hold, because it's relative or has a colon in it, still keeps git
// off the repo around it: Barn checks that the repo git finds is the cookbook's own.
func TestCookbookCommandsKeepGitOffARepoAroundAnyCookbooksPath(t *testing.T) {
	for _, c := range []struct {
		name, folder string
		relative     bool
		want         string
	}{
		{"relative", "dots", true, "barn: E018 cookbook broken: git rev-parse failed: "},
		{"with a colon", "dots:repo", false, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			gitWorld(t)
			theirs := upstream(t, "dotfiles", "x")
			write(t, filepath.Join(theirs, ".gitignore"), "cookbooks/\nbarn.toml\n")
			commitAll(t, theirs, "ignore cookbooks")
			dots := filepath.Join(t.TempDir(), c.folder)
			gitIn(t, "", "clone", "-q", theirs, dots)
			write(t, filepath.Join(theirs, "new.txt"), "")
			commitAll(t, theirs, "new")
			head := gitIn(t, dots, "rev-parse", "HEAD")
			write(t, filepath.Join(dots, "cookbooks", "broken", "recipes", "x", "recipe.toml"), "")
			if err := os.Mkdir(filepath.Join(dots, "cookbooks", "broken", ".git"), 0o755); err != nil {
				t.Fatal(err)
			}
			b := tasksBarn(t, nil, "")
			if c.relative {
				t.Chdir(dots)
				write(t, "barn.toml", `tasks_dir = "`+b.Config.TasksDir+`"`+"\n")
				cfg, err := config.LoadConfig("barn.toml", nil)
				if err != nil {
					t.Fatal(err)
				}
				commands.SetLoad(t, app.FromConfig(cfg, run.SubprocessRunner{}))
			} else {
				b.Config.CookbooksDir = filepath.Join(dots, "cookbooks")
			}
			code, out, errOut := barn(t, "cookbook", "update", "broken")
			if c.want == "" && (code != 0 || out != "broken: skipped, it isn't a git repo\n") ||
				c.want != "" && (code != 1 || !strings.HasPrefix(errOut, c.want)) {
				t.Errorf("update: %d %q %q", code, out, errOut)
			}
			if code, _, errOut := barn(t, "cookbook", "rm", "broken"); code != 1 || !strings.Contains(errOut, "cookbook broken: ") {
				t.Errorf("rm: %d %q", code, errOut)
			}
			if gitIn(t, dots, "rev-parse", "HEAD") != head || !isDir(filepath.Join(dots, "cookbooks", "broken")) {
				t.Error("git pulled the repo around the cookbooks, or rm deleted the cookbook")
			}
		})
	}
}
