<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# Status and usage commands

## `barn status` (`barn`)

Prints the dashboard.

```text
barn status [--view NAME] [--live] [--interval DURATION]
```

It shows Barn's board, or the [view](../../concepts/views.md) that `--view` or `default_view` names. The board has four sections:

- *In progress*: each task with its account, folder and running time, longest first. `(stopped)` marks a task whose session stopped.
- *To do*: each task, oldest first.
- *Done*: the last 5 tasks.
- *Accounts*: each account's sign-in state and [usage](#usage-columns). `Limit` shows `at limit` when the account is at one.

A table too wide for the terminal is cut with `…` in its Folder column. Piped output and `--json` are never cut.

`--json` prints Barn's own board, so it doesn't combine with `--view`, `--live` or `--interval`.

| Option                | Description                                                                                                |
| --------------------- | ---------------------------------------------------------------------------------------------------------- |
| `--view NAME`         | Show this view instead of `default_view`                                                                   |
| `--live`              | Redraw whenever the dashboard changes, until Ctrl-C                                                        |
| `--interval DURATION` | Check this often, such as `30s` or `15m`, which turns on `--live` (default: the view's interval, or `30s`) |

## `barn accounts`

Shows each account's usage and limits.

```text
barn accounts [--refresh]
```

It prints whether each account is installed and signed in, its harness's version, and its usage and limits. The `Note` column says why an account can't run tasks, such as `at limit` or `not signed in`.

| Option      | Description                                     |
| ----------- | ----------------------------------------------- |
| `--refresh` | Read usage now instead of reusing the last read |

### Usage columns

The dashboard's *Accounts* table and `barn accounts` have one column per [usage window](../../customize/limits.md) the accounts report, such as `5-hour`, `Weekly` or `Spend limit`. A cell shows one of these:

- A percent and a time: how much is used, and when the window resets.
- `-`: the account reports usage, but not that window.
- `unknown`: its usage couldn't be read.

A single `Usage` column of `unknown` shows when no account reports a window. Percentages round down, so only a window at its limit reads `100%`. `--json` keeps the exact number.

## `barn events`

Prints the event log.

```text
barn events [--tail N] [--task TASK] [--follow]
```

It prints [the event log](../events.md), newest last. `--json --follow` prints one event per line.

[Filter `--json`'s output](../../customize/index.md#look-through-the-event-log) to pick one kind or a time span.

| Option        | Description                                                          |
| ------------- | -------------------------------------------------------------------- |
| `--tail N`    | Print the last N events (default 20)                                 |
| `--task TASK` | Print only this task's events, even after it was removed             |
| `--follow`    | Then print new events as they come, or only new ones with `--tail` 0 |

## `barn watch`

Watches for usage limits and stopped sessions.

```text
barn watch [--once] [--interval DURATION]
```

Barn [starts a watcher on its own](../../concepts/usage-and-limits.md#the-watcher) when a task needs one, so you rarely run it yourself. It runs until you end it and logs each event it sees, which runs that event's handlers:

- An account hits a limit: it logs `harness.limit`, then runs `on_limit` for each task *in progress* on that account.
- A limit resets: it logs `harness.reset`.
- A task's session stops: it logs `task.stopped`.

Only one watcher runs at a time, even with `--once`. `--json` prints each event on its own line, or one object with `--once`.

| Option                | Description                                                                                       |
| --------------------- | ------------------------------------------------------------------------------------------------- |
| `--once`              | Check once and stop                                                                               |
| `--interval DURATION` | Check this often, such as `30s` or `2h40m` (default: the watch interval in your config, or `60s`) |

## Next

- [Recipe and cookbook commands](recipes.md): check what a recipe runs, and install cookbooks.
