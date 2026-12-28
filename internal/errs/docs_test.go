package errs

import (
	"maps"
	"slices"
	"testing"

	"github.com/Aydin-ab/barn/internal/docgen"
	"github.com/Aydin-ab/barn/internal/testutil"
)

// The errors reference lists every code in the catalog with its message and fix. make docs rewrites it.
func TestErrorsReferenceMatchesTheCatalog(t *testing.T) {
	rows := [][]string{{"Code", "Message", "Fix"}}
	for _, code := range slices.Sorted(maps.Keys(Catalog)) {
		if Fixes[code] == "" {
			t.Errorf("%s has no fix", code)
		}
		rows = append(rows, []string{"`" + code + "`", "`" + Catalog[code] + "`", Fixes[code]})
	}
	for code := range Fixes {
		if _, ok := Catalog[code]; !ok {
			t.Errorf("Fixes has %s, which the catalog doesn't", code)
		}
	}
	testutil.GoldenRegions(t, "../../docs/pages/reference/errors.md", map[string]string{"codes": docgen.Table(rows)})
}
