package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// Cookbook is barn cookbook add, update and rm. Each runs the user's own git, so a private repo works as it does
// with git itself, and none changes the config: a recipe applies only once the config lists it or a command picks it.
func Cookbook(args *Args) (int, error) {
	b, err := load(args)
	if err != nil {
		return 1, err
	}
	switch args.Action {
	case "add":
		return addCookbook(args, b)
	case "update":
		return updateCookbooks(args, b)
	}
	return removeCookbook(args, b)
}

const (
	cookbookNameRule = "isn't a cookbook name (lowercase letters, digits and -)"
	addWithName      = "barn cookbook add <repo> <name>"
)

// addCookbook clones args.Repo into the cookbooks folder, named by args or else after the repo.
func addCookbook(args *Args, b *app.Barn) (int, error) {
	cfg := b.Config
	name, given := repoName(args.Repo), len(args.Cookbooks) > 0
	if given {
		name = args.Cookbooks[0]
	}
	if !config.IsCookbookName(name) {
		problem := cookbookNameRule
		if !given {
			problem += "; give one: " + addWithName
		}
		return 1, errs.New("E018", name, problem)
	}
	dir := filepath.Join(cfg.CookbooksDir, name)
	if _, err := os.Lstat(dir); err == nil {
		return 1, errs.New("E018", name, "exists already; give another name: "+addWithName)
	}
	if err := os.MkdirAll(cfg.CookbooksDir, 0o755); err != nil {
		return 1, errs.New("E018", name, err.Error())
	}
	// No Cwd: a repo given as a relative path starts from the user's folder.
	if c := git(b, "", true, "clone", "--quiet", "--", args.Repo, dir); c.Returncode != 0 {
		return 1, errs.New("E018", name, "git clone failed: "+gitReason(c))
	}
	if warning := cfg.CookbookWarning(name); warning != "" {
		errs.Warn(warning)
	}
	recipes := cfg.CookbookRecipes(name)
	text := "Added " + name + ", which has no recipes."
	if len(recipes) > 0 {
		text = fmt.Sprintf("Added %s: %s.\nRead its README and install what it needs. barn recipe show %s/<recipe> shows what a recipe runs.",
			name, strings.Join(recipes, ", "), name)
	}
	return Reply(args, model.NewDict("name", name, "path", dir, "recipes", stringList(recipes)), text), nil
}

// repoName is the name a cookbook gets after its repo: the repo's last path part, without .git.
func repoName(repo string) string {
	name := strings.TrimSuffix(strings.TrimRight(repo, "/"), "/.git")
	if i := strings.LastIndexAny(name, "/:"); i >= 0 {
		name = name[i+1:]
	}
	return strings.TrimSuffix(name, ".git")
}

// updateCookbooks pulls each cookbook args names, or every one. A failure is an error on stderr, as barn restore
// gives, and the rest go on; it makes the exit code 1.
func updateCookbooks(args *Args, b *app.Barn) (int, error) {
	names := args.Cookbooks
	for _, name := range names {
		if err := knownCookbook(b.Config, name); err != nil {
			return 1, err
		}
	}
	if len(names) == 0 {
		names = b.Config.Cookbooks()
	}
	if len(names) == 0 {
		return Reply(args, model.NewDict("cookbooks", []any{}), "No cookbooks."), nil
	}
	code, data, lines := 0, []any{}, []string{}
	for _, name := range names {
		r := updateCookbook(b, name)
		data = append(data, r.data())
		if r.err != nil {
			code = 1
			fmt.Fprintln(args.Stderr, "barn: "+r.err.Error())
			continue
		}
		lines = append(lines, r.line())
	}
	Reply(args, model.NewDict("cookbooks", data), strings.Join(lines, "\n"))
	return code, nil
}

// pulled is what barn cookbook update did to one cookbook. status is updated, unchanged, skipped or failed.
type pulled struct {
	name, status, reason string
	recipes              []string    // the recipes an update changed, added or removed
	err                  *errs.Error // why it failed
}

func (p pulled) line() string {
	switch {
	case p.status == "updated" && len(p.recipes) > 0:
		return p.name + ": updated, recipes changed: " + strings.Join(p.recipes, ", ")
	case p.status == "updated":
		return p.name + ": updated"
	case p.status == "unchanged":
		return p.name + ": up to date"
	}
	return p.name + ": skipped, " + p.reason
}

func (p pulled) data() *model.Dict {
	d := model.NewDict("name", p.name, "status", p.status)
	if p.status == "updated" {
		d.Set("recipes", stringList(p.recipes))
	}
	if p.reason != "" {
		d.Set("reason", p.reason)
	}
	if p.err != nil {
		d.Set("error", model.NewDict("code", p.err.Code, "message", p.err.Message))
	}
	return d
}

