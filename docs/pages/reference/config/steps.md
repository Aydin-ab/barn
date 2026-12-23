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
| `queue` | `barn start`, before anything changes | Start now. A handler that exits non-zero refuses the start |
| `choose` | `barn start` without `--account` | `default_account` |
| `setup` | `barn start` and `reopen`, and `switch` when the session's folder is gone | `--folder`, else the task's `folder` key, else the task folder |
| `prompt` | `barn start` | "Do the task in TASK.md at `<path>`." |
| `open` | After a launch, unless `--no-open` or `--json` | Runs the harness's attach command in this terminal |
| `handoff` | `switch`, `reopen` | The prompt, plus "Continue where the last session stopped." |
| `on_limit` | When `barn watch` finds an account at a limit, once for each task *in progress* on it | Nothing |
| `finish` | `barn finish` | Nothing. A handler that exits non-zero stops the finish unless `--force` |

Three steps take a list of handlers. The others take one:

| Steps | Take |
|---|---|
| `intake`, `choose`, `setup`, `on_limit` | One handler |
| `prompt`, `handoff` | One message |
| `queue`, `open`, `finish` | A handler, or a list of them, run in order |

After `finish`, Barn stops the session unless `--keep-session`.

## `[events]`

Each line runs a handler, or a list of them, after every event of one kind:

```toml
[events]
"task.finished" = { shell = '~/.config/barn/log-done.sh "$BARN_TASK"' }
```

`"*"` matches every kind. [Events](../events.md) lists them. Barn refuses a `task.` or `barn.` kind it doesn't raise, such as `task.finsihed`. Other kinds are open, and `barn doctor` warns when no harness raises one.
