# Events

An event records something that happened. Barn appends each to `events.jsonl` in [the state folder](files.md#the-state-folder), `barn events` prints them, and [`[events]` handlers](config/steps.md#events) run for each event of their kind.

## The record

```json
{"schema_version": 1, "kind": "task.started", "source": "barn", "at": "2026-12-20T09:00:00+01:00",
 "task": "fix-login", "account": "claude-code:work",
 "data": {"folder": "/home/you/Tasks/in-progress/fix-login", "session": "46457969", "path": "/home/you/Tasks/in-progress/fix-login"}}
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

Every `task.*` event's `data` carries `path`, the task folder after the change (for `task.removed`, the folder it was in), and `session`, the current session id or null.

## Kinds

| Kind | Raised by | Data |
|---|---|---|
| `task.created` | `barn new`, once `TASK.md` exists. A prompt intake still running raises nothing | `session` (null) |
| `task.started` | `barn start` | `folder`, `session` |
| `task.switched` | `barn switch`, or `on_limit` | `from`, `to`, `session` (the new one), `previous_session` (the one switched from, or null) |
| `task.finished` | `barn finish` | `session` (the one stopped, or kept), `stopped`: true when Barn stopped the session, false with `--keep-session` or when the harness couldn't stop it |
| `task.reopened` | `barn reopen` | `session` (the one resumed, or the new one) |
| `task.reset` | `barn reset` | `session` (the one stopped or kept), `stopped` as for `task.finished`, also false with no session |
| `task.removed` | `barn rm` | `session` (the task's last, or null) |
| `harness.limit` | The harness, through `barn watch` | `window` (`5-hour`, `weekly` or another name the harness gives, as [Supported harnesses](harnesses.md) lists), `used_pct`, `resets_at`, `status` (what the harness reported: `allowed`, `allowed_warning` or `rejected`, or `unknown` when it gave none) |
| `barn.handler_failed` | A handler that failed | `handler` (where it's configured and its kind, such as `events."task.finished"[0] (shell)` or `steps.on_limit (switch_to)`, naming the recipe when it comes from one), `step` or `event`, `exit`. Never the handler's text or its output |

Kinds are an open set: a harness can add its own, and a `"*"` handler gets every kind, unknown ones included.

## What a handler receives

A shell handler reads the event as JSON on stdin, plus a top-level `vars` object holding the command's `--var` values (`{}` when none). Vars are only in this payload, and in the `$BARN_VAR_<KEY>` that a shell command, a prompt or a message names: Barn never writes them to the event log or any file.

It also gets the run's values as `BARN_` variables. [Values](config/values.md) lists them.

A step handler gets an event of kind `step.<step>`, such as `step.setup`, built for the handler and never logged. It carries `task`, `account` once chosen, and `data.path`, plus `folder` once `setup` has answered, `text` and `link` for `intake`, `attach` for `open`, and the data of the `harness.limit` for `on_limit`.

```sh
#!/bin/sh
# log-done.sh, next to your config: append each finished task to a log
jq -r '"\(.at) \(.task) on \(.account)"' >> ~/barn-done.log
```

## Reading the log

```sh
barn events                    # the last 20, newest last
barn events --tail 100 --kind harness.limit
barn events --since 3d         # all of the last three days
barn events --task fix-login --json
barn events --follow --json    # one JSON event per line, as they come
```

- Lines are in the order they were appended. Two Barn runs at once can interleave lines but never split one.
- Barn never rotates or trims the log. At about 200 bytes a line it grows slowly. You can move it away at any time.
- A line that won't parse is skipped by `barn events` with a warning.
- Readers keep unknown fields and kinds, so a newer Barn's log reads in an older one.

## Versioning

A new optional field or a new kind keeps `schema_version` 1. Renaming or removing a field takes version 2.
