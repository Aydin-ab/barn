# Install Barn

Install Barn on each macOS or Linux machine where you run coding agents on [supported harnesses](reference/harnesses.md).

## Install the binary

=== "Homebrew"

    ```sh
    brew install Aydin-ab/tap/barn
    ```

=== "go install"

    Requires Go 1.27 or later.

    ```sh
    go install github.com/Aydin-ab/barn/cmd/barn@latest
    ```

=== "From source"

    Requires Go 1.27 or later.

    ```sh
    git clone https://github.com/Aydin-ab/barn.git
    cd barn
    make install      # builds ~/.local/bin/barn
    ```

### Verify the installation

```sh
barn --version
```

## Set up tab completion

!!! tip

    Leave the task out of a command to [pick one from a list](reference/cli/index.md#picking-from-a-list) when [fzf](https://github.com/junegunn/fzf) is installed.

=== "fish"

    ```sh
    mkdir -p ~/.config/fish/completions
    barn completion fish > ~/.config/fish/completions/barn.fish
    ```

=== "zsh"

    Save the script as `_barn` in a folder on your `$fpath`, such as Homebrew's:

    ```sh
    barn completion zsh > "$(brew --prefix)/share/zsh/site-functions/_barn"
    ```

Tab then completes commands, flags, tasks, accounts, recipes and cookbooks.

## Change folder with `barn cd`

`barn cd` prints a task's folder:

```sh
barn cd fix-login
```

Add this function to your shell to move there instead.

=== "fish"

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

=== "zsh"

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

Claude Code starts only in a folder the account trusts.

Run `claude` in [your tasks folder](reference/files.md#tasks-folder) once per Claude Code account and accept the trust prompt:

```sh
cd ~/barn-tasks
CLAUDE_CONFIG_DIR=~/.claude claude
CLAUDE_CONFIG_DIR=~/.claude-personal claude
```

Also trust each folder where `--work-dir` or a `setup_folder` step starts sessions. Trusting one of its parents works too.

## Uninstall Barn

1. Delete the binary: `brew uninstall barn`, or remove `barn` from `~/go/bin` or `~/.local/bin`.
2. Delete the completion script (`barn.fish` or `_barn`) and the `barn` function if you added them.
3. Optionally, remove [Barn's files](reference/files.md): your config and the recipes, views, cookbooks, state and cache folders.

Task folders and the `.barn.json` in each can stay.

## Next

- [Run your first task](getting-started.md): set up your accounts, start an agent on a task and finish it.
