package claudecode

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	mkdirs(t, plain, deep, filepath.Join(repo, ".git", "modules", "lib"))
	writeFile(t, filepath.Join(repo, ".git", "worktrees", "wt", "commondir"), "../..\n")
	writeFile(t, filepath.Join(wt, ".git"), "gitdir: "+filepath.Join(repo, ".git", "worktrees", "wt")+"\n")
	writeFile(t, filepath.Join(sub, ".git"), "gitdir: ../../.git/modules/lib\n")
	writeFile(t, filepath.Join(bare, "worktrees", "bare-wt", "commondir"), "../..\n")
	writeFile(t, filepath.Join(bareWT, ".git"), "gitdir: "+filepath.Join(bare, "worktrees", "bare-wt")+"\n")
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
	for _, folder := range []string{e.home, filepath.Dir(e.home), "/"} {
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
