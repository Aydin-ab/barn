# Usage and limits

Read this to see how Barn knows an account is near its limit, and what it does then. Each harness [reports usage](../reference/harnesses.md) in its own way.

## How usage is read

Claude Code reports its limits only with a model reply. So Barn makes the smallest call it can: it asks Haiku to reply "ok". Each read costs a little of the account's own usage.

Because a read can cost something, the dashboard, `barn accounts` and `barn watch` share one read per account. They reuse it for 15 minutes, or for [`usage_interval`](../reference/config/accounts.md#usage-reads).

A fixed 15 minutes would miss a limit that's close. So when a window would reach its limit within 30 minutes, a read is reused for only 2 minutes. Barn judges that from the faster of the recent rise and the window's average, to catch a burst as well as a steady climb.

## The background watcher

`barn watch` checks usage and sessions while you're away, so a limit or a stopped session doesn't go unseen. It costs reads, so Barn runs it only while a task [needs it](../reference/config/watch.md#watch).

Only one watcher runs at a time, so a limit is never handled twice. It checks every 60 seconds whether a read is due, and reuses a read the dashboard just made.

## What happens at a limit

The watcher logs one `harness.limit` event for the account. Then each task *in progress* on it runs its own `on_limit`, from your config or a recipe it gets. A task with none stays where it is.

Running it per task lets tasks on one account go different ways: urgent ones to a paid account, the others left to wait for the reset. A recipe picked for one task sets that task's `on_limit` and no other's.

For something to do once per limit, such as a notification, use an `[events]` handler on `harness.limit`.
