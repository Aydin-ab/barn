package commands_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/cli"
	"github.com/Aydin-ab/barn/internal/model"
)

// barn is cli.Main with argv: the exit code, stdout and stderr.
func barn(t *testing.T, argv ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := cli.Main(argv, strings.NewReader(""), &out, &errOut)
	return code, out.String(), errOut.String()
}

// runJSON runs argv with --json and checks stdout is one JSON object with api_version 1.
func runJSON(t *testing.T, argv ...string) (int, *model.Dict) {
	t.Helper()
	code, out, errOut := barn(t, append(argv, "--json")...)
	if strings.Count(out, "\n") != 1 {
		t.Fatalf("%v: not one line: %q %q", argv, out, errOut)
	}
	data, err := model.LoadsDict(out)
	if err != nil {
		t.Fatalf("%v: %v", argv, err)
	}
	if data.Get("api_version") != 1 {
		t.Fatalf("%v: api_version %v", argv, data.Get("api_version"))
	}
	return code, data
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// script writes an executable script.
func script(t *testing.T, path string) {
	t.Helper()
	write(t, path, "#!/bin/sh\n")
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func lines(s string) []string {
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func dig(v any, keys ...any) any {
	for _, k := range keys {
		switch x := v.(type) {
		case *model.Dict:
			v = x.Get(k)
		case []any:
			v = x[k.(int)]
		default:
			return nil
		}
	}
	return v
}
