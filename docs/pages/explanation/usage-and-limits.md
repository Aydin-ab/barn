# Usage and limits

Barn reads each account's usage to know when it nears its limit. Each harness [reports usage](../reference/harnesses.md) its own way.

## How usage is read

Claude Code reports its limits only alongside a model reply, so Barn makes the smallest call it can by asking Haiku to reply "ok".

Each read costs a little of the account's own usage. That's why the dashboard, `barn accounts` and `barn watch` share one read per account and reuse it for 15 minutes or for the `usage_interval` you [set](../reference/config/accounts.md#usage-reads).

A fixed 15 minutes could miss a limit that's close. When a window would reach its limit within 30 minutes, Barn reuses a read for only 2 minutes.

It judges this by the faster of the recent rise and the window's average so that it catches a burst as well as a steady climb.

## The background watcher

`barn watch` checks usage and sessions while you're away so that no limit or stopped session goes unseen. Because it costs reads, Barn runs it only while a task [needs it](../reference/config/watch.md#watch).

Only one watcher runs at a time, so no limit is handled twice. It checks whether a read is due every `[watch] interval`, which defaults to 60 seconds.

## What happens at a limit

The watcher logs one `harness.limit` event for the account. Each task *in progress* on that account then runs its own `on_limit` from your config or one of its recipes, and a task without one stays where it is.

Because `on_limit` runs per task, tasks on the same account can go different ways. Urgent ones can move to a paid account while the rest wait for the reset. A recipe picked for one task sets the `on_limit` of that task alone.

Use an `[events]` [handler](../reference/config/steps.md#events) on `harness.limit` for a notification or anything else that should happen once per limit.
