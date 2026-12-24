# Watch

How often `barn watch` checks usage, and whether Barn starts it for you.

## `[watch]`

| Key | Default | Meaning |
|---|---|---|
| `every` | `"60s"` | How often `barn watch` checks whether a usage read is due, as a [duration](index.md#durations) |
| `auto` | `true` | Whether Barn starts `barn watch` in the background |

Each account is read once per `usage_every`, or every 2 minutes near a limit, as [Usage reads](accounts.md#usage-reads) says.

With `auto`, Barn starts a watcher when a command leaves a task *in progress*, none is running, and a task *in progress* has an `on_limit` or a handler for `harness.limit`, `harness.reset` or `task.stopped`. A `"*"` handler doesn't count. That watcher stops once no task *in progress* needs it.

A running `barn watch` keeps the config it started with.
