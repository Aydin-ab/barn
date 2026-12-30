<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# CLI

`barn <command> --help` prints the same details as these pages.

## Commands

### Setup

| Command                            | Does                                       |
| ---------------------------------- | ------------------------------------------ |
| [`barn init`](init.md)             | Writes a starter config                    |
| [`barn doctor`](doctor.md)         | Checks your setup, or one task's `TASK.md` |
| [`barn config`](config.md)         | Prints your config                         |
| [`barn completion`](completion.md) | Prints a tab-completion script             |

### Tasks

A [task](../../concepts/tasks.md) is a folder in your [tasks folder](../files.md#tasks-folder) that holds a `TASK.md`.

| Command                    | Does                                    |
| -------------------------- | --------------------------------------- |
| [`barn new`](new.md)       | Creates a task                          |
| [`barn list`](list.md)     | Lists the tasks to do and in progress   |
| [`barn show`](show.md)     | Shows a task                            |
| [`barn edit`](edit.md)     | Opens a task's `TASK.md` in your editor |
| [`barn cd`](cd.md)         | Prints a task's folder                  |
| [`barn remove`](remove.md) | Deletes a task                          |

### Sessions

A [session](../../concepts/sessions.md) is one run of an agent on a task, in a harness.

| Command                      | Does                                    |
| ---------------------------- | --------------------------------------- |
| [`barn start`](start.md)     | Starts a task                           |
| [`barn attach`](attach.md)   | Opens a task's session in this terminal |
| [`barn switch`](switch.md)   | Moves a task to another account         |
| [`barn restart`](restart.md) | Stops a task's session and resumes it   |
| [`barn finish`](finish.md)   | Marks a task done                       |
| [`barn reopen`](reopen.md)   | Takes a done task back to in progress   |
| [`barn restore`](restore.md) | Brings back sessions that stopped       |
| [`barn reset`](reset.md)     | Puts a task back in to do               |

### Status and usage

| Command                             | Does                                          |
| ----------------------------------- | --------------------------------------------- |
| [`barn status` (`barn`)](status.md) | Prints the dashboard                          |
| [`barn accounts`](accounts.md)      | Shows each account's usage and limits         |
| [`barn events`](events.md)          | Prints the event log                          |
| [`barn watch`](watch.md)            | Watches for usage limits and stopped sessions |

### Recipes and cookbooks

A [recipe](../../concepts/recipes.md) is a folder with a `recipe.toml`. A [cookbook](../../cookbooks.md) is a git repository of recipes and views.

| Command                                      | Does                                    |
| -------------------------------------------- | --------------------------------------- |
| [`barn recipe list`](recipe-list.md)         | Lists every recipe with its description |
| [`barn recipe show`](recipe-show.md)         | Shows what a recipe would run           |
| [`barn recipe new`](recipe-new.md)           | Creates a recipe                        |
| [`barn cookbook add`](cookbook-add.md)       | Installs a cookbook                     |
| [`barn cookbook update`](cookbook-update.md) | Updates cookbooks                       |
| [`barn cookbook remove`](cookbook-remove.md) | Deletes a cookbook                      |
| [`barn cookbook check`](cookbook-check.md)   | Checks a cookbook before you share it   |

## Global options

| Option            | Does                                                              |
| ----------------- | ----------------------------------------------------------------- |
| `-h`, `--help`    | Show this help message and exit                                   |
| `--version`       | Show program's version number and exit                            |
| `--json`          | Print JSON for scripts                                            |
| `--config CONFIG` | Use this config file instead of `BARN_CONFIG` or the default path |

`--json` and `--config` go before or after the command.

## Picking from a list

Leave out a required `<task>` and Barn lets you pick it from a list with [fzf](https://github.com/junegunn/fzf). The account for `barn switch` and the name for `barn recipe show` work the same way.

The list holds only what fits the command, such as the tasks *in progress* for `barn finish`. Each task's `barn show` output appears beside it.

The picker needs `fzf` and a terminal. It works inside `cd "$(barn cd)"` but never opens with `--json`.

## Output styling

Barn drops bold and dim text when output doesn't go to a terminal. `--json`, `TERM=dumb` and the `NO_COLOR` [variable](https://no-color.org) drop it too.

## Exit codes

| Code | Meaning                                                               |
| ---- | --------------------------------------------------------------------- |
| 0    | Success                                                               |
| 1    | An [error](../errors.md), printed on stderr as `barn: E### <message>` |
| 2    | Bad arguments                                                         |
| 130  | Escape or Ctrl-C in the [picker](#picking-from-a-list)                |
