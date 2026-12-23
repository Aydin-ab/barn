# Install Barn

See [Supported harnesses](reference/harnesses.md) for the list of harnesses Barn works with.

## Install the binary

### Homebrew

```sh
brew install Aydin-ab/tap/barn
```

### go install

You need Go 1.27 or later.

```sh
go install github.com/Aydin-ab/barn/cmd/barn@latest
```

### From source

You need Go 1.27 or later.

```sh
git clone https://github.com/Aydin-ab/barn.git
cd barn
make install      # builds ~/.local/bin/barn
```

`make build` builds `bin/barn` in the repo instead.

### Check it worked

```sh
barn --version
```

Next, [run your first task](getting-started.md), which sets up your config and accounts.

## Set up tab completion

Tab completes [commands, options, tasks, accounts and recipes](reference/cli.md#barn-completion).

!!! tip

    With [fzf](https://github.com/junegunn/fzf) installed, a command that takes a task also lets you [pick one from a list](reference/cli.md#picking) when you leave it out.

### fish

```sh
mkdir -p ~/.config/fish/completions
barn completion fish > ~/.config/fish/completions/barn.fish
```

### zsh

Put the script, named `_barn`, in a folder on your `$fpath`, such as Homebrew's:

```sh
barn completion zsh > "$(brew --prefix)/share/zsh/site-functions/_barn"
```

## Change folder with `barn cd`

`barn cd` prints a task's folder:

```sh
barn cd fix-login
```

Most users would rather move there. You can add this function to your shell to wrap it and change its behavior.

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

Claude Code must trust [your tasks folder](reference/files.md), once for each Claude Code account. Without it, Claude Code refuses to launch there.

In that folder, run `claude` with each account's config folder, as listed under `[accounts.claude-code]` in your config, and accept its prompt:

```sh
cd ~/barn-tasks
CLAUDE_CONFIG_DIR=~/.claude claude
CLAUDE_CONFIG_DIR=~/.claude-personal claude
```

If sessions start in other folders, with `--folder` or a `setup` step, trust those too, or a parent folder of them.

## Check your config as you type

Barn ships [JSON Schemas](reference/config/index.md#schemas) for your config and recipes, so your editor can check types and complete keys. You'll find them next to your config after initializing Barn:

```sh
barn init
```

## Uninstall Barn

1. Delete the binary: `brew uninstall barn`, or remove `barn` from `~/go/bin` or `~/.local/bin`.
2. If you added them, delete the completion script (`barn.fish` or `_barn`) and the `barn` function.
3. Optionally, remove your config with the two schema files next to it, your recipes and cookbooks folders, the state folder and the cache folder. [Files and folders](reference/files.md) says where they are.

Your task folders stay. Each has a `.barn.json` file, where Barn remembers its sessions, and it can stay too.
