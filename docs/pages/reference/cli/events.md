<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn events`

Prints the event log.

```text
barn events [--tail N] [--task TASK] [--follow]
```

It prints [the event log](../../concepts/events.md), newest last. `--json --follow` prints one event per line.

[Filter](../../customize/index.md#read-the-event-log) the `--json` output to pick one kind or a time span.

| Option        | Description                                                          |
| ------------- | -------------------------------------------------------------------- |
| `--tail N`    | Print the last N events (default 20)                                 |
| `--task TASK` | Print only this task's events, even after it was removed             |
| `--follow`    | Then print new events as they come, or only new ones with `--tail` 0 |
