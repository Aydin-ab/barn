package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// Cookbook is barn cookbook add, update and remove. Each runs the user's own git, so a private repo works as it
// does with git itself. None changes the config: a recipe applies only once the config lists it or a command picks it.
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
	case "check":
		return checkCookbook(args, b)
	}
	return removeCookbook(args, b)
}

// checkCookbook is barn cookbook check [<folder>] [<name>]: each recipe and view in a cookbook folder, checked as a
// new user's Barn would load them, before the cookbook is shared. It installs nothing, and leaves out your own
// recipes, views and inputs. The cookbook is named <name>, or after its folder, and its includes still find your
// installed cookbooks.
func checkCookbook(args *Args, b *app.Barn) (int, error) {
	folder := args.Folder
	if folder == "" {
		folder = "."
	}
	abs, err := filepath.Abs(expandUser(folder))
	if err != nil {
		return 1, err
	}
	name := filepath.Base(abs)
	if len(args.Cookbooks) > 0 {
		name = args.Cookbooks[0]
	}
	switch {
	case !isDir(abs):
		return 1, errs.New("E018", name, "no folder "+abs)
	case !config.IsCookbookName(name):
		return 1, errs.New("E018", name, cookbookNameRule+". Give one: barn cookbook check "+folder+" <name>")
	case !isDir(filepath.Join(abs, config.RecipesFolder)) && !isDir(filepath.Join(abs, config.ViewsFolder)):
		return 1, errs.New("E018", name, "has no recipes or views folder")
	}
	scratch, err := os.MkdirTemp("", "barn-cookbook-check-")
	if err != nil {
		return 1, err
	}
	defer os.RemoveAll(scratch)
	books, own, views := filepath.Join(scratch, "cookbooks"), filepath.Join(scratch, "recipes"), filepath.Join(scratch, "views")
	for _, dir := range []string{books, own, views} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			return 1, err
		}
	}
	installed, err := filepath.Abs(b.Config.CookbooksDir)
	if err != nil {
		return 1, err
	}
	for _, other := range b.Config.Cookbooks() {
		if other != name {
			_ = os.Symlink(filepath.Join(installed, other), filepath.Join(books, other))
		}
	}
	if err := os.Symlink(abs, filepath.Join(books, name)); err != nil {
		return 1, err
	}
	cfg := b.Config.Isolated(abs, own, views, books)
	checks := skippedChecks(abs, name, config.RecipesFolder, config.RecipeFile, "recipe")
	var warnings []string
	for _, r := range cfg.CookbookRecipes(name) {
		full := name + "/" + r
		recipe, err := cfg.LoadRecipe(full, "the cookbook")
		if err != nil {
			checks = append(checks, check("recipe "+full, false, errMessage(err)))
			continue
		}
		checks = append(checks, loadedRecipeChecks(cfg, full)...)
		warnings = append(warnings, sharedWarnings("recipe "+full, recipe.Dir, recipe.Description, "barn recipe list shows")...)
	}
	checks = append(checks, skippedChecks(abs, name, config.ViewsFolder, config.ViewFile, "view")...)
	for _, v := range cfg.CookbookViews(name) {
		full := name + "/" + v
		view, loaded := viewLoadChecks(cfg, full, "the cookbook")
		checks = append(checks, loaded...)
		if view != nil {
			warnings = append(warnings, sharedWarnings("view "+full, view.Dir, view.Description, "tab completion shows")...)
		}
	}
	if len(checks) == 0 {
		return 1, errs.New("E018", name, "has no recipe or view in its recipes or views folder")
	}
	sep := string(filepath.Separator)
	real := strings.NewReplacer(filepath.Join(books, name)+sep, abs+sep, books+sep, installed+sep)
	for _, c := range checks {
		c.Set("detail", real.Replace(c.Get("detail").(string)))
	}
	for _, w := range warnings {
		errs.Warn(w)
	}
	return replyChecks(args, checks)
}

// skippedChecks fail each folder in the cookbook's folder (recipes/ or views/) that holds a file (recipe.toml or
// view.toml) but has a name Barn skips. A folder without that file isn't a recipe or view, so it's left alone.
func skippedChecks(cookbook, name, folder, file, what string) []*model.Dict {
	var checks []*model.Dict
	entries, _ := os.ReadDir(filepath.Join(cookbook, folder))
	for _, e := range entries {
		dir := filepath.Join(cookbook, folder, e.Name())
		if !config.IsRecipeName(e.Name()) && isDir(dir) && exists(filepath.Join(dir, file)) {
			checks = append(checks, check(what+" "+name+"/"+e.Name(), false,
				fmt.Sprintf("isn't a %s name (lowercase letters, digits and -), so it's skipped", what)))
		}
	}
	return checks
}

