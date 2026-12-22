package commands

import (
	_ "embed"
	"strings"

	"github.com/Aydin-ab/barn/internal/model"
)

var (
	//go:embed completions/barn.fish
	fishScript string
	//go:embed completions/barn.zsh
	zshScript string
)

// Completion is barn completion <shell>: the shell's script, which asks barn itself for every completion.
func Completion(args *Args) (int, error) {
	script := map[string]string{"fish": fishScript, "zsh": zshScript}[args.Shell]
	return Reply(args, model.NewDict("shell", args.Shell, "script", script), strings.TrimSuffix(script, "\n")), nil
}
