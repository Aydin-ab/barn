package errs

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestErrorsComeFromTheCatalog(t *testing.T) {
	var e error = New("E001", "fix-auth")
	var be *Error
	if !errors.As(e, &be) || be.Code != "E001" || !strings.Contains(be.Message, "fix-auth") {
		t.Fatalf("got %#v", e)
	}
	for code := range Catalog {
		if !strings.HasPrefix(code, "E") || len(code) != 4 {
			t.Errorf("bad code %q", code)
		}
	}
}

// The catalog runs from E000 to E020. A retired code is never reused: E012 went with depends_on, and E017 with the
// move out of the earlier status folders.
func TestCatalogIsE000ToE020(t *testing.T) {
	retired := map[string]bool{"E012": true, "E017": true}
	for i := 0; i <= 20; i++ {
		code := fmt.Sprintf("E%03d", i)
		if _, ok := Catalog[code]; ok == retired[code] {
			t.Errorf("%s in the catalog: %v", code, ok)
		}
	}
	if len(Catalog) != 21-len(retired) {
		t.Fatalf("catalog has %d codes", len(Catalog))
	}
}

func TestNewFillsFieldsInOrder(t *testing.T) {
	e := New("E004", "fix-auth", "in progress", "to do or done")
	if e.Error() != "E004 fix-auth is in progress, but this needs to do or done" {
		t.Fatalf("got %q", e.Error())
	}
	if got := New("E009", "pick", errors.New("timed out")).Message; got != "step pick failed: timed out" {
		t.Fatalf("got %q", got)
	}
	if got := strings.Join(fields("E005"), ","); got != "problem,path" {
		t.Fatalf("got %q", got)
	}
}

func TestNewPanicsOnAMissingField(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("no panic")
		}
	}()
	New("E002", "a")
}
