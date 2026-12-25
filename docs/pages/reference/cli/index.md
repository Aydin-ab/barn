# CLI

Look up a command for its exact options and what it prints. Each action is a subcommand of `barn`, such as `barn start`.

This page lists every command, then what they share. `barn` with no command is `barn status`.

## Commands

| Command | Does |
|---|---|
| [`barn new`](tasks.md#barn-new) | Creates a task |
| [`barn list` (`barn ls`)](tasks.md#barn-list-barn-ls) | Lists tasks |
| [`barn show`](tasks.md#barn-show) | Shows one task |
| [`barn cd`](tasks.md#barn-cd) | Prints a task's folder |
| [`barn validate`](tasks.md#barn-validate) | Checks tasks' `TASK.md` files |
| [`barn rm`](tasks.md#barn-rm) | Deletes a task |
| [`barn start`](sessions.md#barn-start) | Starts a task |
| [`barn attach`](sessions.md#barn-attach) | Opens a task's session in this terminal |
| [`barn switch`](sessions.md#barn-switch) | Moves a task to another account |
| [`barn finish`](sessions.md#barn-finish) | Marks a task *done* |
| [`barn reopen`](sessions.md#barn-reopen) | Takes a *done* task back to *in progress* |
| [`barn restore`](sessions.md#barn-restore) | Brings back sessions that stopped |
| [`barn reset`](sessions.md#barn-reset) | Puts a task back in *to do* |
| [`barn status` (`barn`)](status.md#barn-status-barn) | Prints the dashboard |
| [`barn accounts`](status.md#barn-accounts) | Shows each account's state and usage |
| [`barn events`](status.md#barn-events) | Prints the event log |
| [`barn watch`](status.md#barn-watch) | Watches accounts for usage limits |
| [`barn recipe show`](recipes.md#barn-recipe-show) | Shows what a recipe would run |
| [`barn recipe schema`](recipes.md#barn-recipe-schema) | Prints the recipe schema |
| [`barn cookbook add`](recipes.md#barn-cookbook-add) | Installs a cookbook |
| [`barn cookbook update`](recipes.md#barn-cookbook-update) | Updates cookbooks |
| [`barn cookbook rm`](recipes.md#barn-cookbook-rm) | Deletes a cookbook |
| [`barn init`](setup.md#barn-init) | Sets Barn up |
| [`barn doctor`](setup.md#barn-doctor) | Checks your setup |
| [`barn config`](setup.md#barn-config) | Prints your config |
| [`barn completion`](setup.md#barn-completion) | Prints a tab-completion script |

## Global options

| Option | Does |
|---|---|
| `--json` | Prints JSON: one object, or one event per line for `barn events --follow` and `barn watch` |
| `--config <file>` | Reads that file as [your config](../files.md), instead of `BARN_CONFIG` or the default path |

Both can go before or after the command, so these are the same:

```sh
barn --json list
barn list --json
```

## Shared options

| Option | On | Does |
|---|---|---|
| `--recipe <name>` | `new`, `start`, `switch`, `reopen`, `finish`, `reset` | Picks a recipe, even one that doesn't match the task. `new` and `start` remember it until the task is done, and other commands use it once |
| `--no-recipe <name>` | The same | Drops a recipe and its includes, wherever it comes from. It's remembered the same way, and a later drop removes an earlier pick |
| `--var KEY=VALUE` | The same, and `restore` | Gives the value to each handler whose file declares `KEY` under [`[vars]`](../config/variables.md#vars). The last value wins for a repeated key |
| `--no-open` | `start`, `switch`, `reopen`, `new --start` | Skips the [`open`](../config/steps.md#all-steps) step, as `--json` does |
| `-- <args>` | `start`, `switch`, `reopen`, `new --start` | Passes the arguments to the harness, after your config's and recipes' [`args`](../config/accounts.md#harness-arguments). See [Pass arguments to a harness](../../arguments.md) |

You can give `--recipe`, `--no-recipe` and `--var` several times.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Success |
| 1 | An error, as `barn: E### <message>` on stderr. See [Errors](../errors.md) |
| 2 | Bad arguments |
| 130 | Escape or Ctrl-C in the [picker](#picking-from-a-list) |

## Task names

A `<task>` is a task's name or a unique start of one. `barn rm` takes only the exact name.

## Picking from a list

When you leave out a required `<task>`, `barn switch`'s account or `barn recipe show`'s name, Barn lets you pick it from a list with [fzf](https://github.com/junegunn/fzf). The list holds only what fits the command, such as the tasks *in progress* for `barn finish`.

- `barn switch` alone asks for the task, then the account. Each task shows its `barn show` beside the list.
- It needs `fzf` and a terminal, and works inside `cd "$(barn cd)"`. It never opens with `--json`.

## Accounts in JSON output

On a task and an event, `account` is `harness:account`, such as `claude-code:work`, as `--account` and `barn switch` take it. A session in `barn show --json` has the two apart: `"harness": "claude-code"` and `"account": "work"`.

## Output styling

On a terminal, the dashboard's titles are bold, and table headers are dim. Output is plain when it's piped or redirected, with `--json`, when [`NO_COLOR`](https://no-color.org) is set and not empty, or when `TERM` is `dumb`.
