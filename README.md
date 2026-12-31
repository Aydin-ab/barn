# Barn: Manage tasks for coding agents on any harness or account

<p align="center">
  <img src="docs/pages/assets/logo.svg" alt="Barn" width="300">
</p>

<p align="center">
  <a href="https://github.com/Aydin-ab/barn/actions/workflows/ci.yml"><img src="https://github.com/Aydin-ab/barn/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/Aydin-ab/barn/releases/latest"><img src="https://img.shields.io/github/v/release/Aydin-ab/barn" alt="Latest release"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/Aydin-ab/barn" alt="Go version"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/Aydin-ab/barn" alt="License"></a>
</p>

<p align="center">
  <a href="https://aydin-ab.github.io/barn/">Docs</a> |
  <a href="https://aydin-ab.github.io/barn/reference/cli/">CLI reference</a> |
  <a href="https://aydin-ab.github.io/barn/reference/configuration/">Config reference</a> |
  <a href=".github/CONTRIBUTING.md">Contributing</a>
</p>

Barn runs coding agents on several tasks at once across your [accounts](https://aydin-ab.github.io/barn/concepts/accounts/) and harnesses. It starts each agent in the background and tracks every task.

A harness is the program a coding agent runs in, such as Claude Code or Codex.

Barn has one rule: each task is a folder with a `TASK.md`. Everything else is configurable.

![A terminal recording: barn creates the task fix-login, starts it on Claude Code's work account, shows it in progress with each account's usage, switches it to the personal account with more room, finishes it and shows it done.](docs/pages/assets/demo.gif)

## What you can do

- [Start tasks](https://aydin-ab.github.io/barn/getting-started/) in the background, each on the account you choose.
- [Switch accounts](https://aydin-ab.github.io/barn/customize/limits/) by hand, or automatically at a usage limit.
- [Customize each step](https://aydin-ab.github.io/barn/customize/) with your own commands and messages.
- [See every task](https://aydin-ab.github.io/barn/tasks/#view-the-dashboard) and each account's usage on one dashboard.
- [Replace the dashboard](https://aydin-ab.github.io/barn/views/) with your own.
- [Write recipes](https://aydin-ab.github.io/barn/recipes/) and share them as cookbooks.

## Install

```sh
brew install Aydin-ab/tap/barn
```

<details>
<summary>With <code>go install</code></summary>

```sh
go install github.com/Aydin-ab/barn/cmd/barn@latest
```

Requires Go 1.27 or later.

</details>

<details>
<summary>From source</summary>

```sh
git clone https://github.com/Aydin-ab/barn.git && cd barn && make install
```

</details>

Set up Barn and check it:

```sh
barn init      # a starter config and your tasks folder
barn doctor    # checks the config, accounts and tasks
```

## Get started

Create a task, start it and follow it to the end:

```sh
barn new fix-login "Fix the login redirect loop"   # a task in to do
barn start fix-login --account claude-code:work                     # launch it and open its session
barn                                                                # the dashboard
barn attach fix-login                                               # open its session again
barn switch fix-login claude-code:personal                          # carry on on another account
barn finish fix-login                                               # mark it done
```

> [!TIP]
> Add `--json` to any command for machine-readable output.

## Dashboard

`barn` shows each task with its account and running time, along with how close each account is to its limits:

![barn's dashboard: three tasks in progress on two Claude Code accounts and a Codex one, two to do, two done, and each account's 5-hour and weekly usage](docs/pages/assets/status.png)

A [view](https://aydin-ab.github.io/barn/views/) replaces the dashboard with a script that reads your tasks as JSON and prints your own.

`barn events` lists what happened, including when tasks started, switched or finished and when accounts hit a limit. Add `--follow` to keep watching.

## Task lifecycle

A task is a folder in [your tasks folder](https://aydin-ab.github.io/barn/reference/files/). Barn keeps its status in the folder's `.barn.json`, so the folder never moves.

| Command                        | What it does                                            |
| ------------------------------ | ------------------------------------------------------- |
| `barn new <name> "<text>"`     | Creates it in *to do*                                   |
| `barn edit <task>`             | Opens its `TASK.md` in your editor                      |
| `barn start <task>`            | Marks it *in progress* and starts its session           |
| `barn attach <task>`           | Opens its session, or an earlier one with `--session`   |
| `barn switch <task> <account>` | Moves it to a new session on another account            |
| `barn restart <task>`          | Stops its session and resumes it                        |
| `barn reset <task>`            | Puts it back in *to do* and stops its session           |
| `barn finish <task>`           | Marks it *done* and stops its session                   |
| `barn reopen <task>`           | Puts it back *in progress*                              |
| `barn restore`                 | Resumes sessions that stopped after a reboot or a crash |
| `barn remove <task>`           | Deletes it                                              |

## Handlers

A handler is a shell command, a message Barn sends to a session, or a switch to another account. It runs at a [step](https://aydin-ab.github.io/barn/concepts/steps/) of a task's life or after an [event](https://aydin-ab.github.io/barn/concepts/events/). Put handlers under `[steps]` or `[events]` in your config:

```toml
[steps]
# start each task in its own git worktree
setup_folder = { shell = 'test -d ~/worktrees/"$BARN_TASK" || git -C ~/src/app worktree add ~/worktrees/"$BARN_TASK" >&2 && echo ~/worktrees/"$BARN_TASK"' }
# open each session in a new tmux window
open_session = { shell = 'tmux new-window "$BARN_ATTACH"' }
# move tasks to another account when theirs hits a usage limit
on_limit = { switch_to = "claude-code:personal" }

[events]
# open the task's folder in VS Code when it starts
"task.started" = { shell = 'code "$BARN_TASK_PATH"' }
# when a task finishes, its session writes a summary
"task.finished" = { text = "Write a short summary of what you did in $BARN_TASK_PATH/SUMMARY.md", session = "task" }
```

> [!TIP]
> Barn runs `barn watch` in the background while a task *in progress* needs it, such as one with an `on_limit`.\
> It reads usage every 15 minutes by default and every 5 minutes near a limit.

## Recipes

A recipe is a folder that bundles [handlers](#handlers) in a `recipe.toml` with any scripts they need.

This recipe moves tasks at a limit to an account that each user picks:

```toml
# auto-switch/recipe.toml, in your recipes folder
description = "Move tasks to another account at a limit"

[inputs]
account = { description = "the account to move tasks to at a limit" }

[steps]
on_limit = { switch_to = "$BARN_INPUT_ACCOUNT" }
```

List the recipes every task gets at the top of your config, and set their inputs:

```toml
recipes = ["auto-switch"]

[recipe.auto-switch]
account = "claude-code:personal"
```

Find a recipe, then add or drop it for a single task:

```sh
barn recipe list                                # every recipe, with its description
barn recipe show auto-switch                    # what it would run, without running it
barn start fix-login --recipe auto-switch       # add it to this task
barn start fix-login --no-recipe auto-switch    # or leave it out
```

Recipes apply in order and can include other recipes.

Find more in the [community cookbook](https://aydin-ab.github.io/barn-cookbook/), and share yours there or as a [cookbook](https://aydin-ab.github.io/barn/cookbooks/) of your own.

## Task folders

`barn cd fix-login` prints the task's folder. [Add a function to your shell](https://aydin-ab.github.io/barn/install/#change-folder-with-barn-cd) to move there instead.

## Shell completions

Install completions for fish or zsh:

```sh
# fish
barn completion fish > ~/.config/fish/completions/barn.fish

# zsh, with Homebrew
barn completion zsh > "$(brew --prefix)/share/zsh/site-functions/_barn"
```

Other setups are on the [install page](https://aydin-ab.github.io/barn/install/#set-up-tab-completion).

Leave the task out of a command to [pick one from a list](https://aydin-ab.github.io/barn/reference/cli/#picking-from-a-list) with [fzf](https://github.com/junegunn/fzf).

## License

MIT.
