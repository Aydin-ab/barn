# Watch

How often `barn watch` checks usage, and whether Barn starts it for you.

## `[watch]`

| Key | Default | Meaning |
|---|---|---|
| `every` | `"60s"` | How often `barn watch` checks whether an account's poll is due. A [duration](index.md#durations). Each account is polled once per `usage_every`, or every 2 minutes near a limit |
| `auto` | `true` | Whether Barn starts `barn watch` in the background. It does when a command leaves a task *in progress*, any task *in progress* has an `on_limit`, from the config or its own recipes, and none is running. That one stops once no task with an `on_limit` is *in progress*. `false` never starts one. Any value but `true` or `false` is `E005` |

Any other key is `E005`. A running `barn watch` keeps the config it started with.
