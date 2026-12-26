# Status and usage commands

Use these to see what's running, how close each account is to its limits, and what has happened.

They print the dashboard, each account's usage and the event log. `barn watch` also acts on the limits it finds.

## `barn status` (`barn`)

Prints the dashboard: Barn's board, or the [view](../config/views.md) that `default_view` names.

```text
barn status [--view NAME] [--live] [--interval DURATION]
```

| Section | Shows |
|---|---|
| *In progress* | Each task with its account, folder and running time, longest first. `(stopped)` marks a task whose session stopped |
| *To do* | Each task, oldest first |
| *Done* | The last few: `recent_done` in your config, 5 by default |
| Accounts | Each account with its sign-in state and [usage](#usage-columns). `Limit` shows `at limit` when it's at one |

With `--json`, each task in progress has `running`, which says whether its session still runs. It's `null` when the harness can't tell.

On a terminal, a table that's too wide is cut with `…` in its Folder column. Piped output and `--json` are never cut.

| Option | Does |
|---|---|
| `--view NAME` | Shows that view instead, for this run |
| `--live` | Redraws whenever what it shows changes, until Ctrl-C. It checks every 30 seconds, or at the view's [`interval`](../config/views.md#viewtoml) |
| `--interval DURATION` | Turns on `--live` and checks this often instead |

`--json` always prints Barn's board, so it takes none of them.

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
| `2026-12-21T16:14:30.807341+01:00`, or with `Z` for UTC | A full timestamp, as `--json` prints in `time` |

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
barn watch [--once] [--interval DURATION]
```

Barn [starts a watcher on its own](../config/watch.md#watch) when a task needs one, so you rarely run it yourself.

The watcher runs until you stop it. Each event it logs runs its handlers:

| When | It |
|---|---|
| An account hits a limit | Logs `harness.limit`, then runs `on_limit` for each task *in progress* on that account |
| A limit resets | Logs `harness.reset` |
| A task's session stops | Logs `task.stopped` |

- `--once` checks once and stops.
- `--interval` sets how often it checks, instead of [`[watch] interval`](../config/watch.md#watch).
- `--json` prints one JSON event per line. With `--once`, it prints one object with the events under `events`.

Only one watcher runs at a time. Barn refuses a second one, even with `--once`, and names the running one's log.
