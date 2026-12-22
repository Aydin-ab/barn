# Barn

Organize, launch and watch your coding agents' tasks, on any harness, account or org.

![A terminal recording: barn creates the task fix-login, starts it on Claude Code's work account, shows it in progress with each account's usage, switches it to the personal account, which has more room, finishes it, and shows it done.](docs/pages/assets/demo.gif)

Barn keeps each task as a folder, starts it as Claude Code's, Codex's or Grok Build's own background session on the account you pick, and shows what runs where, for how long, and how close each account is to its limits. When an account hits a limit, Barn can move its tasks to another. Every opinionated step is yours to replace with a shell command or a prompt, bundled into recipes you can share.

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

## Tab completion

Barn completes commands, options, tasks, accounts and recipes in fish and zsh. Install it with:

```sh
barn completion fish > ~/.config/fish/completions/barn.fish                # fish
barn completion zsh > "$(brew --prefix)/share/zsh/site-functions/_barn"    # zsh, with Homebrew
```

Other setups are on the [install page](https://aydin-ab.github.io/barn/install/#tab-completion).

## Tips

- With [fzf](https://github.com/junegunn/fzf) installed, run a command without its task, account or recipe, such as `barn start`, and pick one from a list.
- `barn cd fix-login` prints the task's folder. Add the [small shell function](https://aydin-ab.github.io/barn/install/#change-folder-with-barn-cd) from the install page to make it change into that folder.
- For scripts and other tools, every command takes `--json` and prints one JSON object, as in `barn status --json`.

## Documentation

The full docs are at **<https://aydin-ab.github.io/barn/>**: install, getting started, everyday use, recipes, cookbooks, and the command, config, event and error references.

To try Barn without a real harness, `scripts/try.sh` sets up a scratch copy with fake accounts and sample tasks, and prints commands to try.

## Develop

```sh
make check     # gofmt, go vet and go test, with the end-to-end tests
```

## License

MIT.
