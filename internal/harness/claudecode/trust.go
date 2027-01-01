package claudecode

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Aydin-ab/barn/internal/clock"
)

// Claude Code runs a background session only in a folder the account trusts, and accepting its trust prompt
// sets projects[<key>].hasTrustDialogAccepted in the account's config file. Barn sets the same flag before each
// launch, so a new folder or account needs no prompt.

// configFile is the file the account's sessions keep trust in: ~/.claude.json for the default sign-in, with
// CLAUDE_CONFIG_DIR removed, else .claude.json in the CLAUDE_CONFIG_DIR that envForDir sets.
func configFile(configDir string) string {
	if isDefaultDir(configDir) {
		return filepath.Join(home(), ".claude.json")
	}
	return filepath.Join(expandUser(configDir), ".claude.json")
}

// realPath is p with its links resolved and each name spelled as on disk, as getcwd reports it. On a
// case-insensitive disk, Claude Code reads trust under that spelling, not under the one typed.
func realPath(p string) string {
	out := string(filepath.Separator)
	for _, name := range strings.Split(resolve(p), string(filepath.Separator)) {
		if name == "" {
			continue
		}
		entries, err := os.ReadDir(out)
		if err == nil && !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == name }) {
			if i := slices.IndexFunc(entries, func(e fs.DirEntry) bool { return strings.EqualFold(e.Name(), name) }); i >= 0 {
				name = entries[i].Name()
			}
		}
		out = filepath.Join(out, name)
	}
	return out
}

// trustKey is the folder Claude Code keys folder's trust on: the root of the repository holding it, a
// worktree's main checkout, or the folder itself outside a repository. A .git that git wouldn't accept, or
// that's a link, never leads it to another folder: anything writing in the folder could plant one.
func trustKey(folder string) string {
	folder = realPath(folder)
	for dir := folder; ; dir = filepath.Dir(dir) {
		dotGit := filepath.Join(dir, ".git")
		if info, err := os.Lstat(dotGit); err == nil {
			if info.Mode()&fs.ModeSymlink != 0 {
				return folder
			}
			if !info.IsDir() {
				return fromGitFile(folder, dir, dotGit)
			}
			if gitDirOK(dotGit) {
				return dir
			}
		}
		if filepath.Dir(dir) == dir {
			return folder
		}
	}
}

// fromGitFile is the key for folder inside dir, whose .git is a file naming its git dir. Git refuses a git dir
// that isn't one, so the folder is then in no repository and keys on itself.
func fromGitFile(folder, dir, dotGit string) string {
	b, err := os.ReadFile(dotGit)
	gitDir, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir:")
	if err != nil || !ok {
		return folder
	}
	gitDir = realPath(within(dir, strings.TrimSpace(gitDir)))
	if !gitDirOK(gitDir) {
		return folder
	}
	if _, err := os.Stat(filepath.Join(gitDir, "commondir")); err != nil {
		// A submodule, or a repository whose git dir lives elsewhere.
		return dir
	}
	if main, ok := mainCheckout(dir, gitDir); ok {
		return main
	}
	return folder
}

// mainCheckout is the main checkout of the worktree at dir, whose git dir is gitDir, when every link between
// them reads as git worktree add writes it: gitDir sits in the main .git's worktrees folder and points back to
// dir. A bare repository's worktree has no main checkout.
func mainCheckout(dir, gitDir string) (string, bool) {
	c, err := os.ReadFile(filepath.Join(gitDir, "commondir"))
	if err != nil {
		return "", false
	}
	back, err := os.ReadFile(filepath.Join(gitDir, "gitdir"))
	if err != nil {
		return "", false
	}
	common := realPath(within(gitDir, strings.TrimSpace(string(c))))
	main := filepath.Dir(common)
	ok := filepath.Base(common) == ".git" &&
		filepath.Dir(gitDir) == filepath.Join(common, "worktrees") &&
		realPath(within(gitDir, strings.TrimSpace(string(back)))) == filepath.Join(dir, ".git") &&
		gitDirOK(common) && realPath(filepath.Join(main, ".git")) == common
	return main, ok
}

// gitDirOK tells whether d has what git looks for in a git dir: a HEAD, and objects or a commondir.
func gitDirOK(d string) bool {
	if info, err := os.Stat(filepath.Join(d, "HEAD")); err != nil || !info.Mode().IsRegular() {
		return false
	}
	if info, err := os.Stat(filepath.Join(d, "objects")); err == nil && info.IsDir() {
		return true
	}
	_, err := os.Stat(filepath.Join(d, "commondir"))
	return err == nil
}

func within(base, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(base, p)
}

// How long markTrusted waits for Claude Code to finish saving its config, and the age at which a lock was left
// by a save that never finished, which Claude Code's lock library also treats as stale.
const (
	lockPoll  = 20 * time.Millisecond
	lockTries = 100
	lockStale = 10 * time.Second
)

