# Status and usage commands

Use these to see what's running, how close each account is to its limits, and what has happened.

They print the dashboard, each account's usage and the event log. `barn watch` also acts on the limits it finds.

## `barn status` (`barn`)

Prints the dashboard.

```text
barn status
```

| Section | Shows |
|---|---|
| *In progress* | Each task with its account, folder and running time, longest first. `(stopped)` marks a task whose session stopped |
| *To do* | Each task with its priority, due date and what it waits on. `(missing)` marks a name no task has |
| *Done* | The last few: `recent_done` in your config, 5 by default |
| Accounts | Each account with its sign-in state and [usage](#usage-columns). `Limit` shows `at limit` when it's at one |

With `--json`, each task in progress has `running`, which says whether its session still runs. It's `null` when the harness can't tell.

On a terminal, a table that's too wide is cut with `…` in its Folder and Waiting on columns. Piped output and `--json` are never cut.

## `barn accounts`

Shows each account's state and usage.

```text
barn accounts [--refresh]
```

It prints whether each account is installed and signed in, its harness's version, and its usage and limits. `--refresh` reads usage now instead of reusing the last read.

The `Note` column shows `at limit`, or why an account can't run tasks, such as `not signed in`. `--json` adds the check's full `detail`.

## Usage columns

The dashboard's Accounts table and `barn accounts` have one column per usage window the accounts report, such as `5-hour`, `Weekly` or `Spend limit`. The shortest window comes first. A spend limit comes last, since it has no length.

| Cell | Means |
|---|---|
| A percent and a time | How much is used, and when the window resets |
| `-` | The account reports usage, but not that window |
| `unknown` | Its usage couldn't be read |

When no account reports a window, there's a single `Usage` column of `unknown`.

Percentages round down, so only a window at its limit reads `100%`. `--json` keeps the exact number.

## `barn events`

Prints the event log.

```text
barn events [--tail N] [--since WHEN] [--until WHEN] [--kind K] [--task T] [--follow]
```

It prints [the event log](../events.md), newest last.

- `--tail N` prints the last N events, 20 by default.
- `--since WHEN` prints the events from then on, and `--until WHEN` the ones before then. With either, there's no limit of 20 unless you give `--tail`.
- `--kind K` prints the events of one kind.
- `--task T` prints one task's events, a removed task's included.
- `--follow` prints those events, then new ones as they come. With `--json`, it prints one JSON object per line. `--tail 0 --follow` prints only new ones.

`WHEN` is a time or a [duration](../config/index.md#durations). A duration such as `3d` means that long ago. A time takes one of these forms:

| Form | Means |
|---|---|
| `2026-12-20` | That day's midnight |
| `2026-12-20T14:30` or `2026-12-20T14:30:15` | That time |
| `2026-12-21T16:14:30.807341+01:00`, or with `Z` for UTC | A full timestamp, as `--json` prints in `at` |

With no zone, a time is local.

For example:

```sh
barn events --since 2h
barn events --since 2026-12-20 --until 2026-12-21    # all of December 20
barn events --since 1h --follow
```

## `barn watch`

Watches accounts for usage limits.

```text
barn watch [--once] [--every DURATION]
```

It reads each account's usage once per [`usage_every`](../config/accounts.md#usage-reads) until you stop it. When an account hits a limit, it logs a `harness.limit` event and runs `on_limit` for each task *in progress* on that account.

It also logs `harness.reset` when a limit resets, and `task.stopped` when a task's session stops. Each event runs its handlers.

- `--once` checks once and stops.
- `--json` prints one JSON event per line, like `barn events --follow`. With `--once`, it prints one JSON object that lists the events under `events`.
- `--every` sets how often it checks whether a read is due, as a [duration](../config/index.md#durations). The default is `[watch] every`, 60 seconds unless you set it.

Only one watcher runs at a time, so Barn refuses a second one, even with `--once`. The refusal names the running watcher and its log. Barn also [starts one on its own](../config/watch.md#watch) when a task needs it.
