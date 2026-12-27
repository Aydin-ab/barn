# Status and usage commands



## `barn status` (`barn`)

`barn status` prints the dashboard. It shows Barn's board unless `default_view` names a [view](../config/views.md) to show instead.

```text
barn status [--view NAME] [--live] [--interval DURATION]
```

| Section       | Shows                                                                                                                |
| ------------- | -------------------------------------------------------------------------------------------------------------------- |
| *In progress* | Each task with its account, folder and running time, longest first. `(stopped)` marks a task whose session stopped   |
| *To do*       | Each task, oldest first                                                                                              |
| *Done*        | The last 5 tasks                                                                                                     |
| Accounts      | Each account with its sign-in state and [usage](#usage-columns). `Limit` shows `at limit` when the account is at one |

With `--json`, each task *in progress* has a `running` key that says whether its session still runs. It's `null` when the harness can't tell.

On a terminal, a table that's too wide is cut with `…` in its Folder column. Piped output and `--json` are never cut.

| Option                | Does                                                                                                                                                              |
| --------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--view NAME`         | Shows that view for this run                                                                                                                                      |
| `--live`              | Redraws the dashboard whenever it changes until you press Ctrl-C. It checks every 30 seconds unless the view sets another [interval](../config/views.md#viewtoml) |
| `--interval DURATION` | Turns on `--live` and checks this often instead                                                                                                                   |

`--json` always prints Barn's board, so you can't combine it with these options.

## `barn accounts`

`barn accounts` shows how close each account is to its limits.

```text
barn accounts [--refresh]
```

It prints whether each account is installed and signed in, its harness's version, and its usage and limits. `--refresh` reads usage now instead of reusing the last read.

The `Note` column shows why an account can't run tasks, such as `at limit` or `not signed in`. `--json` adds the check's full `detail`.

## Usage columns

The dashboard's Accounts table and `barn accounts` have one column per [usage window](../../limits.md) the accounts report, such as `5-hour`, `Weekly` or `Spend limit`.

| Cell                 | Means                                          |
| -------------------- | ---------------------------------------------- |
| A percent and a time | How much is used, and when the window resets   |
| `-`                  | The account reports usage, but not that window |
| `unknown`            | Its usage couldn't be read                     |

When no account reports a window, there's a single `Usage` column of `unknown`.

Percentages round down, so only a window at its limit reads `100%`. `--json` keeps the exact number.

## `barn events`

`barn events` prints [the event log](../events.md) with the newest event last.

```text
barn events [--tail N] [--task T] [--follow]
```

- `--tail N` prints the last N events, 20 by default.
- `--task T` prints one task's events, even if the task was removed.
- `--follow` prints those events, then new ones as they come. `--tail 0 --follow` prints only new ones.

To pick one kind or a time span, [filter `--json`'s output](../../events.md#look-through-the-event-log).

## `barn watch`

Barn [starts a watcher on its own](../config/watch.md#watch) when a task needs one, so you rarely run it yourself.

```text
barn watch [--once] [--interval DURATION]
```

Until you end it, it watches accounts for usage limits and sessions that stop on their own. Each event it logs also runs the handlers for that event:

| When                    | It                                                                                     |
| ----------------------- | -------------------------------------------------------------------------------------- |
| An account hits a limit | Logs `harness.limit`, then runs `on_limit` for each task *in progress* on that account |
| A limit resets          | Logs `harness.reset`                                                                   |
| A task's session stops  | Logs `task.stopped`                                                                    |

- `--once` checks once and stops.
- `--interval` sets how often it checks, in place of the `[watch] interval` [setting](../config/watch.md#watch).
- With `--once`, `--json` prints one object, with the events under `events`.

Only one watcher runs at a time, even with `--once`.
