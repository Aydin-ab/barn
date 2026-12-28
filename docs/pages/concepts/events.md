# Events

An event is a record of one change, such as a task finishing or an account hitting its limit. Barn appends each event to the event log, and [`barn events`](../reference/cli/status.md#barn-events) prints it.

## React to an event

A [handler](handlers.md) under [`[events]`](../reference/config/index.md#events) runs after every event of one kind:

```toml
[events]
"task.finished" = { shell = 'echo "$BARN_TASK" >> ~/barn-done.log' }
```

A kind takes a handler or a list of them, and `"*"` matches every kind. Your config's handlers and each recipe's all run.

An event handler runs after the change, so it can't stop it. A handler that fails is logged as `barn.handler_failed`, and the command still succeeds. [Customize Barn](../customize/index.md#react-to-a-change) has handlers for common events.

## Events with no session

`task.created`, `task.removed`, `harness.limit` and `harness.reset` have no task session to send a message to. A [message](handlers.md#where-a-message-goes) on them starts a new session.

## Events from the watcher

The [watcher](usage-and-limits.md#the-watcher) logs `harness.limit`, `harness.reset` and `task.stopped`, so their handlers run only while it runs.

[Events](../reference/events.md) lists every kind with its data, and the record Barn writes.
