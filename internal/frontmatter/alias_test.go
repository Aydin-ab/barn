package frontmatter

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/errs"
)

func aliasBomb(levels int) string {
	lines := []string{"---", "type: other", "created: 2026-12-19", "l0: &l0 [x,x,x,x,x,x,x,x,x]"}
	for i := 1; i <= levels; i++ {
		refs := strings.TrimSuffix(strings.Repeat(fmt.Sprintf("*l%d,", i-1), 9), ",")
		lines = append(lines, fmt.Sprintf("l%d: &l%d [%s]", i, i, refs))
	}
	return strings.Join(append(lines, "---", "body"), "\n") + "\n"
}

func TestAliasBombIsE011(t *testing.T) {
	start := time.Now()
	_, _, err := Split(aliasBomb(9))
	if code(err) != "E011" || !strings.Contains(err.(*errs.Error).Message, "aliases expand to more than 10000 nodes") {
		t.Fatalf("got %v", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatalf("took %s", time.Since(start))
	}
}

func TestMergeKeyBombIsE011(t *testing.T) {
	lines := []string{"---", "m0: &m0 {a: [x,x,x,x,x,x,x,x,x,x]}"}
	for i := 1; i <= 8; i++ {
		var keys []string
		for k := 0; k < 10; k++ {
			keys = append(keys, fmt.Sprintf("k%d: *m%d", k, i-1))
		}
		lines = append(lines, fmt.Sprintf("m%d: &m%d {%s}", i, i, strings.Join(keys, ", ")))
	}
	lines = append(lines, "top: {<<: *m8}", "---", "")
	_, _, err := Split(strings.Join(lines, "\n"))
	if code(err) != "E011" {
		t.Fatalf("got %v", err)
	}
}

func TestAFewAliasesStillLoad(t *testing.T) {
	text := "---\ntype: other\nbase: &base {owner: me, tags: [a, b]}\nfirst: *base\nsecond:\n  <<: *base\n  extra: 1\n" +
		"many: [" + strings.TrimSuffix(strings.Repeat("*base,", 200), ",") + "]\n---\nbody\n"
	meta, _ := mustSplit(t, text)
	if got := len(meta.Get("many").([]any)); got != 200 {
		t.Fatalf("got %d", got)
	}
}

func TestNestedMergeListBombIsE011(t *testing.T) {
	lines := []string{"---", "m0: &m0 {a: 1}"}
	for i := 1; i <= 12; i++ {
		refs := strings.TrimSuffix(strings.Repeat(fmt.Sprintf("*m%d,", i-1), 9), ",")
		lines = append(lines, fmt.Sprintf("m%d: &m%d {<<: [%s]}", i, i, refs))
	}
	lines = append(lines, "---", "")
	done := make(chan error, 1)
	go func() { _, _, err := Split(strings.Join(lines, "\n")); done <- err }()
	select {
	case err := <-done:
		if code(err) != "E011" {
			t.Fatalf("got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("merge keys expanded without a budget")
	}
}
