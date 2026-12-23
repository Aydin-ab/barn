# Install

Barn is one binary, `barn`. It runs on macOS and Linux.

## Before you start

- At least one harness installed and signed in: Claude Code, Codex or Grok Build.
- For `go install` or a build from source: the Go version named in [`go.mod`](https://github.com/Aydin-ab/barn/blob/main/go.mod). If yours is older, the `go` command usually downloads the right one by itself.
- Optional: [fzf](https://github.com/junegunn/fzf). With it, `barn attach`, `barn switch` and the other commands that take a task let you pick one when you leave it out ([the rule](reference/cli.md#how-commands-behave)).

## Three ways to install

### Homebrew

```sh
brew install Aydin-ab/tap/barn
```

### go install

```sh
go install github.com/Aydin-ab/barn/cmd/barn@latest
```

This puts `barn` in `$(go env GOPATH)/bin`, usually `~/go/bin`. Make sure that folder is on your `PATH`.

### From source

```sh
git clone https://github.com/Aydin-ab/barn.git
cd barn
make install      # builds ~/.local/bin/barn
```

Make sure `~/.local/bin` is on your `PATH`. `make build` builds `bin/barn` in the repo instead.

Check it worked:

```sh
barn --version
```

## Tab completion

Barn completes its commands, options, tasks, accounts and recipes in fish and zsh.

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

Open a new shell. If Tab still doesn't complete `barn`, delete zsh's cache, `rm ~/.zcompdump*`, and open another. To load it without a file, put `source <(barn completion zsh)` in `~/.zshrc`, after `compinit`.

[`barn completion`](reference/cli.md#barn-completion) lists what completes.

## Change folder with `barn cd`

A program can't change its shell's folder, so `barn cd fix-login` only prints the task's. With this small function, it goes there. With [fzf](https://github.com/junegunn/fzf) installed, `barn cd` alone lets you pick the task. Every other command goes to Barn as it is, and Tab still completes.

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

## First run

```sh
barn init
barn doctor
```

`barn init` writes a starter config and creates [your tasks folder](#where-barn-keeps-things), with its `todo/`, `in-progress/` and `done/` folders. When `claude` is on your `PATH`, the starter config has one account for it, `claude-code:default`, pointing at `~/.claude`. `barn init --force` writes the starter config again over an existing one.

Then add your accounts to your config (`barn config --edit` opens it). One line per sign-in, the account's name and its config folder:

```toml
default_account = "claude-code:work"

[accounts.claude-code]
work = "~/.claude"
personal = "~/.claude-personal"
```

Rename the starter's `default` account, or keep it. An account is written `harness:name`, such as `claude-code:work`. The [configuration reference](reference/config.md) has every key.

`barn doctor` checks your config, your tasks folder, each account, your handlers and recipes, and every `TASK.md`. It fails when the config file can be written by others, since they could then run commands as you. Fix that with:

```sh
chmod 600 ~/.config/barn/config.toml
```

## Folder trust for Claude Code

Claude Code must trust your tasks folder, once for each Claude Code account. In that folder, run `claude` with that account's config folder and accept its prompt:

```sh
cd ~/Tasks
CLAUDE_CONFIG_DIR=~/.claude claude
CLAUDE_CONFIG_DIR=~/.claude-personal claude
```

Use the folders your config lists under `[accounts.claude-code]`. Without this, Claude Code refuses a launch or a switch onto that account, and Barn reports `E014` with a hint to do exactly this. If you start sessions in other folders, with `--folder` or a `setup` step, those need trusting too, or a parent folder of them.

## Where Barn keeps things

The docs call each location by its name here. A variable, when set, replaces the start of the default path, and the last column wins over both.

| Location | Default path | With the XDG variable | What moves it |
|---|---|---|---|
| **Your config** | `~/.config/barn/config.toml` | `$XDG_CONFIG_HOME/barn/config.toml` | `--config`, else `BARN_CONFIG` |
| **Your recipes folder** | `~/.config/barn/recipes/`, next to your config | `$XDG_CONFIG_HOME/barn/recipes/` | The `recipes_dir` key, or moving your config |
| **Your cookbooks folder** | `~/.config/barn/cookbooks/`, next to your config | `$XDG_CONFIG_HOME/barn/cookbooks/` | The `cookbooks_dir` key, or moving your config |
| **Your tasks folder** | `~/Tasks/` | None | The `tasks_dir` key |
| **The state folder**: the event log (`events.jsonl`), and `barn watch`'s `watch.json`, `watch.lock` and `watch.log` | `~/.local/state/barn/` | `$XDG_STATE_HOME/barn/` | The `state_dir` key |
| **The cache folder**: what Barn can read again, such as each account's usage | `~/.cache/barn/` | `$XDG_CACHE_HOME/barn/` | The `cache_dir` key |

The keys go in your config, as the [configuration reference](reference/config.md#top-level-keys) says.

## Uninstall

1. Delete the binary: `brew uninstall barn`, or remove `barn` from `~/go/bin` or `~/.local/bin`. If you added tab completion, delete `barn.fish` or `_barn` too, and the `barn` function if you added it.
2. Optionally, remove your config with the two schema files next to it, your recipes and cookbooks folders, the state folder and the cache folder. [The table above](#where-barn-keeps-things) says where they are.

Your task folders stay as they are, apart from a `.barn.json` file in each, which Barn uses to remember sessions and can stay.
