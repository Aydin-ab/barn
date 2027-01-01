package claudecode

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func mkdirs(t *testing.T, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// gitRepo makes a main checkout at dir, with a .git folder git would accept.
func gitRepo(t *testing.T, dir string) {
	t.Helper()
	mkdirs(t, filepath.Join(dir, ".git", "objects"), filepath.Join(dir, ".git", "refs"))
	writeFile(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n")
}

// gitWorktree links a worktree at wt to the git dir common, as git worktree add does.
func gitWorktree(t *testing.T, common, wt, name string) {
	t.Helper()
	gitDir := filepath.Join(common, "worktrees", name)
	writeFile(t, filepath.Join(gitDir, "HEAD"), "ref: refs/heads/"+name+"\n")
	writeFile(t, filepath.Join(gitDir, "commondir"), "../..\n")
	writeFile(t, filepath.Join(gitDir, "gitdir"), filepath.Join(wt, ".git")+"\n")
	writeFile(t, filepath.Join(wt, ".git"), "gitdir: "+gitDir+"\n")
}

func TestTrustKey(t *testing.T) {
	root := resolve(t.TempDir())
	plain := filepath.Join(root, "plain", "sub")
	repo := filepath.Join(root, "repo")
	deep := filepath.Join(repo, "src", "deep")
	wt := filepath.Join(root, "wt")
	sub := filepath.Join(repo, "vendor", "lib")
	bare := filepath.Join(root, "bare.git")
	bareWT := filepath.Join(root, "bare-wt")
	link := filepath.Join(root, "link")
	mkdirs(t, plain, deep, filepath.Join(bare, "objects"))
	gitRepo(t, repo)
	gitWorktree(t, filepath.Join(repo, ".git"), wt, "wt")
	mkdirs(t, filepath.Join(repo, ".git", "modules", "lib", "objects"))
	writeFile(t, filepath.Join(repo, ".git", "modules", "lib", "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(sub, ".git"), "gitdir: ../../.git/modules/lib\n")
	writeFile(t, filepath.Join(bare, "HEAD"), "ref: refs/heads/main\n")
	gitWorktree(t, bare, bareWT, "bare-wt")
	if err := os.Symlink(wt, link); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, folder, want string }{
		{"outside a repository", plain, plain},
		{"a repository's root", repo, repo},
		{"inside a repository", deep, repo},
		{"a worktree", wt, repo},
		{"a submodule", sub, sub},
		{"a bare repository's worktree", bareWT, bareWT},
		{"a link to a worktree", link, repo},
	} {
		if got := trustKey(c.folder); got != c.want {
			t.Errorf("%s: trustKey(%s) = %s, want %s", c.name, c.folder, got, c.want)
		}
	}
}

// A .git file or folder git wouldn't accept never makes Barn trust a folder other than the session's own.
func TestTrustKeyIgnoresAForgedGit(t *testing.T) {
	root := resolve(t.TempDir())
	target := filepath.Join(root, "target")
	gitRepo(t, target)

	redirected := filepath.Join(root, "redirected", "sub")
	mkdirs(t, redirected)
	writeFile(t, filepath.Join(root, "redirected", ".git"), "gitdir: .x\n")
	writeFile(t, filepath.Join(root, "redirected", ".x", "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(root, "redirected", ".x", "commondir"), filepath.Join(target, ".git")+"\n")

	borrowed := filepath.Join(root, "borrowed")
	gitWorktree(t, filepath.Join(target, ".git"), filepath.Join(root, "real-wt"), "real-wt")
	writeFile(t, filepath.Join(borrowed, ".git"), "gitdir: "+filepath.Join(target, ".git", "worktrees", "real-wt")+"\n")

	selfMade := filepath.Join(root, "self-made")
	writeFile(t, filepath.Join(selfMade, ".git"), "gitdir: .x\n")
	writeFile(t, filepath.Join(selfMade, ".x", "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(selfMade, ".x", "commondir"), filepath.Join(target, ".git")+"\n")
	writeFile(t, filepath.Join(selfMade, ".x", "gitdir"), filepath.Join(selfMade, ".git")+"\n")

	linked := filepath.Join(root, "linked")
	mkdirs(t, linked)
	if err := os.Symlink(filepath.Join(root, "real-wt", ".git"), filepath.Join(linked, ".git")); err != nil {
		t.Fatal(err)
	}

	dangling := filepath.Join(root, "dangling")
	writeFile(t, filepath.Join(dangling, ".git"), "gitdir: /nowhere/at/all\n")

	hollow := filepath.Join(root, "hollow", "task")
	mkdirs(t, hollow, filepath.Join(root, "hollow", ".git"))

	for _, c := range []struct{ name, folder string }{
		{"a .git file whose commondir points at another repository", redirected},
		{"a .git file borrowing another worktree's git dir", borrowed},
		{"a .git file with its own back-pointer and another repository's commondir", selfMade},
		{"a .git that links to another worktree's .git", linked},
		{"a .git file pointing nowhere", dangling},
		{"an empty .git folder above", hollow},
	} {
		if got := trustKey(c.folder); got != c.folder {
			t.Errorf("%s: trustKey(%s) = %s, want the folder itself", c.name, c.folder, got)
		}
	}
}

// caseInsensitive tells whether dir's disk finds a name spelled in another case, as macOS's usually does.
func caseInsensitive(t *testing.T, dir string) bool {
	t.Helper()
	writeFile(t, filepath.Join(dir, "probe"), "")
	_, err := os.Stat(filepath.Join(dir, "PROBE"))
	return err == nil
}

func TestTrustKeyUsesTheCaseOnDisk(t *testing.T) {
	root := resolve(t.TempDir())
	if !caseInsensitive(t, root) {
		t.Skip("the disk tells names apart by case")
	}
	plain := filepath.Join(root, "Plain")
	repo := filepath.Join(root, "Repo")
	mkdirs(t, plain, filepath.Join(repo, "Src"))
	gitRepo(t, repo)
	for typed, want := range map[string]string{
		filepath.Join(root, "plain"):       plain,
		filepath.Join(root, "repo", "src"): repo,
	} {
		if got := trustKey(typed); got != want {
			t.Errorf("trustKey(%s) = %s, want %s", typed, got, want)
		}
	}
}

func TestWithTrust(t *testing.T) {
	entry := func(trusted string) string {
		return `{
  "numStartups": 12345678901234567890,
  "projects": {
    "/a": {
      "allowedTools": [],
      "hasTrustDialogAccepted": ` + trusted + `,
      "history": {}
    }
  },
  "tips": "<é> & é \ud83d \"q\""
}`
	}
	for _, c := range []struct {
		name, key, in, want string
		changed             bool
	}{
		{"adds the folder and keeps every other byte", "/b", entry("false"), `{
  "numStartups": 12345678901234567890,
  "projects": {
    "/a": {
      "allowedTools": [],
      "hasTrustDialogAccepted": false,
      "history": {}
    },
    "/b": {
      "hasTrustDialogAccepted": true
    }
  },
  "tips": "<é> & é \ud83d \"q\""
}`, true},
		{"trusts a folder it already lists, in place", "/a", entry("false"), entry("true"), true},
		{"leaves a trusted folder alone", "/a", entry("true"), entry("true"), false},
		{"adds the projects last when there are none", "/b", `{"a": [1, 2]}`, `{
  "a": [
    1,
    2
  ],
  "projects": {
    "/b": {
      "hasTrustDialogAccepted": true
    }
  }
}`, true},
		{"keeps a final newline", "/b", "{}\n", "{\n  \"projects\": {\n    \"/b\": {\n      \"hasTrustDialogAccepted\": true\n    }\n  }\n}\n", true},
		{"changes the last of a repeated key, which is the one Claude Code reads", "/b",
			`{"projects": {}, "projects": {"/b": {"hasTrustDialogAccepted": false}}}`, `{
  "projects": {},
  "projects": {
    "/b": {
      "hasTrustDialogAccepted": true
    }
  }
}`, true},
	} {
		out, changed, err := withTrust([]byte(c.in), c.key)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if string(out) != c.want || changed != c.changed {
			t.Errorf("%s: changed %v, got\n%s\nwant\n%s", c.name, changed, out, c.want)
		}
	}
}

func TestWithTrustRefusesWhatIsNotAConfig(t *testing.T) {
	for _, in := range []string{"", "[]", "{", "{} {}", `{"projects": null}`, `{"projects": {"/b": 3}}`, "not json"} {
		if out, _, err := withTrust([]byte(in), "/b"); err == nil {
			t.Errorf("withTrust(%q) = %q, want an error", in, out)
		}
	}
}

func TestConfigFile(t *testing.T) {
	e := setup(t)
	if got, want := configFile(e.def.ConfigDir), filepath.Join(e.home, ".claude.json"); got != want {
		t.Errorf("default sign-in: %s, want %s", got, want)
	}
	if got, want := configFile(e.second.ConfigDir), filepath.Join(e.second.ConfigDir, ".claude.json"); got != want {
		t.Errorf("other sign-in: %s, want %s", got, want)
	}
}

func trusted(t *testing.T, config, folder string) bool {
	t.Helper()
	d, err := model.LoadsDict(readFile(t, config))
	if err != nil {
		t.Fatal(err)
	}
	projects, _ := d.Get("projects").(*model.Dict)
	if projects == nil {
		return false
	}
	entry, _ := projects.Get(trustKey(folder)).(*model.Dict)
	return entry != nil && entry.Get("hasTrustDialogAccepted") == true
}

func TestMarkTrustedWritesEachAccountsConfig(t *testing.T) {
	e := setup(t)
	folder := filepath.Join(e.tmp, "work")
	mkdirs(t, folder)
	for _, account := range []model.Account{e.def, e.second} {
		config := configFile(account.ConfigDir)
		writeFile(t, config, `{"projects": {}}`)
		if err := markTrusted(account.ConfigDir, folder); err != nil {
			t.Fatal(err)
		}
		if !trusted(t, config, folder) {
			t.Errorf("%s: %s not trusted in\n%s", account.Name, folder, readFile(t, config))
		}
		if info, err := os.Stat(config); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s: mode %v %v, want 0600", account.Name, info.Mode().Perm(), err)
		}
	}
}

func TestMarkTrustedWritesThroughALink(t *testing.T) {
	e := setup(t)
	folder := filepath.Join(e.tmp, "work")
	mkdirs(t, folder)
	target := filepath.Join(e.home, "dotfiles", "claude.json")
	writeFile(t, target, "{}")
	link := filepath.Join(e.home, ".claude.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := markTrusted(e.def.ConfigDir, folder); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link was replaced: %v %v", info.Mode(), err)
	}
	if !trusted(t, target, folder) {
		t.Errorf("not trusted in the link's target:\n%s", readFile(t, target))
	}
}

func TestMarkTrustedLeavesAMissingConfigAlone(t *testing.T) {
	e := setup(t)
	if err := markTrusted(e.def.ConfigDir, e.tmp); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(configFile(e.def.ConfigDir)); !os.IsNotExist(err) {
		t.Errorf("a config appeared: %v", err)
	}
}

func TestMarkTrustedNeverTrustsHomeOrAbove(t *testing.T) {
	e := setup(t)
	config := configFile(e.def.ConfigDir)
	writeFile(t, config, "{}")
	folders := []string{e.home, filepath.Dir(e.home), "/"}
	if caseInsensitive(t, e.tmp) {
		folders = append(folders, strings.ToUpper(e.home))
	}
	for _, folder := range folders {
		if err := markTrusted(e.def.ConfigDir, folder); err != nil {
			t.Fatal(err)
		}
		if got := readFile(t, config); got != "{}" {
			t.Errorf("%s was trusted:\n%s", folder, got)
		}
	}
}

func TestMarkTrustedWaitsOutAHalfWrittenConfig(t *testing.T) {
	e := setup(t)
	config := configFile(e.def.ConfigDir)
	writeFile(t, config, `{"projects": {`)
	old := sleep
	defer func() { sleep = old }()
	sleep = func(time.Duration) { writeFile(t, config, `{"projects": {}}`) }
	if err := markTrusted(e.def.ConfigDir, e.tmp); err != nil {
		t.Fatal(err)
	}
	if !trusted(t, config, e.tmp) {
		t.Errorf("not trusted:\n%s", readFile(t, config))
	}
}

func TestMarkTrustedGivesUpOnAConfigThatIsNotJSON(t *testing.T) {
	e := setup(t)
	config := configFile(e.def.ConfigDir)
	writeFile(t, config, "not json")
	old := sleep
	defer func() { sleep = old }()
	sleep = func(time.Duration) {}
	err := markTrusted(e.def.ConfigDir, e.tmp)
	if err == nil || !strings.Contains(err.Error(), config) {
		t.Errorf("got %v, want an error naming %s", err, config)
	}
	if got := readFile(t, config); got != "not json" {
		t.Errorf("the config changed: %q", got)
	}
}

// trustCheckRunner asserts the folder is already trusted whenever claude --bg runs in it.
type trustCheckRunner struct {
	*run.ScriptedRunner
	t      *testing.T
	config string
}

func (r trustCheckRunner) Run(argv []string, opts run.Options) run.Completed {
	if len(argv) > 1 && argv[1] == "--bg" && !trusted(r.t, r.config, opts.Cwd) {
		r.t.Errorf("claude --bg ran before %s was trusted", opts.Cwd)
	}
	return r.ScriptedRunner.Run(argv, opts)
}

func TestLaunchTrustsTheFolderFirst(t *testing.T) {
	e := setup(t)
	config := configFile(e.def.ConfigDir)
	writeFile(t, config, "{}")
	runner := trustCheckRunner{&run.ScriptedRunner{Script: launchScript(t, "bg_launch_stdout")}, t, config}
	cc := New(map[string]any{}, runner, filepath.Join(e.tmp, "state"))
	folder := filepath.Join(e.tmp, "work")
	mkdirs(t, folder)
	if _, err := cc.Launch(model.LaunchSpec{Account: e.def, Folder: folder, Prompt: "p", Name: "n"}); err != nil {
		t.Fatal(err)
	}
}

func TestResumeTrustsTheFolderFirst(t *testing.T) {
	e := setup(t)
	config := configFile(e.second.ConfigDir)
	writeFile(t, config, "{}")
	script := launchScript(t, "bg_launch_stdout")
	script["claude agents --json"] = ok("[]")
	runner := trustCheckRunner{&run.ScriptedRunner{Script: script}, t, config}
	cc := New(map[string]any{}, runner, filepath.Join(e.tmp, "state"))
	_, err := cc.Resume(
		model.SessionRef{Harness: "claude-code", Account: "second", ID: "46457969", Extra: model.NewDict("session_id", sessionID)},
		model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "p", Name: "n"},
	)
	if err != nil {
		t.Fatal(err)
	}
}

func TestLaunchRefusedSaysWhyBarnCouldNotTrust(t *testing.T) {
	e := setup(t)
	writeFile(t, configFile(e.second.ConfigDir), "not json")
	old := sleep
	defer func() { sleep = old }()
	sleep = func(time.Duration) {}
	cc, _ := adapter(map[string][]run.Completed{"claude --bg": fail("", fixture(t, "bg_untrusted_stderr"), 1)}, e)
	_, err := cc.Launch(model.LaunchSpec{Account: e.second, Folder: e.tmp, Prompt: "p", Name: "n"})
	barnError(t, err, "E014", untrusted+" Barn couldn't mark it trusted: "+
		configFile(e.second.ConfigDir)+" isn't JSON: not a JSON object")
}

func TestMarkTrustedKeepsTheFilesMode(t *testing.T) {
	e := setup(t)
	config := configFile(e.def.ConfigDir)
	writeFile(t, config, "{}")
	if err := os.Chmod(config, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := markTrusted(e.def.ConfigDir, e.tmp); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(config); err != nil || info.Mode().Perm() != 0o644 {
		t.Errorf("mode %v %v, want 0644", info.Mode().Perm(), err)
	}
}

// A Claude Code save that lands while Barn writes is kept: Barn starts over from it instead of writing over it.
func TestMarkTrustedKeepsASaveThatLandsMidWrite(t *testing.T) {
	e := setup(t)
	config := configFile(e.def.ConfigDir)
	writeFile(t, config, `{"projects": {}}`)
	old := beforeSwap
	defer func() { beforeSwap = old }()
	saves := 0
	beforeSwap = func() {
		if saves++; saves == 1 {
			writeFile(t, config, `{"mcpServers": {"docs": {}}, "projects": {}}`)
		}
	}
	if err := markTrusted(e.def.ConfigDir, e.tmp); err != nil {
		t.Fatal(err)
	}
	got := readFile(t, config)
	if !trusted(t, config, e.tmp) || !strings.Contains(got, `"docs"`) {
		t.Errorf("lost the save or the mark:\n%s", got)
	}
}

// heldLock makes the lock folder Claude Code holds while it saves, last touched at the time given.
func heldLock(t *testing.T, lock string, at time.Time) {
	t.Helper()
	mkdirs(t, lock)
	if err := os.Chtimes(lock, at, at); err != nil {
		t.Fatal(err)
	}
}

func TestMarkTrustedWaitsForClaudeCodesLock(t *testing.T) {
	e := setup(t)
	config := configFile(e.def.ConfigDir)
	writeFile(t, config, "{}")
	lock := config + ".lock"
	heldLock(t, lock, clock.Now())
	old := sleep
	defer func() { sleep = old }()
	sleep = func(time.Duration) { os.Remove(lock) }
	if err := markTrusted(e.def.ConfigDir, e.tmp); err != nil {
		t.Fatal(err)
	}
	if !trusted(t, config, e.tmp) {
		t.Errorf("not trusted:\n%s", readFile(t, config))
	}
	if _, err := os.Stat(lock); !os.IsNotExist(err) {
		t.Errorf("the lock is still there: %v", err)
	}
}

func TestMarkTrustedGivesUpOnALockThatStays(t *testing.T) {
	e := setup(t)
	config := configFile(e.def.ConfigDir)
	writeFile(t, config, "{}")
	lock := config + ".lock"
	heldLock(t, lock, clock.Now())
	old := sleep
	defer func() { sleep = old }()
	sleep = func(time.Duration) {}
	err := markTrusted(e.def.ConfigDir, e.tmp)
	if err == nil || !strings.Contains(err.Error(), "locked") {
		t.Errorf("got %v, want a locked error", err)
	}
	if got := readFile(t, config); got != "{}" {
		t.Errorf("the config changed: %q", got)
	}
	if _, err := os.Stat(lock); err != nil {
		t.Errorf("Barn removed a lock it didn't take: %v", err)
	}
}

func TestMarkTrustedAtOnceKeepsEveryMark(t *testing.T) {
	e := setup(t)
	config := configFile(e.def.ConfigDir)
	writeFile(t, config, "{}")
	var folders []string
	for i := range 8 {
		folders = append(folders, filepath.Join(e.tmp, "task-"+strconv.Itoa(i)))
	}
	mkdirs(t, folders...)
	errs := make(chan error, len(folders))
	for _, folder := range folders {
		go func() { errs <- markTrusted(e.def.ConfigDir, folder) }()
	}
	for range folders {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	for _, folder := range folders {
		if !trusted(t, config, folder) {
			t.Errorf("%s lost its mark", folder)
		}
	}
}

// With $HOME spelled in another case than on disk, the home folder is still never trusted.
func TestMarkTrustedKnowsHomeInAnyCase(t *testing.T) {
	e := setup(t)
	if !caseInsensitive(t, e.tmp) {
		t.Skip("the disk tells names apart by case")
	}
	config := configFile(e.second.ConfigDir)
	writeFile(t, config, "{}")
	t.Setenv("HOME", strings.ToUpper(e.home))
	if err := markTrusted(e.second.ConfigDir, e.home); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, config); got != "{}" {
		t.Errorf("home was trusted:\n%s", got)
	}
}

// A lock no save has touched for a minute was left by one that never finished, so Barn goes ahead, and leaves
// the lock for Claude Code's own lock library to clear.
func TestMarkTrustedGoesPastAnAbandonedLock(t *testing.T) {
	e := setup(t)
	config := configFile(e.def.ConfigDir)
	writeFile(t, config, "{}")
	lock := config + ".lock"
	heldLock(t, lock, clock.Now().Add(-time.Minute))
	old := sleep
	defer func() { sleep = old }()
	waits := 0
	sleep = func(time.Duration) { waits++ }
	if err := markTrusted(e.def.ConfigDir, e.tmp); err != nil {
		t.Fatal(err)
	}
	if !trusted(t, config, e.tmp) || waits > 0 {
		t.Errorf("waited %d times, trusted %v", waits, trusted(t, config, e.tmp))
	}
	if _, err := os.Stat(lock); err != nil {
		t.Errorf("Barn removed a lock it didn't take: %v", err)
	}
}

// A folder that's already trusted needs no write, so a held lock doesn't hold up its launch.
func TestMarkTrustedSkipsTheLockWhenAlreadyTrusted(t *testing.T) {
	e := setup(t)
	config := configFile(e.def.ConfigDir)
	writeFile(t, config, "{}")
	if err := markTrusted(e.def.ConfigDir, e.tmp); err != nil {
		t.Fatal(err)
	}
	heldLock(t, config+".lock", clock.Now())
	old := sleep
	defer func() { sleep = old }()
	waits := 0
	sleep = func(time.Duration) { waits++ }
	if err := markTrusted(e.def.ConfigDir, e.tmp); err != nil || waits > 0 {
		t.Errorf("err %v after %d waits", err, waits)
	}
}

// Through a linked config, Barn takes the lock beside the file the link leads to, as Claude Code's lock
// library does.
func TestMarkTrustedLocksALinkedConfigsTarget(t *testing.T) {
	e := setup(t)
	target := filepath.Join(e.home, "dotfiles", "claude.json")
	writeFile(t, target, "{}")
	if err := os.Symlink(target, filepath.Join(e.home, ".claude.json")); err != nil {
		t.Fatal(err)
	}
	heldLock(t, target+".lock", clock.Now())
	old := sleep
	defer func() { sleep = old }()
	sleep = func(time.Duration) {}
	if err := markTrusted(e.def.ConfigDir, e.tmp); err == nil || !strings.Contains(err.Error(), "locked") {
		t.Errorf("got %v, want a locked error", err)
	}
}
