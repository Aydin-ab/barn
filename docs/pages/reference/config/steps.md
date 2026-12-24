# Steps and events

What Barn does at each step of a task, and on each event.

## `[steps]`

Each line replaces a step's default with a [handler](handlers.md):

```toml
[steps]
open = { shell = 'tmux new-window "$BARN_ATTACH"' }
```

`prompt` and `handoff` take a [message](handlers.md#messages) instead. `false` puts a step back to Barn's own default.

### The nine steps

Barn runs each step at one point of a task's life:

| Step | When | Default |
|---|---|---|
| `intake` | `barn new` | Writes `TASK.md` from the command's text and flags |
| `choose` | `barn start` without `--account` | `default_account` |
| `launch` | Before every launch: `barn start`, `switch`, `reopen`, `restore`, and a switch by `barn watch`. It runs once the account is known, before anything changes | Launch. A handler that exits non-zero refuses the launch |
| `setup` | `barn start`, and `switch`, `reopen` and `restore` when the session's folder is gone | `--folder`, else the task's `folder` key, else the task folder |
| `prompt` | `barn start` | "Do the task in TASK.md at `<path>`." |
| `open` | After `barn start`, `switch` or `reopen` launches, unless `--no-open` or `--json` | Runs the harness's attach command in this terminal |
| `handoff` | `switch`, `reopen`, `restore` | The prompt, plus "Continue where the last session stopped." |
| `on_limit` | When `barn watch` finds an account at a limit, once for each task *in progress* on it | Nothing |
| `finish` | `barn finish` | Nothing. A handler that exits non-zero stops the finish unless `--force` |

Three steps take a list of handlers. The others take one:

| Steps | Take |
|---|---|
| `intake`, `choose`, `setup`, `on_limit` | One handler |
| `prompt`, `handoff` | One message |
| `launch`, `open`, `finish` | A handler, or a list of them, run in order |

After `finish`, Barn stops the session unless `--keep-session`.

## `[events]`

Each line runs a handler, or a list of them, after every event of one kind:

```toml
[events]
"task.finished" = { shell = 'echo "$BARN_TASK" >> ~/barn-done.log' }
```

`"*"` matches every kind, and [Events](../events.md) lists them. Barn refuses a `task.` or `barn.` kind it doesn't raise, such as `task.finsihed`. Other kinds are open, and `barn doctor` warns when no harness raises one.