// markTrusted trusts folder in the account's config, as accepting the prompt there would. A missing config
// means Claude Code hasn't run on the account, so there's nothing to mark. Claude Code never saves trust for
// the home folder, which would cover every folder in it, so Barn doesn't either, nor for a folder above it.
func markTrusted(configDir, folder string) error {
	key := trustKey(folder)
	if h := realPath(home()); key == h || strings.HasPrefix(h, strings.TrimSuffix(key, "/")+"/") {
		return nil
	}
	name := configFile(configDir)
	path, err := filepath.EvalSymlinks(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	// Most launches find their folder trusted already, and need neither the lock nor a write.
	if data, err := os.ReadFile(path); err == nil {
		if _, changed, err := withTrust(data, key); err == nil && !changed {
			return nil
		}
	}
	unlock, err := lockConfig(path, name)
	if err != nil {
		return err
	}
	defer unlock()
	var problem error
	for range 3 {
		before, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out, changed, err := withTrust(before, key)
		if err != nil {
			// A save that doesn't take the lock may be partway through.
			problem = fmt.Errorf("%s isn't JSON: %w", name, err)
			sleep(50 * time.Millisecond)
			continue
		}
		if !changed {
			return nil
		}
		swapped, err := swapIfUnchanged(path, before, out)
		if err != nil || swapped {
			return err
		}
		problem = fmt.Errorf("%s kept changing", name)
	}
	return problem
}

// lockConfig takes the lock Claude Code holds while it saves its config: the folder <config>.lock, which
// Claude Code's lock library makes. Barn never removes a lock it didn't take. It goes past one that's stale,
// which Claude Code clears at its next save, and gives up on one that stays held.
func lockConfig(path, name string) (func(), error) {
	lock := path + ".lock"
	for range lockTries {
		err := os.Mkdir(lock, 0o700)
		if err == nil {
			return func() { os.Remove(lock) }, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		if info, err := os.Stat(lock); err == nil && clock.Now().Sub(info.ModTime()) > lockStale {
			return func() {}, nil
		}
		sleep(lockPoll)
	}
	return nil, fmt.Errorf("%s stayed locked", name)
}

// swapIfUnchanged replaces path's content with out, keeping its mode, unless path no longer holds before. It
// checks only once its copy is written and on disk, so a save that doesn't take the lock can slip in only
// between that check and the rename, and the caller starts over from any save it sees.
func swapIfUnchanged(path string, before, out []byte) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return false, err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	_, err = f.Write(out)
	if err == nil {
		err = f.Chmod(info.Mode().Perm())
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return false, err
	}
	beforeSwap()
	if now, err := os.ReadFile(path); err != nil || !bytes.Equal(now, before) {
		return false, err
	}
	return true, os.Rename(tmp, path)
}

// beforeSwap runs just before Barn swaps in its copy of the config. Tests land a save there.
var beforeSwap = func() {}

type member struct {
	key string
	raw json.RawMessage
}

// withTrust is the config data with projects[key].hasTrustDialogAccepted true, and whether that changed it.
// Every other value keeps its bytes, and the layout is JSON.stringify's with two spaces, as Claude Code
// writes it. Of repeated keys, it changes the last, which is the one Claude Code reads.
func withTrust(data []byte, key string) ([]byte, bool, error) {
	top, err := members(data)
	if err != nil {
		return nil, false, err
	}
	pi := lastKey(top, "projects")
	var projects, entry []member
	if pi >= 0 {
		if projects, err = members(top[pi].raw); err != nil {
			return nil, false, fmt.Errorf("projects: %w", err)
		}
	}
	ei := lastKey(projects, key)
	if ei >= 0 {
		if entry, err = members(projects[ei].raw); err != nil {
			return nil, false, fmt.Errorf("projects[%q]: %w", key, err)
		}
	}
	ti := lastKey(entry, "hasTrustDialogAccepted")
	if ti >= 0 && string(entry[ti].raw) == "true" {
		return data, false, nil
	}
	entry = put(entry, ti, "hasTrustDialogAccepted", json.RawMessage("true"))
	projects = put(projects, ei, key, object(entry))
	top = put(top, pi, "projects", object(projects))
	var out bytes.Buffer
	if err := json.Indent(&out, object(top), "", "  "); err != nil {
		return nil, false, err
	}
	if bytes.HasSuffix(data, []byte("\n")) {
		out.WriteByte('\n')
	}
	return out.Bytes(), true, nil
}

// members is a JSON object's members in order, each value as its raw bytes.
func members(data []byte) ([]member, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, errors.New("not a JSON object")
	}
	var out []member
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		out = append(out, member{tok.(string), raw})
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("more data after the object")
	}
	return out, nil
}

func lastKey(ms []member, key string) int {
	for i := len(ms) - 1; i >= 0; i-- {
		if ms[i].key == key {
			return i
		}
	}
	return -1
}

func put(ms []member, i int, key string, raw json.RawMessage) []member {
	if i >= 0 {
		ms[i].raw = raw
		return ms
	}
	return append(ms, member{key, raw})
}

// object is ms as a compact JSON object, keys written as JSON.stringify writes them.
func object(ms []member) json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, m := range ms {
		if i > 0 {
			b.WriteByte(',')
		}
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(m.key)
		b.Truncate(b.Len() - 1)
		b.WriteByte(':')
		b.Write(m.raw)
	}
	b.WriteByte('}')
	return b.Bytes()
}
