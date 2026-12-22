package cli

import (
	"io"
	"os"
	"strconv"
	"unicode/utf8"
)

// printable writes human text with each control character (C0 but tab, newline and the CR of a CRLF, DEL,
// C1, a raw C1 byte, and the bidi embeddings, overrides and isolates) as "?", so a folder name, session id
// or handler stderr can't drive or reorder the terminal.
type printable struct {
	w io.Writer
}

func (p *printable) Write(b []byte) (int, error) {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); {
		r, size := utf8.DecodeRune(b[i:])
		if r == utf8.RuneError && size == 1 {
			r = rune(b[i])
		}
		crlf := r == '\r' && i+1 < len(b) && b[i+1] == '\n'
		if r < 0x20 && r != '\t' && r != '\n' && !crlf || r >= 0x7f && r <= 0x9f || bidi(r) {
			out = append(out, '?')
		} else {
			out = append(out, b[i:i+size]...)
		}
		i += size
	}
	if _, err := p.w.Write(out); err != nil {
		return 0, err
	}
	return len(b), nil
}

func bidi(r rune) bool {
	return r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069
}

var isTerminal = func(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// width is the width the dashboard fits on w: COLUMNS when it's a positive number, else the terminal's size,
// else 80; 0 when w isn't a terminal.
func width(w io.Writer) int {
	if !isTerminal(w) {
		return 0
	}
	if n, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && n > 0 {
		return n
	}
	if f, ok := w.(*os.File); ok {
		if n := ioctlWidth(f.Fd()); n > 0 {
			return n
		}
	}
	return 80
}
