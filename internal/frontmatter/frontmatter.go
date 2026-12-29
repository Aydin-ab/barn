// Package frontmatter reads TASK.md's YAML frontmatter and writes it back keeping every key and its order.
// It reads YAML as PyYAML's safe_load does (YAML 1.1: yes/no are booleans, 2026-12-01 is a date) and writes
// it as PyYAML's safe_dump does.
package frontmatter

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/Aydin-ab/barn/internal/errs"
	"github.com/Aydin-ab/barn/internal/model"
)

// Frontmatter matches a frontmatter block at the start of TASK.md. Group 1 is its YAML.
var Frontmatter = regexp.MustCompile(`(?sm)\A---[ \t]*\r?\n(.*?)^---[ \t]*\r?$\n?`)

func split(text, name string) (*model.Dict, string, error) {
	text = strings.TrimPrefix(text, "\ufeff")
	m := Frontmatter.FindStringSubmatchIndex(text)
	if m == nil {
		return &model.Dict{}, text, nil
	}
	meta, err := load(text[m[2]:m[3]])
	if err != nil {
		return nil, "", errs.New("E011", name, "TASK.md: frontmatter isn't YAML: "+err.Error())
	}
	switch meta := meta.(type) {
	case nil:
		return &model.Dict{}, text[m[1]:], nil
	case *model.Dict:
		return meta, text[m[1]:], nil
	}
	return nil, "", errs.New("E011", name, "TASK.md: frontmatter isn't a mapping")
}

// Split is TASK.md's text as (frontmatter, body). No frontmatter: an empty Dict and the whole text.
func Split(text string) (*model.Dict, string, error) {
	return split(text, "task")
}

// Join is the inverse of Split.
func Join(meta *model.Dict, body string) string {
	if meta.Len() == 0 {
		return body
	}
	return "---\n" + dump(meta) + "---\n" + body
}

// Read reads the TASK.md at path. An error names the task by its folder.
func Read(path string) (*model.Dict, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	if err := checkUTF8(data); err != nil {
		return nil, "", err
	}
	return split(string(data), filepath.Base(filepath.Dir(path)))
}

// Write writes Join(meta, body) to path with WriteAtomic.
func Write(path string, meta *model.Dict, body string) error {
	return WriteAtomic(path, []byte(Join(meta, body)))
}

// WriteAtomic writes data to path through a temp file in the same folder and a rename.
func WriteAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		return cleanup(f, tmp, err)
	}
	if err := f.Sync(); err != nil {
		return cleanup(f, tmp, err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func cleanup(f *os.File, tmp string, err error) error {
	f.Close()
	os.Remove(tmp)
	return err
}

// checkUTF8 fails as Python's strict UTF-8 decoding does.
func checkUTF8(data []byte) error {
	for i := 0; i < len(data); {
		r, n := utf8.DecodeRune(data[i:])
		if r != utf8.RuneError || n > 1 {
			i += n
			continue
		}
		reason := "invalid continuation byte"
		switch c := data[i]; {
		case c < 0xc2 || c > 0xf4:
			reason = "invalid start byte"
		case !utf8.FullRune(data[i:]):
			reason = "unexpected end of data"
		}
		return fmt.Errorf("'utf-8' codec can't decode byte 0x%02x in position %d: %s", data[i], i, reason)
	}
	return nil
}

// MkdirPrivate makes dir and the folders above it down from root at 0700, and tightens to 0700 each
// existing folder below root on the way to dir that is open to others. root itself, the state or
// cache folder, is tightened only when it is Barn's default ($XDG_STATE_HOME/barn or $XDG_CACHE_HOME/barn, else
// ~/.local/state/barn or ~/.cache/barn): a configured state_dir or cache_dir may be a shared folder, so its mode
// is the user's. Nothing reached through a symlink below root is tightened, since it may be anyone's.
func MkdirPrivate(root, dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	root = filepath.Clean(root)
	for p := filepath.Clean(dir); ; p = filepath.Dir(p) {
		inside := strings.HasPrefix(p, root+string(filepath.Separator))
		if !inside && (p != root || !isDefaultDir(p)) {
			return nil
		}
		info, err := os.Lstat(p)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink == 0 && !throughLink(root, p) && info.Mode().Perm()&0o077 != 0 {
			if err := os.Chmod(p, 0o700); err != nil {
				return err
			}
		}
		if !inside || filepath.Dir(p) == p {
			return nil
		}
	}
}

// throughLink is whether a folder on the way from root down to p, p excluded, is a symlink.
func throughLink(root, p string) bool {
	rel, err := filepath.Rel(root, filepath.Dir(p))
	if err != nil || strings.HasPrefix(rel, "..") {
		return false
	}
	at := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if part == "." {
			continue
		}
		at = filepath.Join(at, part)
		if info, err := os.Lstat(at); err != nil || info.Mode()&os.ModeSymlink != 0 {
			return true
		}
	}
	return false
}

// isDefaultDir is whether p is Barn's default state or cache folder.
func isDefaultDir(p string) bool {
	return p == defaultDir("XDG_STATE_HOME", ".local", "state") || p == defaultDir("XDG_CACHE_HOME", ".cache")
}

// defaultDir is $<variable>/barn, else barn in the folder below home.
func defaultDir(variable string, below ...string) string {
	if v := os.Getenv(variable); v != "" {
		return filepath.Join(v, "barn")
	}
	home := os.Getenv("HOME")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	return filepath.Join(home, filepath.Join(below...), "barn")
}
