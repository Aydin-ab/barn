# Watch

To catch usage limits and stopped sessions while you're away, Barn runs a watcher in the background. The watcher is `barn watch`, which checks every minute.

`[watch]` sets how often it checks, and whether Barn starts it for you.

## `[watch]`

| Key | Default | Meaning |
|---|---|---|
| `every` | `"60s"` | How often `barn watch` checks whether a usage read is due, as a [duration](index.md#durations) |
| `auto` | `true` | Whether Barn starts `barn watch` in the background |

Each account is read once per [`usage_every`](accounts.md#usage-reads), or every 2 minutes near a limit.

With `auto`, Barn starts a watcher when a task *in progress* needs one, and stops it once none does.

A task needs one when it has an `on_limit`, or a handler for `harness.limit`, `harness.reset` or `task.stopped`. A `"*"` handler doesn't count.

A running `barn watch` keeps the config it started with.
