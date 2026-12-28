package testutil

import (
	"flag"
	"os"
	"testing"

	"github.com/Aydin-ab/barn/internal/docgen"
)

// Update makes Golden and GoldenRegions rewrite the docs they check: go test -update, as make docs runs it.
var Update = flag.Bool("update", false, "rewrite the generated docs")

// Golden checks that the file at path holds want, or rewrites it under -update.
func Golden(t testing.TB, path, want string) {
	t.Helper()
	if *Update {
		if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != want {
		t.Errorf("%s is out of date: run make docs", path)
	}
}

// GoldenRegions checks the generated regions of the page at path, or rewrites them under -update.
func GoldenRegions(t testing.TB, path string, regions map[string]string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	page := string(data)
	for name, content := range regions {
		if page, err = docgen.Region(page, name, content); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	Golden(t, path, page)
}
