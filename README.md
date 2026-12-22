# Barn: A task manager for your coding agents

<p align="center">
  <img src="docs/pages/assets/logo.svg" alt="Barn" width="300">
</p>

<p align="center">
  <a href="https://aydin-ab.github.io/barn/">Docs</a> |
  <a href="https://aydin-ab.github.io/barn/reference/cli/">CLI reference</a> |
  <a href="https://aydin-ab.github.io/barn/reference/config/">Config reference</a> |
  <a href=".github/CONTRIBUTING.md">Contributing</a>
</p>

Barn starts your coding agents' tasks in the background and keeps track of them.

- Every task is a folder with a `TASK.md`, kept in a standard layout by status: to do, in progress, done.
- See what's running, where and for how long, how close each account is to its limits, and every event in a log.
- Switch a task to another account or harness mid-task, by hand or automatically when an account hits its limit.
- Customize each step of a task's life, from creating it to finishing it, with your own shell commands or prompts, packaged as recipes you can share.
- Combine recipes, and plug them in or out per task.

![A terminal recording: barn creates the task fix-login, starts it on Claude Code's work account, shows it in progress with each account's usage, switches it to the personal account, which has more room, finishes it, and shows it done.](docs/pages/assets/demo.gif)

## Install

```sh
brew install Aydin-ab/tap/barn
```

<details>
<summary>With <code>go install</code></summary>

```sh
go install github.com/Aydin-ab/barn/cmd/barn@latest
```

Needs Go >= 1.27.

</details>

<details>
<summary>From source</summary>

```sh
git clone https://github.com/Aydin-ab/barn.git && cd barn && make install
```

</details>

Then:

```sh
barn init      # a starter config and the tasks folder, ~/Tasks
barn doctor    # checks the config, accounts and tasks
```

## Get started

```sh
barn new fix-login "Fix the login redirect loop" --priority high   # a task in to do
barn start fix-login --account claude-code:work                     # launch it and open its session
barn                                                                # the dashboard
barn attach fix-login                                               # open its session again
barn switch fix-login claude-code:personal                          # carry on on another account
barn finish fix-login                                               # move it to done
```

> [!TIP]
> Add `--json` to any command for machine-readable output.

## Jump to a task's folder

`barn cd fix-login` prints the task's folder, so `cd "$(barn cd fix-login)"` takes you there. To make `barn cd fix-login` do it on its own, add the [small shell function](https://aydin-ab.github.io/barn/install/#change-folder-with-barn-cd) from the install page.

## Shell completions

Barn completes commands, options, tasks, accounts and recipes in fish and zsh:

```sh
# fish
barn completion fish > ~/.config/fish/completions/barn.fish

# zsh, with Homebrew
barn completion zsh > "$(brew --prefix)/share/zsh/site-functions/_barn"
```

Other setups are on the [install page](https://aydin-ab.github.io/barn/install/#tab-completion).

Install [fzf](https://github.com/junegunn/fzf) for fuzzy search.

## Develop

```sh
make check       # gofmt, go vet and go test, with the end-to-end tests
scripts/try.sh   # a throwaway Barn with sample tasks, to try changes by hand
```

## License

MIT.
