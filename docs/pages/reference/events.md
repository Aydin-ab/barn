# Events

An event records something that happened. Barn appends each one to `events.jsonl` in [the state folder](files.md#the-state-folder). `barn events` prints them, and [`[events]` handlers](config/steps.md#events) run on them.

## The record

Each event is one line of JSON:

```json
{"schema_version": 1, "kind": "task.started", "source": "barn", "at": "2026-12-20T09:00:00+01:00",
 "task": "fix-login", "account": "claude-code:work",
 "data": {"folder": "/home/you/barn-tasks/fix-login", "session": "46457969", "path": "/home/you/barn-tasks/fix-login"}}
```

| Field | Type | Meaning |
|---|---|---|
| `schema_version` | int | `1` |
| `kind` | string | `<family>.<name>`, lowercase |
| `source` | string | `barn`, or the harness's name for `harness.*` |
| `at` | string | ISO 8601 time with its offset |
| `task` | string or null | The task's name |
| `account` | string or null | `harness:account` |
| `data` | object | Per kind, below. `{}` when none |

Every `task.*` event's `data` has `path`, the task's folder, and `session`, the current session id or null. For `task.removed`, `path` is the folder the task was in.

## Kinds

Barn raises these kinds:

| Kind | Raised by | Data |
|---|---|---|
| `task.created` | `barn new`, once `TASK.md` exists. A prompt intake still running raises nothing | `session` (null) |
| `task.started` | `barn start` | `folder`, `session` |
| `task.switched` | `barn switch`, or `on_limit` | `from`, `to`, `session` (the new one), `previous_session` (the one switched from, or null) |
| `task.finished` | `barn finish` | `session` (the one stopped, or kept), `stopped`: true when Barn stopped the session, false with `--keep-session` or when the harness couldn't stop it, `folder`: where the session ran, or null |
| `task.ready` | `barn finish`, for each task *to do* that was waiting on the finished task in its `depends_on` and now waits on nothing | `after`: the task that finished |
| `task.reopened` | `barn reopen` | `session` (the one resumed, or the new one) |
| `task.restored` | `barn restore` | `session` (the one resumed, or the new one), `previous_session` (the one that had stopped) |
| `task.stopped` | `barn watch`, once it finds a task's session stopped on two checks in a row, so a session that `barn finish` stops never counts. Only on the harnesses that can tell whether a session runs, as [Supported harnesses](harnesses.md) lists | `session` (the one that stopped) |
| `task.reset` | `barn reset` | `session` (the one stopped or kept), `stopped` and `folder` as for `task.finished`, `stopped` also false with no session |
| `task.removed` | `barn rm` | `session` (the task's last, or null), `folder` as for `task.finished` |
| `harness.limit` | The harness, through `barn watch` | `window` (`5-hour`, `weekly` or another name the harness gives, as [Supported harnesses](harnesses.md) lists), `used_pct`, `resets_at`, `status` (what the harness reported: `allowed`, `allowed_warning` or `rejected`, or `unknown` when it gave none) |
| `harness.reset` | `barn watch`, once the `resets_at` of a `harness.limit` it raised has passed | `window` and `resets_at`, as in that limit |
| `barn.handler_failed` | A handler that failed | `handler` (where it's configured and its kind, such as `events."task.finished"[0] (shell)` or `steps.on_limit (switch_to)`, naming the recipe when it comes from one), `step` or `event`, `exit`. Never the handler's text or its output |

A harness can add kinds of its own. A `"*"` handler gets every kind, those included.

## What a handler receives

A shell handler reads the event as JSON on stdin. The JSON adds a top-level `vars` object with the `--var` values that the handler's file declares, `{}` when there are none. Barn never writes vars to the event log or keeps them on disk.

It also gets the run's values as `BARN_` variables, which [Values](config/values.md) lists.

A step handler gets an event of kind `step.<step>`, such as `step.setup`, made for it and never logged. It has `task`, `account` once chosen, and `data.path`. Its `data` also has `folder` once `setup` has answered, `text`, `link`, `type`, `priority` and `due` for `intake`, `command` for `launch`, `attach` for `open`, and the `harness.limit` data for `on_limit`.

This script, as a `task.finished` handler, appends each finished task to a log:

```sh
#!/bin/sh
# log-done.sh, next to your config
jq -r '"\(.at) \(.task) on \(.account)"' >> ~/barn-done.log
```

## Reading the log

`barn events` prints the log, as [its reference](cli.md#barn-events) says. The log itself follows a few rules:

- Lines are in the order they were appended. Two Barn runs at once can interleave lines but never split one.
- Barn never rotates or trims the log, which grows slowly at about 200 bytes a line. You can move it away at any time.
- `barn events` skips a line it can't parse, with a warning.
- Readers keep unknown fields and kinds, so a newer Barn's log reads in an older one.

## Versioning

A new optional field or a new kind keeps `schema_version` 1. Renaming or removing a field takes version 2.
