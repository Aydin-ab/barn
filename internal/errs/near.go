package errs

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// DidYouMean is ` (did you mean "<name>"?)` with the known name closest to name, to put after an unknown one, or
// "" when none is close: two edits away at most, and fewer for a short name.
func DidYouMean(name string, known []string) string {
	near := Near(name, known, min(2, utf8.RuneCountInString(name)/3))
	if near == "" {
		return ""
	}
	return fmt.Sprintf(` (did you mean "%s"?)`, near)
}

// Near is the known name closest to name, the first of several as close, or "" when name is one of them or
// none is within most edits. A name that differs only in case is always close.
func Near(name string, known []string, most int) string {
	best, edits := "", most+1
	for _, k := range known {
		switch {
		case k == name:
			return ""
		case strings.EqualFold(k, name):
			best, edits = k, 0
		case edits > 0 && apart(name, k) <= most:
			if d := typoDistance(name, k); d < edits {
				best, edits = k, d
			}
		}
	}
	return best
}

// apart is how many more characters one of a and b has than the other, the fewest edits between them.
func apart(a, b string) int {
	n := utf8.RuneCountInString(a) - utf8.RuneCountInString(b)
	return max(n, -n)
}

// typoDistance counts the insertions, deletions, substitutions and swaps of neighbouring characters that turn a
// into b (optimal string alignment).
func typoDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	d := make([][]int, len(ra)+1)
	for i := range d {
		d[i] = make([]int, len(rb)+1)
		d[i][0] = i
	}
	for j := range d[0] {
		d[0][j] = j
	}
	for i := 1; i <= len(ra); i++ {
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				d[i][j] = min(d[i][j], d[i-2][j-2]+1)
			}
		}
	}
	return d[len(ra)][len(rb)]
}
