package errs

import (
	"fmt"
	"io"
	"os"
)

// Stderr is where Warn writes; the CLI points it at its own stderr.
var Stderr io.Writer = os.Stderr

// Warn prints "barn: warning: <message>" on Stderr. It lives here so packages below commands (accounts) can warn
// without an import cycle.
func Warn(message string) {
	fmt.Fprintf(Stderr, "barn: warning: %s\n", message)
}
