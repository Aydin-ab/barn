# CLI

Each action is a subcommand of `barn`, such as `barn start`.

## Commands

| Command                                                   | Does                                                     |
| --------------------------------------------------------- | -------------------------------------------------------- |
| [`barn new`](tasks.md#barn-new)                           | Creates a task                                           |
| [`barn list` (`barn ls`)](tasks.md#barn-list-barn-ls)     | Lists tasks                                              |
| [`barn show`](tasks.md#barn-show)                         | Shows one task                                           |
| [`barn cd`](tasks.md#barn-cd)                             | Prints a task's folder                                   |
| [`barn rm`](tasks.md#barn-rm)                             | Deletes a task                                           |
| [`barn start`](sessions.md#barn-start)                    | Starts a task                                            |
| [`barn attach`](sessions.md#barn-attach)                  | Opens a task's session in this terminal                  |
| [`barn switch`](sessions.md#barn-switch)                  | Moves a task to another account                          |
| [`barn finish`](sessions.md#barn-finish)                  | Marks a task *done*                                      |
| [`barn reopen`](sessions.md#barn-reopen)                  | Takes a *done* task back to *in progress*                |
| [`barn restore`](sessions.md#barn-restore)                | Brings back sessions that stopped                        |
| [`barn reset`](sessions.md#barn-reset)                    | Puts a task back in *to do*                              |
| [`barn status` (`barn`)](status.md#barn-status-barn)      | Prints the dashboard                                     |
| [`barn accounts`](status.md#barn-accounts)                | Shows each account's state and usage                     |
| [`barn events`](status.md#barn-events)                    | Prints the event log                                     |
| [`barn watch`](status.md#barn-watch)                      | Watches accounts for usage limits and sessions that stop |
| [`barn recipe show`](recipes.md#barn-recipe-show)         | Shows what a recipe would run                            |
| [`barn cookbook add`](recipes.md#barn-cookbook-add)       | Installs a cookbook                                      |
| [`barn cookbook update`](recipes.md#barn-cookbook-update) | Updates cookbooks                                        |
| [`barn cookbook rm`](recipes.md#barn-cookbook-rm)         | Deletes a cookbook                                       |
| [`barn init`](setup.md#barn-init)                         | Sets Barn up                                             |
| [`barn doctor`](setup.md#barn-doctor)                     | Checks your setup, or one task's `TASK.md`               |
| [`barn config`](setup.md#barn-config)                     | Prints your config                                       |
| [`barn completion`](setup.md#barn-completion)             | Prints a tab-completion script                           |

## Global options

| Option            | Does                                                                                                                                              |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--json`          | Prints JSON [for scripts](../../scripting.md): one object, or one event per line for `barn events --follow` and for `barn watch` without `--once` |
| `--config <file>` | Reads [your config](../files.md) from that file instead of `BARN_CONFIG` or the default path                                                      |

Both can go before or after the command, so these are the same:

```sh
barn --json list
barn list --json
```

## Shared options

| Option               | On                                                    | Does                                                                                                                                                                                   |
| -------------------- | ----------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--recipe <name>`    | `new`, `start`, `switch`, `reopen`, `finish`, `reset` | Picks a recipe, even one that doesn't match the task. `new` and `start` remember it until the task is done, and other commands use it once                                             |
| `--no-recipe <name>` | The same                                              | Drops a recipe and its includes, wherever it comes from. It's remembered the same way, and a later drop removes an earlier pick                                                        |
| `--no-open`          | `start`, `switch`, `reopen`, `new --start`            | Skips the `open_session` [step](../config/steps.md#all-steps), as `--json` does                                                                                                        |
| `-- <args>`          | `start`, `switch`, `reopen`, `new --start`            | Passes the arguments to the harness, after the [arguments](../config/accounts.md#harness-arguments) your config and recipes set. See [Pass arguments to a harness](../../arguments.md) |

You can give `--recipe` and `--no-recipe` several times.

## Giving a task

A `<task>` is a task's name or a unique start of it. You can leave it out to pick from a list:

```sh
barn start fix-login
barn start fix        # if no other task starts with fix
barn start            # pick it from a list
```

`barn rm` takes only the exact name.

## Picking from a list

When you leave out a required `<task>`, Barn lets you pick it from a list with [fzf](https://github.com/junegunn/fzf). You can also pick the account for `barn switch` and the name for `barn recipe show`.

The list holds only what fits the command, such as the tasks *in progress* for `barn finish`.

Each task's `barn show` output appears beside the list. Without arguments, `barn switch` asks for the task and then the account.

The picker needs `fzf` and a terminal. It also works inside `cd "$(barn cd)"` but never opens with `--json`.

## Output styling

Barn drops bold and dim text when output doesn't go to a terminal. `--json`, `TERM=dumb` and the `NO_COLOR` [variable](https://no-color.org) drop it too.

## Exit codes

| Code | Meaning                                                                           |
| ---- | --------------------------------------------------------------------------------- |
| 0    | Success                                                                           |
| 1    | An error, printed on stderr as `barn: E### <message>`. See [Errors](../errors.md) |
| 2    | Bad arguments                                                                     |
| 130  | Escape or Ctrl-C in the [picker](#picking-from-a-list)                            |
