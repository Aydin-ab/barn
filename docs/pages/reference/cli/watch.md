<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn watch`

Watches for usage limits and stopped sessions.

```text
barn watch [--once]
```

Barn [starts a watcher on its own](../../concepts/usage-and-limits.md#watcher) when a task needs one, so you rarely run it yourself. It runs until you end it. It logs each event it sees and runs that event's handlers:

- An account hits a limit: it logs `harness.limit`, then runs `on_limit` for each task *in progress* on that account.
- A limit resets: it logs `harness.reset`.
- A task's session stops: it logs `task.stopped`.

Only one watcher runs at a time, even with `--once`. `--json` prints each event on its own line, or one object with `--once`.

| Option   | Description         |
| -------- | ------------------- |
| `--once` | Check once and stop |
