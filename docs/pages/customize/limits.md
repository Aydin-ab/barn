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

Each task *in progress* on that account then switches to `claude-code:personal`, as `barn switch` would. The [watcher](../concepts/usage-and-limits.md#the-watcher) catches the limit even while you're away.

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

It runs once for each task *in progress* on the account.

## Get notified at a limit

A [handler](index.md) for the `harness.limit` [event](../concepts/events.md) tells you about a limit but moves no task. A handler for `harness.reset` runs once the limit's reset time passes:

```toml
[events]
"harness.limit" = { shell = '~/.config/barn/scripts/notify.sh "$BARN_ACCOUNT"' }
"harness.reset" = { shell = '~/.config/barn/scripts/notify.sh "$BARN_ACCOUNT is back"' }
```

## Run the watcher yourself

Run the watcher in a terminal to see limits as it finds them:

```sh
barn watch
```

Add `--once` to check once and stop:

```sh
barn watch --once
```

Change how often it checks with `--interval`:

```sh
barn watch --interval 5m
```

Or in your config:

```toml
[watch]
interval = "5m"
```

!!! note

    Restart your watcher after you change your config. Barn's own watcher picks up the change the next time it starts.

## Stop Barn from starting the watcher

Turn off the watcher Barn starts on its own:

```toml
[watch]
auto = false
```

Barn then catches limits and stopped sessions only while you run `barn watch` yourself.

## Read usage more or less often

Change how long Barn reuses a usage read, for each harness:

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

## Next

- [Make your own dashboard](../views.md): show your tasks and each account's usage your way.
