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

Running several coding agents at once gets messy: a terminal per task, two accounts and a usage limit that hits mid-task.

Barn keeps every task in one list and starts each agent in the background. It can move a task to an [account](https://aydin-ab.github.io/barn/concepts/accounts/) with room when its own runs low, by hand or automatically.

It supports three harnesses, the programs coding agents run in: Claude Code, Codex and Grok Build. Each task is just a folder with a `TASK.md`, and everything else is up to you.

![A terminal recording: barn creates the task fix-login, starts it on Claude Code's work account, shows it in progress with each account's usage, switches it to the personal account with more room, finishes it and shows it done.](docs/pages/assets/demo.gif)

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

Then create a starter config and check your setup:

```sh
barn init      # a starter config and your tasks folder
barn doctor    # checks the config, accounts and tasks
```

## Get started

Create a task, start it and follow it to the end:

```sh
barn new fix-login "Fix the login redirect loop"  # a task in to do
barn start fix-login --account claude-code:work   # launch it and open its session
barn                                              # the dashboard
barn attach fix-login                             # open its session again
barn switch fix-login claude-code:personal        # carry on on another account
barn finish fix-login                             # mark it done
```

Barn lets you pick a task from a list with [fzf](https://github.com/junegunn/fzf) when you leave its name out.

The dashboard shows each task with its account and running time, and how close each account is to its limits:

![barn's dashboard: three tasks in progress on two Claude Code accounts and a Codex one, two to do, two done, and each account's 5-hour and weekly usage](docs/pages/assets/status.png)

## Customize

Barn can run your own commands at each step of a task's life.

This config gives every task its own git worktree and tmux window and opens its folder in VS Code. It also moves a task to another account at a usage limit and has its agent write a summary when it's done:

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

Each entry is a [handler](https://aydin-ab.github.io/barn/customize/), which runs a shell command, sends the session a message or switches accounts.

A [recipe](https://aydin-ab.github.io/barn/recipes/) bundles handlers so you can reuse them. Find ready-made ones in the [Barn cookbook](https://aydin-ab.github.io/barn-cookbook/), and share yours there or as a [cookbook](https://aydin-ab.github.io/barn/cookbooks/) of your own.

## Learn more

- [Manage tasks](https://aydin-ab.github.io/barn/tasks/), from to do to done
- [Switch accounts at a limit](https://aydin-ab.github.io/barn/customize/limits/)
- [Make your own dashboard](https://aydin-ab.github.io/barn/views/)
- [Script Barn](https://aydin-ab.github.io/barn/scripting/) with `--json` and `barn events`
- [Set up your shell](https://aydin-ab.github.io/barn/install/#set-up-tab-completion) for tab completion and `barn cd`

## Why the name Barn

Programs like Claude Code and Codex are called agent harnesses, and a harness needs a horse. Barn is where the horses live: it shows which ones are out on a job, which are tired and which are rested enough for the next one.

## License

[MIT](LICENSE)
