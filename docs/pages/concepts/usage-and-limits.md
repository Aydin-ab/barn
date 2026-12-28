# Usage and limits

A usage limit caps how much an account can use its harness over a window, such as 5 hours or a week. An account at its limit can't run sessions until the window resets.

## Usage windows

Each account reports its windows, such as `5-hour`, `Weekly` or `Spend limit`, each with how much is used and when it resets. An account is at a limit when one of its windows is. `barn accounts` and the dashboard show each window as a [usage column](../reference/cli/status.md#usage-columns).

Grok Build doesn't report usage, so its accounts show `unknown`.

## How Barn reads usage

Barn reads an account's usage by running its harness, at a [cost](../reference/harnesses.md#usage-reads) that depends on the harness.

The dashboard, `barn accounts` and the watcher share one read per account, and reuse it for the [usage interval](../reference/config/index.md#harnessharness). Barn reads every 2 minutes instead when a window would reach its limit within 30 minutes. It checks an account that isn't installed or signed in every time.

`barn accounts --refresh` reads now. `usage = "off"` turns a harness's reads off, and Barn then can't see its limits.

## The watcher

`barn watch` catches limits and stopped sessions while you're away. Barn starts it in the background while a task *in progress* needs it.

A task needs it when it has an `on_limit` [step](steps.md) or a handler for `harness.limit`, `harness.reset` or `task.stopped`. A `"*"` handler doesn't count.

The watcher checks at the [watch interval](../reference/config/index.md#watch). Only one runs at a time, and it keeps the config it started with. `auto = false` stops Barn from starting it, so Barn sees limits only while you run `barn watch` yourself.

## At a limit

The watcher finds an account at a limit, then:

1. Logs one `harness.limit` [event](events.md) for the account.
2. Runs `on_limit` once for each task *in progress* on it. A task without one stays on its account.

It logs `harness.reset` once the limit's reset time passes.

`on_limit` decides what happens to each task, such as a [switch](handlers.md#switch_to) to another account. The events tell you about the account: `harness.limit` when it hits a limit, and `harness.reset` when it's back.

[Work around usage limits](../customize/limits.md) with both.

## Next

- [Work around usage limits](../customize/limits.md): switch tasks before an account runs out.
- [Why Barn watches usage](../explanation/usage-and-limits.md): the reasons behind the watcher.
