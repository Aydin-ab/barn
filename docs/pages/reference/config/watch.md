# Watch

`barn watch` is the watcher Barn runs in the background to catch usage limits and stopped sessions while you're away.

## `[watch]`

| Key        | Default | Meaning                                                                                                                                                                                        |
| ---------- | ------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `interval` | `"60s"` | How often the watcher checks for limits, resets and stopped sessions, as a [duration](index.md#durations). It reuses each account's [usage read](accounts.md#usage-reads) for `usage_interval` |
| `auto`     | `true`  | Whether Barn runs `barn watch` in the background while a task *in progress* needs it                                                                                                           |

A task needs the watcher when it has an `on_limit` or a handler for `harness.limit`, `harness.reset` or `task.stopped`. A `"*"` handler doesn't count.

A running `barn watch` keeps the config it started with.
