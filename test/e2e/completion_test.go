package e2e

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// tabWorld has a task to do, one in progress, a recipe, and a folder "work" to complete paths in.
func tabWorld(t *testing.T) *world {
	w := readyWorld(t)
	w.ok("new", "ship-release")
	w.ok("new", "fix-login")
	w.ok("start", "fix-login", "--no-open")
	w.write(filepath.Join(w.root, "recipes", "quick", "recipe.toml"), "description = \"Small fixes: fast\"\n")
	w.write(filepath.Join(w.home, "alt.toml"), "[accounts.fake]\nelsewhere = \"/b\"\n")
	w.write(filepath.Join(w.root, "work", "notes.txt"), "")
	w.write(filepath.Join(w.root, "work", "my dir", "x"), "")
	return w
}

// shell runs argv in the world's work folder, with barn on PATH. It skips the test when argv[0] isn't installed.
func (w *world) shell(argv ...string) string {
	w.t.Helper()
	if _, err := exec.LookPath(argv[0]); err != nil {
		w.t.Skip("needs " + argv[0])
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = append(w.env(), "TERM=dumb", "ZDOTDIR="+w.home, "XDG_DATA_HOME="+filepath.Join(w.home, ".local", "share"),
		"XDG_CACHE_HOME="+filepath.Join(w.home, ".cache"),
		"PATH="+filepath.Dir(barn)+string(os.PathListSeparator)+w.stubs+string(os.PathListSeparator)+path)
	cmd.Dir = filepath.Join(w.root, "work")
	out, err := cmd.CombinedOutput()
	if err != nil {
		w.t.Fatalf("%q: %v\n%s", argv, err, out)
	}
	return string(out)
}

func TestFishCompletion(t *testing.T) {
	w := tabWorld(t)
	for _, c := range []struct{ line, want string }{
		{`barn sta`, "start\tstarts a task\nstatus\tprints the dashboard\n"},
		{`barn show `, "fix-login\tin progress\nship-release\tto do\n"},
		{`barn show "fix`, "fix-login\tin progress\n"},
		{`barn switch fix-login fake:s`, "fake:second\t"},
		{`barn switch "fix-login" fake:s`, "fake:second\t"},
		{`barn new "two words" "" --sta`, "--start\tstart the task once it is created\n"},
		{`barn list --status=to`, "--status=todo\n"},
		{`barn list --status d`, "done\n"},
		{`barn start --recipe `, "quick\tSmall fixes: fast\n"},
		{`barn start x --work-dir `, "my dir/\tDirectory\n"},
		{`barn start x --work-dir=m`, "--work-dir=my dir/\tDirectory\n"},
		{`barn --config=n`, "--config=notes.txt\n"},
		{`barn start x -- no`, "notes.txt\n"},
		{`barn show x -- no`, ""},
		{`barn --config $HOME/alt.toml switch fix `, "fake:elsewhere\t/b\n"},
		{`barn --config="$HOME/alt.toml" switch fix `, "fake:elsewhere\t/b\n"},
		{`barn --config ~/alt.toml switch fix `, "fake:elsewhere\t/b\n"},
		{`barn config `, "-h\tshow this help message and exit\n--config\tuse this config file instead of BARN_CONFIG or the default path\n" +
			"--edit\topen the config in $EDITOR\n--help\tshow this help message and exit\n--json\tprint JSON for scripts\n--path\tprint the config file's path\n"},
		{`barn recipe `, "list\tlists every recipe with its description\nnew\tcreates a recipe\nshow\tshows what a recipe would run\n"},
		{`barn show zz`, ""},
		{`barn --config /nope show `, ""},
	} {
		got := w.shell("fish", "--no-config", "-c", "barn completion fish | source; complete -C $argv[1]", c.line)
		if got != c.want && !(strings.HasSuffix(c.want, "\t") && strings.HasPrefix(got, c.want) && strings.Count(got, "\n") == 1) {
			t.Errorf("%s: got %q, want %q", c.line, got, c.want)
		}
	}
}

func TestFishCompletionFromTheCompletionsFolder(t *testing.T) {
	w := tabWorld(t)
	_, script, _ := w.run("completion", "fish")
	w.write(filepath.Join(w.home, ".config", "fish", "completions", "barn.fish"), script)
	if got := w.shell("fish", "-c", `complete -C "barn show s"`); got != "ship-release\tto do\n" {
		t.Errorf("got %q", got)
	}
}

const compinit = "autoload -Uz compinit; compinit -D -u; "

// zshTabs types each line and a tab in a zsh that ran setup, and returns the lines it left and what it showed.
func (w *world) zshTabs(setup string, lines ...string) ([]string, string) {
	w.t.Helper()
	if _, err := exec.LookPath("zsh"); err != nil {
		w.t.Skip("needs zsh")
	}
	if exec.Command("zsh", "-f", "-c", "zmodload zsh/zpty").Run() != nil {
		w.t.Skip("needs zsh's zpty module")
	}
	out := filepath.Join(w.root, "tabs")
	screen := w.shell(append([]string{"zsh", "-f", filepath.Join(repo, "test", "e2e", "testdata", "tab.zsh"), setup, out}, lines...)...)
	left := strings.Split(strings.TrimSuffix(w.read(out), "\n"), "\n")
	return left[1:], screen
}

func TestZshCompletion(t *testing.T) {
	w := tabWorld(t)
	cases := [][2]string{
		{`barn sho`, `barn show `},
		{`barn show f`, `barn show fix-login `},
		{`barn show "shi`, `barn show "ship-release" `},
		{`barn switch fix-login f`, `barn switch fix-login fake:`},
		{`barn switch fix-login fake:s`, `barn switch fix-login fake:second `},
		{`barn switch 'fix-login' --no-open 'fake:s`, `barn switch 'fix-login' --no-open 'fake:second' `},
		{`barn start x --account=fake:s`, `barn start x --account=fake:second `},
		{`barn new "two words" "" --sta`, `barn new "two words" "" --start `},
		{`barn list --status=to`, `barn list --status=todo `},
		{`barn start --recipe q`, `barn start --recipe quick `},
		{`barn start x --work-dir m`, `barn start x --work-dir my\ dir/`},
		{`barn start x --work-dir=m`, `barn start x --work-dir=my\ dir/`},
		{`barn start x --work-dir `, `barn start x --work-dir my\ dir/`},
		{`barn --config no`, `barn --config notes.txt `},
		{`barn start x -- no`, `barn start x -- notes.txt `},
		{`barn show x -- no`, `barn show x -- no`},
		{`barn --config $HOME/alt.toml switch fix `, `barn --config $HOME/alt.toml switch fix fake:elsewhere `},
		{`barn --config="${HOME}/alt.toml" switch fix `, `barn --config="${HOME}/alt.toml" switch fix fake:elsewhere `},
		{`barn --config ~/alt.toml switch fix `, `barn --config ~/alt.toml switch fix fake:elsewhere `},
		{`barn show no`, `barn show no`},
		{`barn show `, `barn show `},
	}
	lines := make([]string, len(cases))
	for i, c := range cases {
		lines[i] = c[0]
	}
	got, screen := w.zshTabs(compinit+"source <(barn completion zsh)", lines...)
	for i, c := range cases {
		if i >= len(got) || got[i] != c[1] {
			t.Errorf("%s: got %q, want %q\n%s", c[0], got, c[1], screen)
			break
		}
	}
	if !strings.Contains(screen, "fix-login") || !strings.Contains(screen, "-- in progress") {
		t.Errorf("no descriptions in %q", screen)
	}
}

func TestZshCompletionFromAFolderOnFpath(t *testing.T) {
	w := tabWorld(t)
	_, script, _ := w.run("completion", "zsh")
	file := filepath.Join(w.root, "site-functions", "_barn")
	w.write(file, script)
	if out := w.shell("zsh", "-n", file); out != "" {
		t.Fatal(out)
	}
	got, screen := w.zshTabs(`fpath=("`+filepath.Dir(file)+`" $fpath); `+compinit, `barn show f`, `barn switch fix-login fake:s`)
	equal(t, got, []string{`barn show fix-login `, `barn switch fix-login fake:second `})
	if t.Failed() {
		t.Log(screen)
	}
	// Sourced before compinit, it does nothing and says nothing.
	if out := w.shell("zsh", "-f", "-c", "source <(barn completion zsh)"); out != "" {
		t.Error(out)
	}
}
