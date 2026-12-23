# Install Barn

Install `barn`, a single binary for macOS and Linux, and set up your shell for it.

You need at least one harness installed and signed in: Claude Code, Codex or Grok Build.

## Install the binary

### Homebrew

```sh
brew install Aydin-ab/tap/barn
```

### go install

```sh
go install github.com/Aydin-ab/barn/cmd/barn@latest
```

This puts `barn` in `$(go env GOPATH)/bin`, usually `~/go/bin`. Make sure that folder is on your `PATH`.

You need the Go version named in [`go.mod`](https://github.com/Aydin-ab/barn/blob/main/go.mod). With an older one, the `go` command usually downloads the right version by itself.

### From source

```sh
git clone https://github.com/Aydin-ab/barn.git
cd barn
make install      # builds ~/.local/bin/barn
```

Make sure `~/.local/bin` is on your `PATH`. `make build` builds `bin/barn` in the repo instead. The Go version is the same as for `go install`.

### Check it worked

```sh
barn --version
```

To set up your config and accounts, follow [Get started](getting-started.md).

## Pick tasks from a list

Install [fzf](https://github.com/junegunn/fzf). Then `barn attach`, `barn switch` and the other commands that take a task let you [pick one](reference/cli.md#picking) when you leave it out.

## Set up tab completion

Tab completes [commands, options, tasks, accounts and recipes](reference/cli.md#barn-completion).

### fish

```sh
mkdir -p ~/.config/fish/completions
barn completion fish > ~/.config/fish/completions/barn.fish
```

New shells have it. To try it in this one only: `barn completion fish | source`.

### zsh

Put the script, named `_barn`, in a folder on your `$fpath`. With Homebrew's zsh folder:

```sh
barn completion zsh > "$(brew --prefix)/share/zsh/site-functions/_barn"
```

Or in a folder of your own:

```sh
mkdir -p ~/.zfunc
barn completion zsh > ~/.zfunc/_barn
```

Then make sure `~/.zshrc` adds the folder, unless it's on `$fpath` already, and runs `compinit` after it:

```sh
fpath=(~/.zfunc $fpath)
autoload -Uz compinit
compinit
```

Open a new shell. If Tab still doesn't complete `barn`, delete zsh's cache with `rm ~/.zcompdump*` and open another.

To load it without a file, put `source <(barn completion zsh)` in `~/.zshrc`, after `compinit`.

## Change folder with `barn cd`

`barn cd fix-login` prints the task's folder, since a program can't change its shell's folder. Add this function to your shell, and `barn cd fix-login` goes there. With fzf, `barn cd` alone lets you pick the task.

Every other command goes to Barn unchanged, and Tab still completes.

### fish

Save it as `~/.config/fish/functions/barn.fish`:

```fish
function barn --wraps barn --description 'barn, with a cd that changes folder'
    if test "$argv[1]" != cd
        command barn $argv
        return
    end
    set -l out (command barn $argv)
    or return
    if test (count $out) -eq 1; and test -d "$out"
        cd $out
    else
        printf '%s\n' $out
    end
end
```

### zsh

Add it to `~/.zshrc`:

```zsh
barn() {
  if [[ ${1-} != cd ]]; then
    command barn "$@"
    return
  fi
  local out
  out=$(command barn "$@") || return
  if [[ -d $out ]]; then
    builtin cd "$out"
  else
    print -r -- "$out"
  fi
}
```

## Trust your tasks folder in Claude Code

Claude Code must trust [your tasks folder](reference/files.md), once for each Claude Code account. Without it, Claude Code refuses to launch there, and Barn reports `E014`.

In that folder, run `claude` with each account's config folder, as listed under `[accounts.claude-code]` in your config, and accept its prompt:

```sh
cd ~/Tasks
CLAUDE_CONFIG_DIR=~/.claude claude
CLAUDE_CONFIG_DIR=~/.claude-personal claude
```

If sessions start in other folders, with `--folder` or a `setup` step, trust those too, or a parent folder of them.

## Check your config as you type

Your editor can mark misspelled keys and wrong types in your config, complete keys and show what each one does.

1. Install an extension that reads JSON Schemas for TOML. In VS Code, that's [Even Better TOML](https://marketplace.visualstudio.com/items?itemName=tamasfe.even-better-toml), which needs no settings. In other editors, use the language server of [Taplo](https://taplo.tamasfe.dev), which it's built on.
2. Run `barn init`. It writes [the two schema files](reference/config.md#schemas) next to your config, and keeps a config you already have as it is.
3. Make this the config's first line. A config that `barn init` wrote has it already:

```toml
#:schema ./config.schema.json
```

A misspelled key is now marked in your editor. `taplo lint config.toml` checks the file in a terminal.

After an update, `barn doctor` warns when a schema file is out of date. Run `barn init` again to refresh both.

## Uninstall Barn

1. Delete the binary: `brew uninstall barn`, or remove `barn` from `~/go/bin` or `~/.local/bin`.
2. If you added them, delete the completion script (`barn.fish` or `_barn`) and the `barn` function.
3. Optionally, remove your config with the two schema files next to it, your recipes and cookbooks folders, the state folder and the cache folder. [Files and folders](reference/files.md) says where they are.

Your task folders stay. Each has a `.barn.json` file, where Barn remembers its sessions, and it can stay too.
