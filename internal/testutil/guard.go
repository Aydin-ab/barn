package testutil

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strings"
)

// Main runs a package's tests with HOME, the XDG folders and TMPDIR in a scratch folder, and fails the run when a
// real Barn folder (~/.config/barn, ~/.local/state/barn, ~/.cache/barn) gained anything that names that scratch folder, or was
// created. Every package's TestMain is os.Exit(testutil.Main(m)).
func Main(m interface{ Run() int }) int {
	// Barn starts itself as barn watch in the background. In a test binary that would run every test again.
	if args := os.Args[1:]; len(args) > 0 && args[len(args)-1] == "watch" {
		fmt.Fprintln(os.Stderr, "testutil.Main: a test started its own binary as barn watch; set [watch] auto = false")
		return 1
	}
	env := map[string]string{}
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		env[name] = os.Getenv(name)
	}
	account := ""
	if u, err := user.Current(); err == nil {
		account = u.HomeDir
	}
	roots := realBarnFolders(env, account)
	scratch, err := os.MkdirTemp("", "barn-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "testutil.Main:", err)
		return 1
	}
	if s, err := filepath.EvalSymlinks(scratch); err == nil {
		scratch = s
	}
	defer os.RemoveAll(scratch)
	home := filepath.Join(scratch, "home")
	folders := map[string]string{
		"HOME":            home,
		"XDG_CONFIG_HOME": filepath.Join(home, ".config"),
		"XDG_STATE_HOME":  filepath.Join(home, ".local", "state"),
		"XDG_CACHE_HOME":  filepath.Join(home, ".cache"),
		"XDG_DATA_HOME":   filepath.Join(home, ".local", "share"),
		"TMPDIR":          filepath.Join(scratch, "tmp"),
	}
	for name, dir := range folders {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fmt.Fprintln(os.Stderr, "testutil.Main:", err)
			return 1
		}
		os.Setenv(name, dir)
	}
	for _, name := range append(Unset, "CODEX_HOME", "GROK_HOME") {
		os.Unsetenv(name)
	}
	return guard(roots, filepath.Base(scratch), m, os.Stderr)
}

// realBarnFolders are Barn's config, state and cache folders for the environment the tests started in and for the
// account's own home, which os/user finds whatever HOME says.
func realBarnFolders(env map[string]string, account string) []string {
	seen := map[string]bool{}
	var roots []string
	add := func(dir string) {
		if dir != "" && !seen[dir] {
			seen[dir] = true
			roots = append(roots, dir)
		}
	}
	for _, home := range []string{env["HOME"], account} {
		if home != "" {
			add(filepath.Join(home, ".config", "barn"))
			add(filepath.Join(home, ".local", "state", "barn"))
			add(filepath.Join(home, ".cache", "barn"))
		}
	}
	for _, name := range []string{"XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		if env[name] != "" {
			add(filepath.Join(env[name], "barn"))
		}
	}
	return roots
}

type entry struct {
	dir  bool
	size int64
	mod  int64
}

func snapshot(roots []string) map[string]entry {
	files := map[string]entry{}
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if info, err := d.Info(); err == nil {
				files[path] = entry{d.IsDir(), info.Size(), info.ModTime().UnixNano()}
			}
			return nil
		})
	}
	return files
}

// guard runs m and reports every real Barn folder created during the run, and every file there whose new bytes
// name marker, the scratch folder's name. A real Barn running alongside changes these folders too, but never
// names the scratch folder, so it doesn't fail the run.
func guard(roots []string, marker string, m interface{ Run() int }, stderr io.Writer) int {
	before := snapshot(roots)
	code := m.Run()
	after := snapshot(roots)
	var leaks []string
	for path, now := range after {
		was, existed := before[path]
		if existed && was == now {
			continue
		}
		if now.dir {
			if !existed && isRoot(path, roots) {
				leaks = append(leaks, path+" was created")
			}
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if existed && !was.dir && int64(len(data)) > was.size {
			data = data[was.size:]
		}
		if bytes.Contains(data, []byte(marker)) {
			leaks = append(leaks, path+" names the test run's scratch folder")
		}
	}
	if len(leaks) == 0 {
		return code
	}
	sort.Strings(leaks)
	fmt.Fprintf(stderr, "FAIL: these tests touched the real home's Barn folders:\n  %s\n", strings.Join(leaks, "\n  "))
	if code == 0 {
		code = 1
	}
	return code
}

func isRoot(path string, roots []string) bool {
	for _, root := range roots {
		if path == root {
			return true
		}
	}
	return false
}
