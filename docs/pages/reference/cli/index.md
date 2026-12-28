<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# CLI

Each action is a subcommand of `barn`, such as `barn start`. `barn <command> --help` prints the same details as these pages.

## Commands

| Command                                                   | Does                                          |
| --------------------------------------------------------- | --------------------------------------------- |
| [`barn new`](tasks.md#barn-new)                           | Creates a task                                |
| [`barn list`](tasks.md#barn-list)                         | Lists the tasks to do and in progress         |
| [`barn show`](tasks.md#barn-show)                         | Shows a task                                  |
| [`barn edit`](tasks.md#barn-edit)                         | Opens a task's `TASK.md` in your editor       |
| [`barn cd`](tasks.md#barn-cd)                             | Prints a task's folder                        |
| [`barn remove`](tasks.md#barn-remove)                     | Deletes a task                                |
| [`barn start`](sessions.md#barn-start)                    | Starts a task                                 |
| [`barn attach`](sessions.md#barn-attach)                  | Opens a task's session in this terminal       |
| [`barn switch`](sessions.md#barn-switch)                  | Moves a task to another account               |
| [`barn restart`](sessions.md#barn-restart)                | Stops a task's session and resumes it         |
| [`barn finish`](sessions.md#barn-finish)                  | Marks a task done                             |
| [`barn reopen`](sessions.md#barn-reopen)                  | Takes a done task back to in progress         |
| [`barn restore`](sessions.md#barn-restore)                | Brings back sessions that stopped             |
| [`barn reset`](sessions.md#barn-reset)                    | Puts a task back in to do                     |
| [`barn status` (`barn`)](status.md#barn-status-barn)      | Prints the dashboard                          |
| [`barn accounts`](status.md#barn-accounts)                | Shows each account's usage and limits         |
| [`barn events`](status.md#barn-events)                    | Prints the event log                          |
| [`barn watch`](status.md#barn-watch)                      | Watches for usage limits and stopped sessions |
| [`barn recipe show`](recipes.md#barn-recipe-show)         | Shows what a recipe would run                 |
| [`barn cookbook add`](recipes.md#barn-cookbook-add)       | Installs a cookbook                           |
| [`barn cookbook update`](recipes.md#barn-cookbook-update) | Updates cookbooks                             |
| [`barn cookbook remove`](recipes.md#barn-cookbook-remove) | Deletes a cookbook                            |
| [`barn init`](setup.md#barn-init)                         | Writes a starter config                       |
| [`barn doctor`](setup.md#barn-doctor)                     | Checks your setup, or one task's `TASK.md`    |
| [`barn config`](setup.md#barn-config)                     | Prints your config                            |
| [`barn completion`](setup.md#barn-completion)             | Prints a tab-completion script                |

## Global options

| Option            | Does                                                                        |
| ----------------- | --------------------------------------------------------------------------- |
| `-h`, `--help`    | Show this help message and exit                                             |
| `--version`       | Show program's version number and exit                                      |
| `--json`          | Print JSON for scripts                                                      |
| `--config CONFIG` | Read the config from this file instead of `BARN_CONFIG` or the default path |

`--json` and `--config` go before or after the command.

## Picking from a list

Leave out a required `<task>` and Barn lets you pick it from a list with [fzf](https://github.com/junegunn/fzf). The account for `barn switch` and the name for `barn recipe show` work the same way.

The list holds only what fits the command, such as the tasks *in progress* for `barn finish`. Each task's `barn show` output appears beside it.

The picker needs `fzf` and a terminal. It works inside `cd "$(barn cd)"` but never opens with `--json`.

## Output styling

Barn drops bold and dim text when output doesn't go to a terminal. `--json`, `TERM=dumb` and the [`NO_COLOR`](https://no-color.org) variable drop it too.

## Exit codes

| Code | Meaning                                                                           |
| ---- | --------------------------------------------------------------------------------- |
| 0    | Success                                                                           |
| 1    | An error, printed on stderr as `barn: E### <message>`. See [Errors](../errors.md) |
| 2    | Bad arguments                                                                     |
| 130  | Escape or Ctrl-C in the [picker](#picking-from-a-list)                            |

## Next

- [Task commands](tasks.md): create, list, show, edit and remove tasks.
