# Steps and events

You can change what Barn does at each step of a task's life and run your own handlers after an event.

A step is one decision or action in a command. An event is a change Barn logs, such as a finished task.

You set both with [handlers](handlers.md) under `[steps]` and `[events]`, in your config or a [recipe](recipes.md).

## `[steps]`

Each line replaces a step's default:

```toml
[steps]
open = { shell = 'tmux new-window "$BARN_ATTACH"' }
```

`false` puts a step back to Barn's own default.

### All steps

| Step       | Trigger                                                                                                                 | Default                                                            |
| ---------- | ----------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------ |
| `intake`   | `barn new`                                                                                                              | Writes `TASK.md` from the command's text                           |
| `choose`   | `barn start` without `--account`                                                                                        | `default_account`                                                  |
| `launch`   | Before anything changes when `barn start`, `switch`, `reopen`, `restore` or a switch by `barn watch` launches a session | No check, so every launch goes ahead                               |
| `setup`    | `barn start`, and `switch`, `reopen` and `restore` when the session's folder is gone                                    | `--work-dir`, else the task's `work_dir` key, else the task folder |
| `prompt`   | `barn start`                                                                                                            | "Do the task in TASK.md at `<path>`."                              |
| `open`     | After `barn start`, `switch` or `reopen` launches, unless `--no-open` or `--json`                                       | Runs the harness's attach command in this terminal                 |
| `handoff`  | `switch`, `reopen`, `restore`                                                                                           | The prompt, plus "Continue where the last session stopped."        |
| `on_limit` | When `barn watch` finds an account at a limit, once for each task *in progress* on it                                   | Nothing, so the task stays on its account                          |
| `finish`   | `barn finish`                                                                                                           | No check, so the task always finishes                              |

### Value types

| Steps                                   | Take                                      |
| --------------------------------------- | ----------------------------------------- |
| `intake`, `choose`, `setup`, `on_limit` | One handler                               |
| `prompt`, `handoff`                     | One [message](handlers.md#messages)       |
| `launch`, `open`, `finish`              | A handler or a list of them, run in order |

## `[events]`

Each line runs a handler or a list of them after every event of one kind:

```toml
[events]
"task.finished" = { shell = 'echo "$BARN_TASK" >> ~/barn-done.log' }
```

`"*"` matches every [kind](../events.md#kinds).
