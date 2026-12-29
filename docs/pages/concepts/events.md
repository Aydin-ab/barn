# Events

An event is a [record](#record-format) of one change, such as a task finishing or an account hitting its limit. Barn appends each event to `events.jsonl` in [the state folder](../reference/files.md#state-folder), and `barn events` [prints](../reference/cli/status.md#barn-events) them.

## Kinds

| Kind                  | Raised by                                                                                   | Data                                                                                                                                       |
| --------------------- | ------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| `task.created`        | `barn new`, once `TASK.md` exists                                                           | `session_id` (null)                                                                                                                        |
| `task.started`        | `barn start`                                                                                | `work_dir` (where the session runs), `session_id`                                                                                          |
| `task.switched`       | `barn switch`, or `on_limit`                                                                | `from`, `to`, `session_id` (the new one), `previous_session_id` (the one switched from, or null)                                           |
| `task.finished`       | `barn finish`                                                                               | `session_id`, `stopped` (whether Barn stopped the session), `work_dir` (where it ran, or null)                                             |
| `task.reopened`       | `barn reopen`                                                                               | `session_id` (the one resumed, or the new one)                                                                                             |
| `task.restored`       | `barn restore`                                                                              | `session_id` (the one resumed, or the new one), `previous_session_id` (the one that had stopped)                                           |
| `task.restarted`      | `barn restart`                                                                              | `session_id` (the one resumed, or the new one), `previous_session_id` (the one it stopped)                                                 |
| `task.stopped`        | `barn watch`, when a session stops on its own on a harness that [can restore](../reference/harnesses.md) | `session_id` (the one that stopped)                                                                                                        |
| `task.reset`          | `barn reset`                                                                                | `session_id`, `stopped` and `work_dir`, as for `task.finished`                                                                             |
| `task.removed`        | `barn remove`                                                                               | `session_id` (the task's last, or null), `work_dir` (as for `task.finished`) and `path` (the folder the task was in)                       |
| `harness.limit`       | `barn watch`, when an account's usage reaches a limit                                       | `window` (such as `5-hour` or `weekly`), `used_percent`, `resets_at`, `status` (`allowed`, `allowed_warning`, `rejected` or `unknown`)     |
| `harness.reset`       | `barn watch`, once the `resets_at` of a `harness.limit` it raised has passed                | `window` and `resets_at`, as in that limit                                                                                                 |
| `barn.handler_failed` | A handler that failed                                                                       | `handler` (where it's set, such as `events."task.finished"[0] (shell)`), `step` or `event`, and `exit`. Never the handler's text or output |

A harness can add kinds of its own, and a `"*"` handler gets those too.

## Event handlers

A [handler](handlers.md) under `[events]` in your [config](../reference/config/index.md#events) runs after every event of one [kind](#kinds):

```toml
[events]
"task.finished" = { shell = 'echo "$BARN_TASK" >> ~/barn-done.log' }
```

A kind takes a handler or a list of them, and `"*"` matches every kind. Your config's handlers and each recipe's all run.

An event handler runs after the change, so it can't stop it. A handler that fails is logged as `barn.handler_failed`, and the command still succeeds. [React to a change](../customize/index.md#react-to-events) with handlers for common events.

## Sessionless events

`task.created`, `task.removed`, `harness.limit` and `harness.reset` have no task session, so a [message](handlers.md#send-to-a-new-session) on them starts a new one.

## Watcher events

The [watcher](usage-and-limits.md#watcher) logs `harness.limit`, `harness.reset` and `task.stopped`, so their handlers run only while it runs.

## Record format

Each event is one line of JSON:

```json
{"schema_version": 1, "kind": "task.started", "source": "barn", "time": "2026-12-20T09:00:00+01:00",
 "task": "fix-login", "account": "claude-code:work",
 "data": {"work_dir": "/home/you/barn-tasks/fix-login", "session_id": "46457969", "path": "/home/you/barn-tasks/fix-login"}}
```

Barn skips a line that isn't an event, or that's over 16 MiB.

| Field            | Type           | Meaning                                                                                |
| ---------------- | -------------- | -------------------------------------------------------------------------------------- |
| `schema_version` | int            | `1`. It goes up only when a field is renamed or removed, never for a new field or kind |
| `kind`           | string         | `<family>.<name>`, lowercase                                                           |
| `source`         | string         | `barn`, or the harness's name for `harness.*`                                          |
| `time`           | string         | ISO 8601 time with its offset                                                          |
| `task`           | string or null | The task's name                                                                        |
| `account`        | string or null | `harness:account`                                                                      |
| `data`           | object         | The data for the event's kind, or `{}` when it has none                                |

Every `task.*` event's `data` has the task's folder in `path` and its current session's id or null in `session_id`.

## Next

- [Handlers](handlers.md): the commands and messages that replace a step or react to an event.
