# Handle usage limits

See how close each account is to its limits, and move tasks off one that reaches them.

## See how close each account is

```sh
barn accounts
```

Each account shows its usage per window, when the window resets, and `at limit` when it's at one. The dashboard shows the same usage.

`barn accounts --refresh` reads usage now instead of reusing [the last read](explanation.md#how-usage-is-read). Grok Build doesn't report usage, so it shows as `unknown`.

## Move one task by hand

When an account is close to its limit, switch the task yourself:

```sh
barn new fix-login "Login fails after token refresh" --priority high
barn start fix-login
barn switch fix-login claude-code:personal
```

The task stays in progress, in [a new session](tasks.md#switch-a-task-to-another-account) on the other account.

## Move tasks to another account at a limit

Set the `on_limit` step in [your config](reference/files.md):

```toml
[steps]
on_limit = { switch_to = "claude-code:personal" }
```

When an account hits a limit, each of its tasks in progress switches to `claude-code:personal`, as with `barn switch`. Barn [watches for limits](explanation.md#the-background-watcher) in the background while such a task is in progress.

## Move only some tasks

Put `on_limit` in a [recipe](recipes.md) instead of your config, and pick it for the tasks that should move:

```sh
barn start fix-login --recipe auto-switch
```

Only those tasks switch at a limit. A task with no `on_limit` stays where it is. This `auto-switch` is the [small recipe](cookbooks.md#write-a-cookbook) in the cookbook guide.

## Get notified at a limit

Add a handler for the `harness.limit` event. It runs once per limit, however many tasks are on the account:

```toml
[events]
"harness.limit" = { shell = '~/.config/barn/notify.sh "$BARN_ACCOUNT"' }
```

The event is raised only while `barn watch` runs. Without an `on_limit`, Barn doesn't start it, so [run it yourself](#run-the-watcher-yourself).

## Run the watcher yourself

```sh
barn watch
```

It runs until you stop it, and prints each limit as it finds one. Only one runs at a time.

- `barn watch --once` polls once and stops.
- `--every 5m`, or `every` under `[watch]` in your config, sets how often it checks whether a read is due. The default is 60 seconds.

A running watcher keeps the config it started with. After a change to your config, restart yours. The one Barn starts picks the change up the next time it starts.

## Stop Barn from starting the watcher

```toml
[watch]
auto = false
```

Limits are then seen only while you run `barn watch` yourself.

## Read usage more or less often

```toml
[harness.claude-code]
usage_every = "10m"
```

A read is then reused for 10 minutes instead of 15, or for 2 minutes near a limit. `usage = "off"` in the same table stops the reads, and Barn then sees no limit on that harness.
