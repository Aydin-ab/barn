# Barn

Organize, launch and watch your coding agents' tasks, on any harness, account or org.

**[Documentation](https://aydin-ab.github.io/barn/)**

![A terminal recording: barn creates the task fix-login, starts it on Claude Code's work account, shows it in progress with each account's usage, switches it to the personal account, which has more room, finishes it, and shows it done.](docs/pages/assets/demo.gif)

Barn starts each task as your coding agent's own background session, Claude Code for example, on the account you choose.

- **See it all:** what's running where, for how long, and how close each account is to its limits.
- **Any harness, any account:** run tasks side by side across agents and orgs, work and personal alike.
- **Your rules:** when an account hits its limit, Barn can move its tasks to another one automatically.

## Install

```sh
brew install Aydin-ab/tap/barn
```

<details>
<summary>With <code>go install</code></summary>

```sh
go install github.com/Aydin-ab/barn/cmd/barn@latest
```

It needs the Go version in [`go.mod`](go.mod).

</details>

<details>
<summary>From source</summary>

```sh
git clone https://github.com/Aydin-ab/barn.git && cd barn && make install
```

It builds `~/.local/bin/barn`.

</details>

Then:

```sh
barn init      # a starter config and the tasks folder, ~/Tasks
barn doctor    # checks the config, accounts and tasks
```

## Quick start

```sh
barn new fix-login "Fix the login redirect loop" --priority high   # a task in to do
barn start fix-login --account claude-code:work                     # launch it and open its session
barn                                                                # the dashboard
barn attach fix-login                                               # open its session again
barn switch fix-login claude-code:personal                          # carry on on another account
barn finish fix-login                                               # move it to done
```

## Shell completions

Barn completes commands, options, tasks, accounts and recipes in fish and zsh. With [fzf](https://github.com/junegunn/fzf) installed, run a command without its task, account or recipe, such as `barn start`, to pick one from a list.

```sh
# fish
barn completion fish > ~/.config/fish/completions/barn.fish

# zsh, with Homebrew
barn completion zsh > "$(brew --prefix)/share/zsh/site-functions/_barn"

# the picker, for either shell
brew install fzf
```

Other setups are on the [install page](https://aydin-ab.github.io/barn/install/#tab-completion).

## Tips

- `barn cd fix-login` prints the task's folder. Add the [small shell function](https://aydin-ab.github.io/barn/install/#change-folder-with-barn-cd) from the install page to make it change into that folder.
- For scripts and other tools, every command takes `--json` and prints one JSON object, as in `barn status --json`.

## Develop

```sh
make check       # gofmt, go vet and go test, with the end-to-end tests
scripts/try.sh   # a throwaway Barn with sample tasks, to try changes by hand
```

## License

MIT.
