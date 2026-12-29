package frontmatter

import (
	"os"
	"path/filepath"
	"testing"
)

func mode(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

// Barn's own folders are tightened to 0700 when found more open; the folder above root is left alone.
func TestMkdirPrivateTightensFromRootDown(t *testing.T) {
	above := t.TempDir()
	t.Setenv("XDG_STATE_HOME", above)
	root := filepath.Join(above, "barn")
	if err := os.MkdirAll(filepath.Join(root, "harness"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{above, root, filepath.Join(root, "harness")} {
		if err := os.Chmod(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(root, "harness", "codex", "sessions")
	if err := MkdirPrivate(root, dir); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{root, filepath.Join(root, "harness"), filepath.Join(root, "harness", "codex"), dir} {
		if m := mode(t, p); m != 0o700 {
			t.Errorf("%s: %04o", p, m)
		}
	}
	if m := mode(t, above); m != 0o755 {
		t.Errorf("above root: %04o", m)
	}
}

// Barn tightens nothing it reaches through a symlink inside its folder: the link's target and the folders below it
// may be anyone's.
func TestMkdirPrivateLeavesWhatASymlinkReaches(t *testing.T) {
	above := t.TempDir()
	t.Setenv("XDG_STATE_HOME", above)
	root := filepath.Join(above, "barn")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	target := t.TempDir()
	if err := os.Mkdir(filepath.Join(target, "codex"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{target, filepath.Join(target, "codex")} {
		if err := os.Chmod(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(target, filepath.Join(root, "harness")); err != nil {
		t.Fatal(err)
	}
	if err := MkdirPrivate(root, filepath.Join(root, "harness", "codex", "sessions")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{target, filepath.Join(target, "codex")} {
		if m := mode(t, p); m != 0o755 {
			t.Errorf("%s: %04o", p, m)
		}
	}
}

func TestMkdirPrivateLeavesATighterFolder(t *testing.T) {
	root := filepath.Join(t.TempDir(), "barn")
	if err := os.Mkdir(root, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(root, 0o700) })
	if err := MkdirPrivate(root, root); err != nil {
		t.Fatal(err)
	}
	if m := mode(t, root); m != 0o500 {
		t.Errorf("%04o", m)
	}
}

// A configured state_dir that isn't Barn's default keeps its mode, but the folders Barn makes inside it are 0700.
func TestMkdirPrivateLeavesACustomStateRoot(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "xdg"))
	root := t.TempDir()
	if err := os.Chmod(root, 0o755); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "accounts")
	if err := MkdirPrivate(root, dir); err != nil {
		t.Fatal(err)
	}
	if m := mode(t, root); m != 0o755 {
		t.Errorf("root: %04o", m)
	}
	if m := mode(t, dir); m != 0o700 {
		t.Errorf("accounts: %04o", m)
	}
}

func TestMkdirPrivateTightensTheDefaultStateRoot(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_STATE_HOME", xdg)
	root := filepath.Join(xdg, "barn")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := MkdirPrivate(root, root); err != nil {
		t.Fatal(err)
	}
	if m := mode(t, root); m != 0o700 {
		t.Errorf("%04o", m)
	}
}

func TestMkdirPrivateTightensTheDefaultCacheRoot(t *testing.T) {
	home, xdg := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	for variable, root := range map[string]string{xdg: filepath.Join(xdg, "barn"), "": filepath.Join(home, ".cache", "barn")} {
		t.Setenv("XDG_CACHE_HOME", variable)
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(root, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := MkdirPrivate(root, filepath.Join(root, "accounts")); err != nil {
			t.Fatal(err)
		}
		if m := mode(t, root); m != 0o700 {
			t.Errorf("%s: %04o", root, m)
		}
	}
}

func TestMkdirPrivateTightensTheHomeDefault(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", home)
	root := filepath.Join(home, ".local", "state", "barn")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := MkdirPrivate(root, filepath.Join(root, "harness", "codex")); err != nil {
		t.Fatal(err)
	}
	if m := mode(t, root); m != 0o700 {
		t.Errorf("%04o", m)
	}
}
