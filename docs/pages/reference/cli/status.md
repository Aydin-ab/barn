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
| *In progress* | Each task, its account, its folder and how long it has run, longest first, with `(stopped)` after a task whose session stopped |
| *To do* | Each task with its priority, due date and what it's waiting on, with `(missing)` after a name no task has |
| *Done* | The last few: `recent_done` in your config, 5 by default |
| Accounts | Each account, whether it's signed in, its [usage](#usage-columns), and `at limit` under `Limit` when it's at one |

With `--json`, each task in progress has `running`: whether its session still runs, or `null` when its harness can't tell.

On a terminal, a table that's too wide is cut with `…` in its Folder and Waiting on columns. Piped output and `--json` are never cut.

## `barn accounts`

Shows each account's state and usage.

```text
barn accounts [--refresh]
```

It prints whether each account is installed and signed in, its harness's version, and its usage and limits. `--refresh` reads usage now instead of reusing the last read.

The last column, `Note`, shows `at limit`, or why an account can't run tasks: `not installed`, `not signed in` or `can't tell if signed in`. `--json` adds the check's full `detail`.

## Usage columns

The dashboard's Accounts table and `barn accounts` have one column per usage window the accounts report, such as `5-hour`, `Weekly` or `Spend limit`. The shortest window comes first, and one with no length, such as a spend limit, comes last.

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
- `--follow` prints those events, then new ones as they come, one JSON object per line with `--json`. `--tail 0 --follow` prints only new ones.

`WHEN` is a [duration](../config/index.md#durations), meaning that long ago (`30m`, `3d`, `2h40m`), or a time:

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

It reads each account's usage once per [`usage_every`](../config/accounts.md#usage-reads) until you stop it. It logs the events it finds, such as `harness.limit`, and runs their handlers.

Then it runs `on_limit` for each task *in progress* on an account at its limit. It also raises `harness.reset` once a limit's reset time passes, and `task.stopped` when a task's session stops.

- `--once` checks once and stops.
- `--json` prints one JSON event per line, like `barn events --follow`. With `--once`, it prints one JSON object, with the events under `events`.
- `--every` sets how often it checks whether a read is due, as a [duration](../config/index.md#durations). The default is `[watch] every`, 60 seconds unless you set it.

Only one runs at a time: Barn refuses another, even with `--once`, and names the running one and its log. Barn also [starts one on its own](../config/watch.md#watch) when a task needs it.