// sharedWarnings are what a recipe or view in dir lacks for the people it's shared with: a README, and a
// description, which shows says where it's shown.
func sharedWarnings(what, dir, description, shows string) []string {
	var out []string
	if !exists(filepath.Join(dir, "README.md")) {
		out = append(out, what+" has no README.md, which says what it does and needs")
	}
	if description == "" {
		out = append(out, what+" has no description, which "+shows)
	}
	return out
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
			problem += ". Give one: " + addWithName
		}
		return 1, errs.New("E018", name, problem)
	}
	dir := filepath.Join(cfg.CookbooksDir, name)
	if _, err := os.Lstat(dir); err == nil {
		return 1, errs.New("E018", name, "exists already. Give another name: "+addWithName)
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
	recipes, views := cfg.CookbookRecipes(name), cfg.CookbookViews(name)
	text := "Added " + name + ", which has no recipes."
	if len(recipes) > 0 {
		text = fmt.Sprintf("Added %s: %s.\nRead its README and install what it needs. barn recipe show %s/<recipe> shows what a recipe runs.",
			name, strings.Join(recipes, ", "), name)
	}
	if len(views) > 0 {
		text += "\nIts views: " + strings.Join(views, ", ") + "."
	}
	return Reply(args, model.NewDict("name", name, "path", dir, "recipes", stringList(recipes), "views", stringList(views)), text), nil
}

// repoName is the name a cookbook gets after its repo: the repo's last path part, without .git.
func repoName(repo string) string {
	name := strings.TrimSuffix(strings.TrimRight(repo, "/"), "/.git")
	if i := strings.LastIndexAny(name, "/:"); i >= 0 {
		name = name[i+1:]
	}
	return strings.TrimSuffix(name, ".git")
}

// updateCookbooks pulls each cookbook args names, or every one. A failure prints an error on stderr, as in barn
// restore, and sets the exit code to 1. The rest go on.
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
	views                []string    // the views it changed, added or removed
	err                  *errs.Error // why it failed
}

func (p pulled) line() string {
	switch {
	case p.status == "updated":
		var changed []string
		if len(p.recipes) > 0 {
			changed = append(changed, "recipes changed: "+strings.Join(p.recipes, ", "))
		}
		if len(p.views) > 0 {
			changed = append(changed, "views changed: "+strings.Join(p.views, ", "))
		}
		if len(changed) == 0 {
			return p.name + ": updated"
		}
		return p.name + ": updated, " + strings.Join(changed, "; ")
	case p.status == "unchanged":
		return p.name + ": up to date"
	}
	return p.name + ": skipped, " + p.reason
}

func (p pulled) data() *model.Dict {
	d := model.NewDict("name", p.name, "status", p.status)
	if p.status == "updated" {
		d.Set("recipes", stringList(p.recipes))
		d.Set("views", stringList(p.views))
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
	diff := git(b, dir, false, "diff", "--name-only", from, to, "--", config.RecipesFolder+"/", config.ViewsFolder+"/")
	if diff.Returncode != 0 {
		return failed(diff)
	}
	changed := map[string][]string{}
	for _, path := range strings.Split(strings.TrimSpace(diff.Stdout), "\n") {
		parts := strings.Split(path, "/")
		if len(parts) > 2 && !slices.Contains(changed[parts[0]], parts[1]) {
			changed[parts[0]] = append(changed[parts[0]], parts[1])
		}
	}
	recipes, views := changed[config.RecipesFolder], changed[config.ViewsFolder]
	slices.Sort(recipes)
	slices.Sort(views)
	return pulled{name: name, status: "updated", recipes: recipes, views: views}
}

// removeCookbook deletes the cookbook args names as it is, edits in it included, or only the link when it's one.
// Without -f, it refuses one whose recipes something still uses.
func removeCookbook(args *Args, b *app.Barn) (int, error) {
	name := args.Cookbooks[0]
	if err := knownCookbook(b.Config, name); err != nil {
		return 1, err
	}
	if !args.Force {
		users, err := cookbookUsers(b, name)
		if err != nil {
			return 1, err
		}
		if len(users) > 0 {
			return 1, errs.New("E018", name, "in use: "+andList(users)+" (-f removes it anyway)")
		}
	}
	dir := filepath.Join(b.Config.CookbooksDir, name)
	if isLink(dir) {
		target, _ := os.Readlink(dir)
		if !filepath.IsAbs(target) {
			target = filepath.Join(b.Config.CookbooksDir, target)
		}
		if err := os.Remove(dir); err != nil {
			return 1, errs.New("E018", name, err.Error())
		}
		return Reply(args, model.NewDict("name", name, "path", dir, "target", target),
			fmt.Sprintf("Removed the link %s. Its folder %s stays.", name, target)), nil
	}
	if err := os.RemoveAll(dir); err != nil {
		return 1, errs.New("E018", name, err.Error())
	}
	return Reply(args, model.NewDict("name", name, "path", dir), "Removed "+name+"."), nil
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
	if strings.HasPrefix(cfg.DefaultView, prefix) {
		out = append(out, "your config's default_view is "+cfg.DefaultView)
	}
	for _, found := range cfg.FoundRecipes() {
		if strings.HasPrefix(found, prefix) {
			continue
		}
		r, err := cfg.LoadRecipe(found, "barn cookbook remove")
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
		return errs.New("E018", name, "no such cookbook"+errs.DidYouMean(name, cfg.Cookbooks()))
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
