# Events

An event is a [record](../reference/events.md#record-format) of one change, such as a task finishing or an account hitting its limit. Barn appends each event to the event log, which `barn events` [prints](../reference/cli/status.md#barn-events).

## Event handlers

A [handler](handlers.md) under `[events]` in your [config](../reference/config/index.md#events) runs after every event of one [kind](../reference/events.md#kinds):

```toml
[events]
"task.finished" = { shell = 'echo "$BARN_TASK" >> ~/barn-done.log' }
```

A kind takes a handler or a list of them, and `"*"` matches every kind. Your config's handlers and each recipe's all run.

An event handler runs after the change, so it can't stop it. A handler that fails is logged as `barn.handler_failed`, and the command still succeeds. [React to a change](../customize/index.md#react-to-events) with handlers for common events.

## Sessionless events

`task.created`, `task.removed`, `harness.limit` and `harness.reset` have no task session to send a message to. A [message](handlers.md#targets) on them starts a new session.

## Watcher events

The [watcher](usage-and-limits.md#watcher) logs `harness.limit`, `harness.reset` and `task.stopped`, so their handlers run only while it runs.

## Next

- [Handlers](handlers.md): the commands and messages that replace a step or react to an event.