// updateCookbook fast-forwards the cookbook name to its upstream. It leaves a link alone, since that's the user's
// own repo, and a folder that isn't a repo itself: git there would pull whichever repo holds the folder.
func updateCookbook(b *app.Barn, name string) pulled {
	dir := filepath.Join(b.Config.CookbooksDir, name)
	if isLink(dir) {
		return pulled{name: name, status: "skipped", reason: "it's a link"}
	}
	if _, err := os.Lstat(filepath.Join(dir, ".git")); err != nil {
		return pulled{name: name, status: "skipped", reason: "it isn't a git repo"}
	}
	failed := func(c run.Completed) pulled {
		return pulled{name: name, status: "failed", err: errs.New("E018", name, fmt.Sprintf("git %s failed: %s", c.Argv[1], gitReason(c)))}
	}
	if c, own := repoTop(b, dir); c.Returncode != 0 {
		return failed(c)
	} else if !own {
		return pulled{name: name, status: "skipped", reason: "it isn't a git repo"}
	}
	before := git(b, dir, false, "rev-parse", "HEAD")
	if before.Returncode != 0 {
		return failed(before)
	}
	if c := git(b, dir, true, "pull", "--no-rebase", "--ff-only"); c.Returncode != 0 {
		return failed(c)
	}
	after := git(b, dir, false, "rev-parse", "HEAD")
	if after.Returncode != 0 {
		return failed(after)
	}
	from, to := strings.TrimSpace(before.Stdout), strings.TrimSpace(after.Stdout)
	if from == to {
		return pulled{name: name, status: "unchanged"}
	}
	diff := git(b, dir, false, "diff", "--name-only", from, to, "--", config.RecipesFolder+"/")
	if diff.Returncode != 0 {
		return failed(diff)
	}
	var recipes []string
	for _, path := range strings.Split(strings.TrimSpace(diff.Stdout), "\n") {
		parts := strings.Split(path, "/")
		if len(parts) > 2 && !slices.Contains(recipes, parts[1]) {
			recipes = append(recipes, parts[1])
		}
	}
	slices.Sort(recipes)
	return pulled{name: name, status: "updated", recipes: recipes}
}

// removeCookbook deletes the cookbook args names: only the link when it's one. Without -f, it refuses one whose
// recipes something still uses, and one holding work that exists nowhere else.
func removeCookbook(args *Args, b *app.Barn) (int, error) {
	name := args.Cookbooks[0]
	if err := knownCookbook(b.Config, name); err != nil {
		return 1, err
	}
	dir := filepath.Join(b.Config.CookbooksDir, name)
	link := isLink(dir)
	if !args.Force {
		users, err := cookbookUsers(b, name)
		if err != nil {
			return 1, err
		}
		if len(users) > 0 {
			return 1, errs.New("E018", name, "in use: "+andList(users)+"; -f removes it anyway")
		}
		if !link {
			if unsaved := unsavedWork(b, dir); unsaved != "" {
				return 1, errs.New("E018", name, unsaved)
			}
		}
	}
	if link {
		target, _ := os.Readlink(dir)
		if !filepath.IsAbs(target) {
			target = filepath.Join(b.Config.CookbooksDir, target)
		}
		if err := os.Remove(dir); err != nil {
			return 1, errs.New("E018", name, err.Error())
		}
		return Reply(args, model.NewDict("removed", name, "path", dir, "link", target),
			fmt.Sprintf("Removed the link %s. Its folder %s stays.", name, target)), nil
	}
	if err := os.RemoveAll(dir); err != nil {
		return 1, errs.New("E018", name, err.Error())
	}
	return Reply(args, model.NewDict("removed", name, "path", dir), "Removed "+name+"."), nil
}

// cookbookUsers is what still uses the recipes of the cookbook name: the config's recipes, the includes of the
// recipes outside it and the picks that tasks to do or in progress remember. Each would fail once it's gone.
func cookbookUsers(b *app.Barn, name string) ([]string, error) {
	cfg, prefix := b.Config, name+"/"
	var out []string
	for _, r := range cfg.Recipes {
		if strings.HasPrefix(r, prefix) {
			out = append(out, "your config lists "+r)
		}
	}
	for _, found := range cfg.FoundRecipes() {
		if strings.HasPrefix(found, prefix) {
			continue
		}
		r, err := cfg.LoadRecipe(found, "barn cookbook rm")
		if err != nil {
			continue
		}
		for _, include := range r.Includes {
			if strings.HasPrefix(include, prefix) {
				out = append(out, "recipe "+found+" includes "+include)
			}
		}
	}
	tasks, err := b.Store.List([]model.Status{model.Todo, model.InProgress})
	if err != nil {
		return nil, err
	}
	for _, task := range tasks {
		for _, r := range task.State.Recipes {
			if strings.HasPrefix(r, prefix) {
				out = append(out, "task "+task.Name+" picked "+r)
			}
		}
	}
	return out, nil
}

