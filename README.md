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

![A terminal recording: barn creates the task fix-login, starts it on Claude Code's work account, shows it in progress with each account's usage, switches it to the personal account, which has more room, finishes it, and shows it done.](docs/pages/assets/demo.gif)

Here are a few things you can do with Barn:

- Every task is a folder with a `TASK.md`, kept in a standard layout by status: to do, in progress, done.
- See what's running, where and for how long, how close each account is to its limits, and every event in a log.
- Switch a task to another account or harness mid-task, by hand or automatically when an account hits its limit.
- Customize each step of a task's life, from creating it to finishing it, with your own shell commands or prompts, packaged as recipes you can share.
- Combine recipes, and plug them in or out per task.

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

## See what's running

`barn` shows each task in progress with its account and how long it has run, what's to do and done, and how close each account is to its limits:

![barn's dashboard: three tasks in progress on Claude Code's work and personal accounts, two to do, two done, and each account's 5-hour and weekly usage](docs/pages/assets/status.png)

`barn events` lists what happened, such as tasks started, switched or finished and limits hit. Add `--follow` to keep watching.

## Task lifecycle

A task is a folder in `~/Tasks/todo/`, `in-progress/` or `done/`, and it moves only when you run a command:

| Command | What it does |
|---|---|
| `barn new <name> "<text>"` | Creates it in `todo/` |
| `barn start <task>` | Moves it to `in-progress/` and starts its session |
| `barn attach <task>` | Opens its session |
| `barn switch <task> <account>` | Moves it to another account, where a new session carries on |
| `barn reset <task>` | Moves it back to `todo/` and stops its session |
| `barn finish <task>` | Moves it to `done/` and stops its session |
| `barn reopen <task>` | Moves it from `done/` back to `in-progress/` |
| `barn rm <task>` | Deletes it |

## Customize each step

Each step of a task's life has a plain default, such as the folder its session starts in or how it opens. A shell command or a prompt under `[steps]` in `~/.config/barn/config.toml` replaces it. For example, to give each task its own worktree and each session its own tmux window:

```toml
[steps]
# start each task in its own git worktree
setup = { shell = 'test -d ~/worktrees/"$BARN_TASK" || git -C ~/src/app worktree add ~/worktrees/"$BARN_TASK" >&2 && echo ~/worktrees/"$BARN_TASK"' }
# open each session in a new tmux window
open = { shell = 'tmux new-window "$BARN_ATTACH"' }
```

Handlers under `[events]` work the same way and run when something happens, such as a task finishing. The docs list every [step](https://aydin-ab.github.io/barn/everyday-use/#steps) and [event](https://aydin-ab.github.io/barn/everyday-use/#events-and-handlers).

## Switch accounts at a limit

To move tasks to another account when theirs hits a usage limit, name it in the `on_limit` step:

```toml
[steps]
on_limit = { switch_to = "claude-code:personal" }
```

Then keep `barn watch` running, for example in a spare terminal. It checks each account every minute, and when one hits a limit, it switches every task on it to the account you named.

## Recipes

A recipe bundles handlers into a folder you can share: a `recipe.toml` and any scripts it needs, in `~/.config/barn/recipes/<name>/`. This one moves tasks at a limit, to an account each user picks:

```toml
# ~/.config/barn/recipes/auto-switch/recipe.toml
description = "Move tasks to another account at a limit"

[inputs]
to = { description = "the account to move tasks to at a limit" }

[steps]
on_limit = { switch_to = "$BARN_INPUT_TO" }
```

List the recipes every task gets at the top of your config, with their inputs:

```toml
recipes = ["auto-switch"]

[recipe.auto-switch]
to = "claude-code:personal"
```

Or plug one in or out for a single task:

```sh
barn recipe show auto-switch                    # what it would run, without running it
barn start fix-login --recipe auto-switch       # add it to this task
barn start fix-login --no-recipe auto-switch    # or leave it out
```

Recipes apply in order, and one can include others. To share yours, put them in a git repo as a [cookbook](https://aydin-ab.github.io/barn/cookbooks/).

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
