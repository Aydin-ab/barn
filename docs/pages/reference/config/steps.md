# Steps and events

Change what Barn does at a step of a task's life, or act on an event once something has happened. A step is one decision or action in a command, and an event is a change Barn logs, such as a finished task.

You set both with [handlers](handlers.md), under `[steps]` and `[events]`, in your config or in a recipe.

## `[steps]`

Each line replaces a step's default:

```toml
[steps]
open = { shell = 'tmux new-window "$BARN_ATTACH"' }
```

`prompt` and `handoff` take a [message](handlers.md#messages) instead.

`false` puts a step back to Barn's own default.

### All steps

| Step | Trigger | Default |
|---|---|---|
| `intake` | `barn new` | Writes `TASK.md` from the command's text and flags |
| `choose` | `barn start` without `--account` | `default_account` |
| `launch` | Before each launch: `barn start`, `switch`, `reopen`, `restore`, and a switch by `barn watch` | No check, so every launch goes ahead |
| `setup` | `barn start`, and `switch`, `reopen` and `restore` when the session's folder is gone | `--folder`, else the task's `folder` key, else the task folder |
| `prompt` | `barn start` | "Do the task in TASK.md at `<path>`." |
| `open` | After `barn start`, `switch` or `reopen` launches, unless `--no-open` or `--json` | Runs the harness's attach command in this terminal |
| `handoff` | `switch`, `reopen`, `restore` | The prompt, plus "Continue where the last session stopped." |
| `on_limit` | When `barn watch` finds an account at a limit, once for each task *in progress* on it | Nothing, so the task stays on its account |
| `finish` | `barn finish` | No check, so the task always finishes |

- `launch` runs once the account is known and before anything changes, so a handler that exits non-zero stops the launch.
- A `finish` handler that exits non-zero stops the finish, unless `--force`.
- After `finish`, Barn stops the session unless `--keep-session`.

### What a step takes

| Steps | Take |
|---|---|
| `intake`, `choose`, `setup`, `on_limit` | One handler |
| `prompt`, `handoff` | One message |
| `launch`, `open`, `finish` | A handler, or a list of them, run in order |

## `[events]`

Each line runs a handler, or a list of them, after every event of one kind:

```toml
[events]
"task.finished" = { shell = 'echo "$BARN_TASK" >> ~/barn-done.log' }
```

`"*"` matches every [kind](../events.md#kinds).