// unsavedWork is why deleting the cookbook folder dir would lose work, or "": it isn't a repo, so it may be the
// only copy, or it has changes, a stash or commits that no remote has.
func unsavedWork(b *app.Barn, dir string) string {
	const notRepo = "isn't a git repo, so it may be your only copy; -f deletes it anyway"
	if _, err := os.Lstat(filepath.Join(dir, ".git")); err != nil {
		return notRepo
	}
	if c, own := repoTop(b, dir); c.Returncode != 0 {
		return "git can't read it: " + gitReason(c) + "; -f deletes it anyway"
	} else if !own {
		return notRepo
	}
	// ls-files -v marks a file flagged assume-unchanged in lowercase and one flagged skip-worktree with S: git
	// status shows neither one's changes.
	files := git(b, dir, false, "ls-files", "-v")
	if files.Returncode != 0 {
		return "git can't read it: " + gitReason(files) + "; -f deletes it anyway"
	}
	for _, line := range strings.Split(files.Stdout, "\n") {
		if line != "" && (unicode.IsLower(rune(line[0])) || line[0] == 'S') {
			return "has files that git status hides; -f deletes them anyway"
		}
	}
	for _, check := range []struct {
		args []string
		has  string
	}{
		{[]string{"status", "--porcelain", "--untracked-files=all", "--ignore-submodules=none"}, "changes that aren't committed"},
		{[]string{"stash", "list"}, "stashed changes"},
		// Every ref and HEAD, so a commit on a detached HEAD or only under a tag counts. A tag fetched with the
		// repo that no branch holds counts too, which only means -f.
		{[]string{"log", "--all", "--not", "--remotes", "--oneline"}, "commits that aren't pushed"},
	} {
		c := git(b, dir, false, check.args...)
		if c.Returncode != 0 {
			return "git can't read it: " + gitReason(c) + "; -f deletes it anyway"
		}
		if strings.TrimSpace(c.Stdout) != "" {
			return "has " + check.has + "; -f deletes them anyway"
		}
	}
	return ""
}

// repoTop runs git rev-parse --show-toplevel in dir: c is that run, and own tells whether dir is the top of the repo
// git found, rather than a folder inside a repo around it.
func repoTop(b *app.Barn, dir string) (c run.Completed, own bool) {
	c = git(b, dir, false, "rev-parse", "--show-toplevel")
	if c.Returncode != 0 {
		return c, false
	}
	top, err := os.Stat(strings.TrimSpace(c.Stdout))
	here, err2 := os.Stat(dir)
	return c, err == nil && err2 == nil && os.SameFile(top, here)
}

// knownCookbook is nil for the name of a folder or a link in the cookbooks folder, else E018 saying why not.
func knownCookbook(cfg *config.Config, name string) error {
	if !config.IsCookbookName(name) {
		return errs.New("E018", name, cookbookNameRule)
	}
	info, err := os.Lstat(filepath.Join(cfg.CookbooksDir, name))
	if err != nil || !info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
		return errs.New("E018", name, "there's no such cookbook"+errs.DidYouMean(name, cfg.Cookbooks()))
	}
	return nil
}

func isLink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

// git runs git in dir and captures its output. terminal keeps Barn's terminal, so git can ask for a password there.
func git(b *app.Barn, dir string, terminal bool, args ...string) run.Completed {
	return b.Runner.Run(append([]string{"git"}, args...), run.Options{Cwd: dir, Terminal: terminal, Env: gitEnv(b.Config.CookbooksDir)})
}

// gitLocation are git's variables that point it at a repo other than the one in its folder, which yadm, vcsh and
// git's own hooks set: git rev-parse --local-env-vars, but for the ones that only carry settings.
var gitLocation = []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_IMPLICIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY",
	"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_COMMON_DIR", "GIT_PREFIX", "GIT_INTERNAL_SUPER_PREFIX", "GIT_SHALLOW_FILE",
	"GIT_GRAFT_FILE", "GIT_NO_REPLACE_OBJECTS", "GIT_REPLACE_REF_BASE"}

// gitEnv keeps git on the cookbook's own repo: without gitLocation, and never looking above the cookbooks folder,
// so a cookbook with a broken .git fails instead of reaching a repo that holds the folder.
func gitEnv(books string) map[string]*string {
	if abs, err := filepath.Abs(books); err == nil {
		books = abs
	}
	env := map[string]*string{"GIT_CEILING_DIRECTORIES": &books}
	for _, name := range gitLocation {
		env[name] = nil
	}
	return env
}

// gitReason is why git failed: its first fatal: or error: line, else its first line that isn't a hint, without a
// trailing colon.
func gitReason(c run.Completed) string {
	first := ""
	for _, line := range strings.Split(c.Stderr+"\n"+c.Stdout, "\n") {
		line = strings.TrimSpace(line)
		for _, prefix := range []string{"fatal: ", "error: "} {
			if strings.HasPrefix(line, prefix) {
				return strings.TrimSuffix(strings.TrimPrefix(line, prefix), ":")
			}
		}
		if first == "" && line != "" && !strings.HasPrefix(line, "hint: ") {
			first = line
		}
	}
	if first == "" {
		return fmt.Sprintf("git exited with %d", c.Returncode)
	}
	return strings.TrimSuffix(first, ":")
}

// stringList is items as a JSON list.
func stringList(items []string) []any {
	out := make([]any, len(items))
	for i, s := range items {
		out[i] = s
	}
	return out
}
