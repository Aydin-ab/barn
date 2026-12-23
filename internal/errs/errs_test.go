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

func TestCatalogIsE000ToE017(t *testing.T) {
	if len(Catalog) != 18 {
		t.Fatalf("catalog has %d codes", len(Catalog))
	}
	for i := 0; i <= 17; i++ {
		if _, ok := Catalog[fmt.Sprintf("E%03d", i)]; !ok {
			t.Errorf("no E%03d", i)
		}
	}
}

func TestNewFillsFieldsInOrder(t *testing.T) {
	e := New("E004", "fix-auth", "in progress", "to do or done")
	if e.Error() != "E004 fix-auth is in progress; this needs to do or done" {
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
