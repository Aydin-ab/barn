package cli

import (
	"io"
	"os"
	"strconv"

	"github.com/Aydin-ab/barn/internal/render"
)

// printable writes human text through render.Printable, so a folder name, session id or handler stderr can't
// drive or reorder the terminal.
type printable struct {
	w io.Writer
}

func (p *printable) Write(b []byte) (int, error) {
	if _, err := p.w.Write(render.Printable(b)); err != nil {
		return 0, err
	}
	return len(b), nil
}

var isTerminal = func(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// styled is whether tables written to w get bold titles and dim headers: w is a terminal, NO_COLOR is unset or
// empty and TERM isn't dumb.
func styled(w io.Writer) bool {
	return isTerminal(w) && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
}

// width is the width the dashboard fits on w: 0 when w isn't a terminal, else COLUMNS when it's a positive number,
// else the terminal's size, else 80.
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
