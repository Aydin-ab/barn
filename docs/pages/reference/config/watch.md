# Watch

How often `barn watch` checks usage, and whether Barn starts it for you.

## `[watch]`

Both keys are optional:

| Key | Default | Meaning |
|---|---|---|
| `every` | `"60s"` | How often `barn watch` checks whether an account's read is due, as a [duration](index.md#durations). Each account is read once per `usage_every`, or every 2 minutes near a limit |
| `auto` | `true` | Whether Barn starts `barn watch` in the background. It starts one when a command leaves a task *in progress*, a task *in progress* has an `on_limit` or a handler for `harness.limit`, `harness.reset` or `task.stopped`, from your config or its recipes (a `"*"` handler doesn't count), and none is running. That watcher stops once no task *in progress* needs it, and `false` never starts one |

A running `barn watch` keeps the config it started with.
