// Command barn organizes, launches and watches agent tasks on any harness, account or org.
package main

import (
	"os"

	"github.com/Aydin-ab/barn/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
