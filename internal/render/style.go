package render

import "unicode/utf8"

// The ANSI codes (SGR) that styled output uses.
const (
	bold  = "\x1b[1m"
	dim   = "\x1b[2m"
	reset = "\x1b[0m"
)

// style is text between code and a reset when styled, else text as it is.
func style(styled bool, code, text string) string {
	if !styled {
		return text
	}
	return code + text + reset
}

// Printable is text with each control character (C0 but tab, newline and the CR of a CRLF, DEL, C1, a raw C1
// byte, and the bidi embeddings, overrides and isolates) as "?".
func Printable(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); {
		r, size := utf8.DecodeRune(b[i:])
		if r == utf8.RuneError && size == 1 {
			r = rune(b[i])
		}
		crlf := r == '\r' && i+1 < len(b) && b[i+1] == '\n'
		if r < 0x20 && r != '\t' && r != '\n' && !crlf || r >= 0x7f && r <= 0x9f || Bidi(r) {
			out = append(out, '?')
		} else {
			out = append(out, b[i:i+size]...)
		}
		i += size
	}
	return out
}

// Bidi is whether r is a bidi embedding, override or isolate, which can reorder the text around it.
func Bidi(r rune) bool {
	return r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069
}

// printableCells is cells with each one Printable.
func printableCells(cells []string) []string {
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = string(Printable([]byte(c)))
	}
	return out
}
