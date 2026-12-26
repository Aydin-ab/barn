# Watch

Barn runs a watcher in the background to catch usage limits and stopped sessions while you're away. The watcher is `barn watch`, which checks every minute.

`[watch]` sets how often it checks, and whether Barn starts it for you.

## `[watch]`

| Key | Default | Meaning |
|---|---|---|
| `interval` | `"60s"` | How often the watcher checks for limits, resets and stopped sessions, as a [duration](index.md#durations). It reads an account's usage again only after [`usage_interval`](accounts.md#usage-reads) |
| `auto` | `true` | Whether Barn starts `barn watch` in the background |

With `auto`, Barn starts a watcher when a task *in progress* needs one, and stops it once none does.

A task needs one when it has an `on_limit`, or a handler for `harness.limit`, `harness.reset` or `task.stopped`. A `"*"` handler doesn't count.

A running `barn watch` keeps the config it started with.
