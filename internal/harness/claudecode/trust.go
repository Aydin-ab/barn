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
	"strings"
	"time"

	"github.com/Aydin-ab/barn/internal/frontmatter"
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

// trustKey is the folder Claude Code keys folder's trust on: the root of the repository holding it, a
// worktree's main checkout, or the folder itself outside a repository.
func trustKey(folder string) string {
	folder = resolve(folder)
	for dir := folder; ; dir = filepath.Dir(dir) {
		dotGit := filepath.Join(dir, ".git")
		if info, err := os.Stat(dotGit); err == nil {
			if info.IsDir() {
				return dir
			}
			return mainCheckout(dir, dotGit)
		}
		if filepath.Dir(dir) == dir {
			return folder
		}
	}
}

// mainCheckout is the main checkout of the worktree at dir, whose .git file points at its git dir. A submodule's
// git dir has no commondir, and a bare repository has no checkout, so each keeps its own root.
func mainCheckout(dir, dotGit string) string {
	b, err := os.ReadFile(dotGit)
	gitDir, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir:")
	if err != nil || !ok {
		return dir
	}
	gitDir = within(dir, strings.TrimSpace(gitDir))
	c, err := os.ReadFile(filepath.Join(gitDir, "commondir"))
	if err != nil {
		return dir
	}
	common := resolve(within(gitDir, strings.TrimSpace(string(c))))
	if filepath.Base(common) != ".git" {
		return dir
	}
	return filepath.Dir(common)
}

func within(base, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(base, p)
}

// markTrusted trusts folder in the account's config, as accepting the prompt there would. A missing config
// means Claude Code hasn't run on the account, so there's nothing to mark. Claude Code never saves trust for
// the home folder, which would cover every folder in it, so Barn doesn't either, nor for a folder above it.
func markTrusted(configDir, folder string) error {
	key := trustKey(folder)
	if h := resolve(home()); key == h || strings.HasPrefix(h, strings.TrimSuffix(key, "/")+"/") {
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
	var problem error
	for range 3 {
		before, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out, changed, err := withTrust(before, key)
		if err != nil {
			// Claude Code may be partway through rewriting it.
			problem = fmt.Errorf("%s isn't JSON: %w", name, err)
			sleep(50 * time.Millisecond)
			continue
		}
		if !changed {
			return nil
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		// Claude Code's sessions save this file too: write only over what was read, so none of theirs is lost.
		if now, err := os.ReadFile(path); err != nil || !bytes.Equal(now, before) {
			problem = fmt.Errorf("%s kept changing", name)
			continue
		}
		if err := frontmatter.WriteAtomic(path, out); err != nil {
			return err
		}
		return os.Chmod(path, info.Mode().Perm())
	}
	return problem
}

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
