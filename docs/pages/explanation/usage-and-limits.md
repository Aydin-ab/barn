# Usage and limits

An account that reaches its usage limit stops its sessions until the limit resets. Barn reads each account's usage, so it can see a limit coming and act for you.

```mermaid
flowchart LR
    watch["barn watch"] -->|reads usage| limit{{"Account at its limit"}}
    limit -->|once| event["harness.limit event"]
    limit -->|each task with an on_limit| moved["Moves to another account"]
    limit -->|each task without one| waits["Waits for the reset"]
```

## Why Barn reads usage sparingly

A usage read can cost a little of the account's usage. So every part of Barn shares one recent read per account, and Barn reads more often only when an account gets close to a limit.

## Why one watcher runs in the background

Barn acts only when you run a command, so `barn watch` runs in the background to notice a limit while you're away. Only one watcher runs at a time, so no limit is handled twice.

## Why each task decides at a limit

At a limit, each task *in progress* on that account runs its own `on_limit`. So tasks on one account can go different ways: urgent ones can move to a paid account while the rest wait for the reset.
