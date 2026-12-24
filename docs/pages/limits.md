# Handle usage limits

See how close each account is to its limits, and move tasks off one that reaches them.

## Check each account's usage

You can see each account's usage per window, when each window resets, and whether it's `at limit`:

```sh
barn accounts
```

The dashboard shows the same usage. Add `--refresh` to read usage now instead of reusing [the last read](explanation.md#how-usage-is-read):

```sh
barn accounts --refresh
```

A harness that doesn't report usage shows as `unknown`. [Supported harnesses](reference/harnesses.md) says which.

## Move one task by hand

When an account is close to its limit, you can switch a task yourself:

```sh
barn switch fix-login claude-code:personal
```

It continues in [a new session](tasks.md#switch-a-task-to-another-account) on the other account.

## Move tasks to another account at a limit

You can have Barn move tasks off an account that hits a limit. Set the `on_limit` step in [your config](reference/files.md):

```toml
[steps]
on_limit = { switch_to = "claude-code:personal" }
```

Each task *in progress* on that account then switches to `claude-code:personal`, as with `barn switch`. Barn [watches for limits](explanation.md#the-background-watcher) in the background while such a task is *in progress*.

## Move only some tasks

You can move only the tasks you pick. Put `on_limit` in a [recipe](recipes.md) instead of your config, such as `~/.config/barn/recipes/auto-switch/recipe.toml`:

```toml
description = "Move tasks to another account at a usage limit"

[steps]
on_limit = { switch_to = "claude-code:personal" }
```

Then pick it for those tasks:

```sh
barn start fix-login --recipe auto-switch
```

A task with no `on_limit` stays where it is.

## Get notified at a limit

You can run a command of your own once per limit, however many tasks are on the account. Add a handler for the `harness.limit` event. Here it runs a script of yours:

```toml
[events]
"harness.limit" = { shell = '~/.config/barn/scripts/notify.sh "$BARN_ACCOUNT"' }
```

Barn runs the [watcher](explanation.md#the-background-watcher) in the background for it while a task is *in progress*, so it fires while you're away.

## Get notified when a limit resets

You can also run a command once a limit's reset time passes, with a handler for `harness.reset`:

```toml
[events]
"harness.reset" = { shell = '~/.config/barn/scripts/notify.sh "$BARN_ACCOUNT is back"' }
```

## Run the watcher yourself

You can run the watcher in a terminal. It prints each limit as it finds one, until you stop it:

```sh
barn watch
```

Add `--once` to check once and stop:

```sh
barn watch --once
```

Add `--every 5m` to check every 5 minutes instead of every minute:

```sh
barn watch --every 5m
```

Or set it in your config:

```toml
[watch]
every = "5m"
```

Only one watcher runs at a time. It keeps the config it started with, so restart yours after you change the config. The one Barn starts picks up the change the next time it starts.

## Stop Barn from starting the watcher

You can turn off the watcher Barn starts on its own:

```toml
[watch]
auto = false
```

Barn then raises `harness.limit`, `harness.reset` and `task.stopped` only while you run `barn watch` yourself.

## Read usage more or less often

You can set how long a harness's usage read is reused:

```toml
[harness.claude-code]
usage_every = "10m"
```

A read is then reused for 10 minutes instead of 15, or for 2 minutes near a limit. The shortest you can set is 5 minutes.

!!! note

    Each Claude Code read is a small request on the account, since Claude Code has no request-free way to read usage yet. Barn can lower the minimum once Anthropic offers one.

You can stop a harness's usage reads:

```toml
[harness.claude-code]
usage = "off"
```

Barn then sees no limit on that harness.
