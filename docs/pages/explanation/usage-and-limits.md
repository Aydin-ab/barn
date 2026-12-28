# Why Barn watches usage

An account at its usage limit stops its sessions until the window resets. Barn watches each account's usage so that it can act for you when a limit hits.

```mermaid
flowchart LR
    watch["barn watch"] -->|reads usage| limit{{"Account at its limit"}}
    limit -->|once| event["harness.limit event"]
    limit -->|each task with an on_limit| moved["Moves to another account"]
    limit -->|each task without one| waits["Waits for the reset"]
```

## Why usage reads are shared

A usage read runs the harness, and on Claude Code it costs a little of the account's usage. Reading on every command would spend usage just to measure it.

So every part of Barn shares one recent read per account, and reads more often only when an account gets close to a limit.

## Why a watcher runs in the background

Barn acts only when you run a command, but a limit can hit while you're away. So `barn watch` runs in the background, and Barn starts it only while a task needs it.

Only one watcher runs at a time, so no limit is handled twice.

## Why each task decides at a limit

Tasks on one account rarely matter equally. An urgent task should move to an account with room, and the rest can wait for the reset.

So each task *in progress* runs its own `on_limit`. A recipe can give urgent tasks a switch while the others wait.

## Next

- [Work around usage limits](../customize/limits.md): set up a switch at a limit.
