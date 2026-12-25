# Events

Use events to react to what happens, such as a task finishing or an account hitting its limit. You can also look back at them later. An event is a record of one change.

Barn appends each event to `events.jsonl` in [the state folder](files.md#the-state-folder). `barn events` prints them, and [`[events]` handlers](config/steps.md#events) run on them.

## The record

Each event is one line of JSON:

```json
{"schema_version": 1, "kind": "task.started", "source": "barn", "at": "2026-12-20T09:00:00+01:00",
 "task": "fix-login", "account": "claude-code:work",
 "data": {"folder": "/home/you/barn-tasks/fix-login", "session": "46457969", "path": "/home/you/barn-tasks/fix-login"}}
```

| Field | Type | Meaning |
|---|---|---|
| `schema_version` | int | `1`. It goes up only when a field is renamed or removed, never for a new field or kind |
| `kind` | string | `<family>.<name>`, lowercase |
| `source` | string | `barn`, or the harness's name for `harness.*` |
| `at` | string | ISO 8601 time with its offset |
| `task` | string or null | The task's name |
| `account` | string or null | `harness:account` |
| `data` | object | Per kind, below. `{}` when none |

Every `task.*` event's `data` has `path` and `session`. `path` is the task's folder. `session` is its current session id, or null.

## Kinds

| Kind | Raised by | Data |
|---|---|---|
| `task.created` | `barn new`, once `TASK.md` exists | `session` (null) |
| `task.started` | `barn start` | `folder`, `session` |
| `task.switched` | `barn switch`, or `on_limit` | `from`, `to`, `session` (the new one), `previous_session` (the one switched from, or null) |
| `task.finished` | `barn finish` | `session`, `stopped` (whether Barn stopped the session), `folder` (where it ran, or null) |
| `task.ready` | `barn finish`, for each task *to do* that now waits on nothing | `after`: the task that finished |
| `task.reopened` | `barn reopen` | `session` (the one resumed, or the new one) |
| `task.restored` | `barn restore` | `session` (the one resumed, or the new one), `previous_session` (the one that had stopped) |
| `task.stopped` | `barn watch`, when a session stops on its own on a harness that [can restore](harnesses.md) | `session` (the one that stopped) |
| `task.reset` | `barn reset` | `session`, `stopped` and `folder`, as for `task.finished` |
| `task.removed` | `barn rm` | `session` (the task's last, or null), `folder` (as for `task.finished`) and `path` (the folder the task was in) |
| `harness.limit` | The harness, through `barn watch` | `window` (such as `5-hour` or `weekly`), `used_pct`, `resets_at`, `status` (`allowed`, `allowed_warning`, `rejected` or `unknown`) |
| `harness.reset` | `barn watch`, once the `resets_at` of a `harness.limit` it raised has passed | `window` and `resets_at`, as in that limit |
| `barn.handler_failed` | A handler that failed | `handler` (where it's set, such as `events."task.finished"[0] (shell)`), `step` or `event`, and `exit`. Never the handler's text or output |

A harness can add kinds of its own. A `"*"` handler gets every kind, those included.

## What a handler receives

A shell handler reads the event as JSON on stdin. The JSON adds a `vars` key with the `--var` values its file declares. It also gets [variables](config/variables.md) such as `BARN_TASK` in its environment.

Barn never writes `vars` to the event log.

## Step events

A step's shell handler reads an event made for it, which Barn never logs. This one is for `setup`:

```json
{"schema_version": 1, "kind": "step.setup", "source": "barn", "at": "2026-12-20T09:00:00+01:00",
 "task": "fix-login", "account": "claude-code:work",
 "data": {"path": "/home/you/barn-tasks/fix-login"},
 "vars": {"ticket": "AB-12"}}
```

`account` is null until `choose` has picked one. Some steps add to `data`:

| Step | `data` adds |
|---|---|
| `intake` | `text`, `link`, `type`, `priority` and `due` |
| `prompt`, `handoff` | `folder` |
| `launch` | `command`: the launching command, such as `start` |
| `open` | `folder` and `attach`. `attach` is the command that attaches to the session |
| `on_limit` | The `harness.limit` event's `data` |
