# Work around usage limits

A usage limit caps how much an account can use a harness over a window such as 5 hours or a week. Barn shows how close each account is to its limits and can move a task to another account when its own hits one.

## Check each account's usage

See how much of each window an account has used, when the window resets and whether the account is `at limit`:

```sh
barn accounts
```

The dashboard shows the same usage. Add `--refresh` to read usage now instead of reusing [the last read](../concepts/usage-and-limits.md#how-barn-reads-usage):

```sh
barn accounts --refresh
```

!!! note

    A read costs a little of the account's usage on Claude Code and nothing on Codex. Grok Build doesn't [report usage](../reference/harnesses.md), so its accounts show `unknown`.

## Switch one task by hand

Switch a task yourself when its account nears a limit:

```sh
barn switch fix-login claude-code:personal
```

It continues in [a new session](../tasks.md#switch-a-task-to-another-account) on the other account.

## Switch tasks at a limit

Set the `on_limit` [step](../concepts/steps.md#replace-a-step) in [your config](../reference/files.md) to have Barn move tasks off an account that hits a limit:

```toml
[steps]
on_limit = { switch_to = "claude-code:personal" }
```

Each task *in progress* on that account then switches to `claude-code:personal` just as it would with `barn switch`. Barn [watches for limits](../concepts/usage-and-limits.md#the-watcher) in the background while a task with an `on_limit` is *in progress*.

## Choose which tasks switch

Put `on_limit` in a [recipe](../recipes.md) instead of your config to switch only the tasks you pick:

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

## Write your own rule

`switch_to` always moves a task to the same account. Your own rule is a shell command on `on_limit` that runs `barn switch` itself:

```toml
[steps]
on_limit = { shell = '~/.config/barn/scripts/on-limit.sh' }
```

This script switches tasks only during work hours, so at night they wait for the reset:

```sh
#!/bin/sh
hour=$(date +%H)
if [ "$hour" -ge 9 ] && [ "$hour" -lt 18 ]; then
  barn switch "$BARN_TASK" claude-code:personal --no-open
fi
```

It runs once for each task *in progress* on the account. A task whose handler prints nothing falls back to [the layer before](../concepts/recipes.md#how-layers-combine) or stays where it is.

## Get notified at a limit

A [handler](index.md) for the `harness.limit` [event](index.md#react-to-a-change) tells you about a limit but moves no task. It runs once per limit, however many tasks are on the account.

A handler for `harness.reset` runs once the limit's reset time passes:

```toml
[events]
"harness.limit" = { shell = '~/.config/barn/scripts/notify.sh "$BARN_ACCOUNT"' }
"harness.reset" = { shell = '~/.config/barn/scripts/notify.sh "$BARN_ACCOUNT is back"' }
```

Both run even while you're away because Barn keeps the [watcher](../concepts/usage-and-limits.md#the-watcher) running in the background while a task is *in progress*.

## Run the watcher yourself

Run the watcher in a terminal to see limits as it finds them:

```sh
barn watch
```

Add `--once` to check once and stop:

```sh
barn watch --once
```

The watcher checks every minute by default. You can change the interval with the `--interval` flag:

```sh
barn watch --interval 5m
```

Or in your config:

```toml
[watch]
interval = "5m"
```

Only one watcher runs at a time.

!!! note

    A watcher keeps the config it started with, so restart yours after a config change. Barn's own watcher picks up the change the next time it starts.

## Stop Barn from starting the watcher

Turn off the watcher Barn starts on its own:

```toml
[watch]
auto = false
```

Barn then runs `on_limit` and raises `harness.limit`, `harness.reset` and `task.stopped` only while you run `barn watch` yourself.

## Read usage more or less often

Barn reuses a usage read for 15 minutes by default. You can change that for each harness:

```toml
[harness.claude-code]
usage_interval = "10m"
```


You can also turn off a harness's usage reads:

```toml
[harness.claude-code]
usage = "off"
```

Barn then can't see or react to limits on that harness.
