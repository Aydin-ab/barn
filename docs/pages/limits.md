# Handle usage limits

Handle usage limits so a task doesn't stall for hours when its account runs out. A usage limit caps how much an account can use a harness over a window, such as 5 hours or a week.

Barn reads each account's usage, shows how close each one is, and can move a task to another account at a limit.

## Check each account's usage

See each account's usage per window, when each window resets and whether it's `at limit`:

```sh
barn accounts
```

The dashboard shows the same usage. Add `--refresh` to read usage now instead of reusing [the last read](explanation/usage-and-limits.md#how-usage-is-read):

```sh
barn accounts --refresh
```

A read on Claude Code costs a little of the account's usage, and a read on Codex costs nothing. Grok Build doesn't [report usage](reference/harnesses.md), so its accounts show `unknown`.

## Move one task by hand

When an account nears its limit, switch a task yourself:

```sh
barn switch fix-login claude-code:personal
```

It continues in [a new session](tasks.md#switch-a-task-to-another-account) on the other account.

## Move tasks to another account at a limit

To have Barn move tasks off an account that hits a limit, set the `on_limit` step in [your config](reference/files.md):

```toml
[steps]
on_limit = { switch_to = "claude-code:personal" }
```

Each task *in progress* on that account then switches to `claude-code:personal`, as with `barn switch`. Barn [watches for limits](explanation/usage-and-limits.md#the-background-watcher) in the background while such a task is *in progress*.

## Move only some tasks

To move only the tasks you pick, put `on_limit` in a [recipe](recipes.md) instead of your config:

```toml
# ~/.config/barn/recipes/auto-switch/recipe.toml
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

A handler for the `harness.limit` event runs once per limit, however many tasks are on the account. Here it runs a script of yours:

```toml
[events]
"harness.limit" = { shell = '~/.config/barn/scripts/notify.sh "$BARN_ACCOUNT"' }
```

Barn runs the [watcher](explanation/usage-and-limits.md#the-background-watcher) in the background while a task is *in progress*. So the handler fires while you're away.

## Get notified when a limit resets

A handler for `harness.reset` runs once a limit's reset time passes:

```toml
[events]
"harness.reset" = { shell = '~/.config/barn/scripts/notify.sh "$BARN_ACCOUNT is back"' }
```

## Run the watcher yourself

Run the watcher in a terminal to see each limit as it finds one, until you stop it:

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

Only one watcher runs at a time.

!!! note

    A watcher keeps the config it started with, so restart yours after a config change. The one Barn starts picks up the change the next time it starts.

## Stop Barn from starting the watcher

Turn off the watcher Barn starts on its own:

```toml
[watch]
auto = false
```

Barn then raises `harness.limit`, `harness.reset` and `task.stopped` only while you run `barn watch` yourself.

## Read usage more or less often

Set how long a harness's usage read is reused:

```toml
[harness.claude-code]
usage_every = "10m"
```

A read is then reused for 10 minutes instead of 15.

!!! note

    The shortest you can set is 5 minutes, since Claude Code has to send a request to read usage.

Stop a harness's usage reads:

```toml
[harness.claude-code]
usage = "off"
```

Barn then sees no limit on that harness.
