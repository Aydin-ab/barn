# Status and usage commands

Use these to see what's running, how close each account is to its limits, and what has happened.

`barn watch` also acts on the limits it finds.

## `barn status` (`barn`)

Run it to see where your tasks and accounts stand. It prints the dashboard: Barn's board, or the [view](../config/views.md) that `default_view` names.

```text
barn status [--view NAME] [--live] [--interval DURATION]
```

| Section | Shows |
|---|---|
| *In progress* | Each task with its account, folder and running time, longest first. `(stopped)` marks a task whose session stopped |
| *To do* | Each task, oldest first |
| *Done* | The last few: `recent_done` in your config, 5 by default |
| Accounts | Each account with its sign-in state and [usage](#usage-columns). `Limit` shows `at limit` when it's at one |

With `--json`, each task *in progress* has `running`: whether its session still runs, or `null` when the harness can't tell.

On a terminal, a table that's too wide is cut with `…` in its Folder column. Piped output and `--json` are never cut.

| Option | Does |
|---|---|
| `--view NAME` | Shows that view instead, for this run |
| `--live` | Redraws whenever what it shows changes, until Ctrl-C. It checks every 30 seconds, or at the [interval](../config/views.md#viewtoml) the view sets |
| `--interval DURATION` | Turns on `--live` and checks this often instead |

`--json` always prints Barn's board, so it takes none of them.

## `barn accounts`

Run it to see how close each account is to its limits.

```text
barn accounts [--refresh]
```

It prints whether each account is installed and signed in, its harness's version, and its usage and limits. `--refresh` reads usage now instead of reusing the last read.

The `Note` column shows why an account can't run tasks, such as `at limit` or `not signed in`. `--json` adds the check's full `detail`.

## Usage columns

The dashboard's Accounts table and `barn accounts` have one column per usage window the accounts report, such as `5-hour`, `Weekly` or `Spend limit`.

| Cell | Means |
|---|---|
| A percent and a time | How much is used, and when the window resets |
| `-` | The account reports usage, but not that window |
| `unknown` | Its usage couldn't be read |

When no account reports a window, there's a single `Usage` column of `unknown`.

Percentages round down, so only a window at its limit reads `100%`. `--json` keeps the exact number.

## `barn events`

Run it to look back at what happened.

```text
barn events [--tail N] [--since WHEN] [--until WHEN] [--kind K] [--task T] [--follow]
```

It prints [the event log](../events.md), newest last.

- `--tail N` prints the last N events, 20 by default.
- `--since WHEN` prints the events from then on, and `--until WHEN` the ones before then. With either, it prints every match unless you give `--tail`.
- `--kind K` prints the events of one kind.
- `--task T` prints one task's events, a removed task's included.
- `--follow` prints those events, then new ones as they come. `--tail 0 --follow` prints only new ones.

`WHEN` is a time or a [duration](../config/index.md#durations). A duration such as `3d` means that long ago.

| Time | Means |
|---|---|
| `2026-12-20` | That day's midnight, local time |
| `2026-12-20T14:30` or `2026-12-20T14:30:15` | That local time |
| `2026-12-21T16:14:30.807341+01:00`, or with `Z` for UTC | A full timestamp, as `--json` prints in `time` |

```sh
barn events --since 2h
barn events --since 2026-12-20 --until 2026-12-21    # all of December 20
barn events --since 1h --follow
```

## `barn watch`

Barn [starts a watcher on its own](../config/watch.md#watch) when a task needs one, so you rarely run it yourself.

```text
barn watch [--once] [--interval DURATION]
```

It watches accounts for usage limits, and runs until you stop it. Each event it logs runs its handlers:

| When | It |
|---|---|
| An account hits a limit | Logs `harness.limit`, then runs `on_limit` for each task *in progress* on that account |
| A limit resets | Logs `harness.reset` |
| A task's session stops | Logs `task.stopped` |

- `--once` checks once and stops.
- `--interval` sets how often it checks, in place of the `[watch] interval` [setting](../config/watch.md#watch).
- With `--once`, `--json` prints one object, with the events under `events`.

Only one watcher runs at a time, even with `--once`. Barn refuses a second one and names the running one's log.
