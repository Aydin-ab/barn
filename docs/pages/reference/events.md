# Events

An event is a record of one change, such as a task finishing or an account hitting its limit. Barn appends each event to `events.jsonl` in [the state folder](files.md#state-folder).

[Handlers](../concepts/handlers.md) under `[events]` [react to events](../concepts/events.md#event-handlers) as they happen, and `barn events` prints them later.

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
| `task.stopped`        | `barn watch`, when a session stops on its own on a harness that [can restore](harnesses.md) | `session_id` (the one that stopped)                                                                                                        |
| `task.reset`          | `barn reset`                                                                                | `session_id`, `stopped` and `work_dir`, as for `task.finished`                                                                             |
| `task.removed`        | `barn remove`                                                                               | `session_id` (the task's last, or null), `work_dir` (as for `task.finished`) and `path` (the folder the task was in)                       |
| `harness.limit`       | `barn watch`, when an account's usage reaches a limit                                       | `window` (such as `5-hour` or `weekly`), `used_percent`, `resets_at`, `status` (`allowed`, `allowed_warning`, `rejected` or `unknown`)     |
| `harness.reset`       | `barn watch`, once the `resets_at` of a `harness.limit` it raised has passed                | `window` and `resets_at`, as in that limit                                                                                                 |
| `barn.handler_failed` | A handler that failed                                                                       | `handler` (where it's set, such as `events."task.finished"[0] (shell)`), `step` or `event`, and `exit`. Never the handler's text or output |

A harness can add kinds of its own, and a `"*"` handler gets every kind including those.

## Handler input

A shell handler reads the event as JSON on stdin. It also gets [variables](variables.md) such as `BARN_TASK` in its environment.

## Step events

A step's shell handler reads an event that Barn makes for it and never logs. For example, `setup_folder` reads this one:

```json
{"schema_version": 1, "kind": "step.setup_folder", "source": "barn", "time": "2026-12-20T09:00:00+01:00",
 "task": "fix-login", "account": "claude-code:work",
 "data": {"path": "/home/you/barn-tasks/fix-login", "session_id": null}}
```

`account` is null until `choose_account` has picked one. `data` ends with `session_id`, the session the step is about, as [`BARN_SESSION`](variables.md) gives it, or null.

| Step                                | `data` adds                                                                   |
| ----------------------------------- | ----------------------------------------------------------------------------- |
| `write_task`                        | `text`                                                                        |
| `start_message`, `continue_message` | `work_dir`                                                                    |
| `check_launch`                      | `command`: the launching command, such as `start`                             |
| `open_session`                      | `work_dir` and `attach`. `attach` is the command that attaches to the session |
| `on_limit`                          | The `harness.limit` event's `data`                                            |
