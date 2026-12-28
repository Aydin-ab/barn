# Steps and events

You can change what Barn does at each step of a task's life and run your own handlers after an event.

A step is one decision or action in a command. An event is a change Barn logs, such as a finished task.

You set both with [handlers](handlers.md) under `[steps]` and `[events]`, in your config or a [recipe](recipes.md).

## `[steps]`

Each line replaces a step's default:

```toml
[steps]
open_session = { shell = 'tmux new-window "$BARN_ATTACH"' }
```

`false` puts a step back to Barn's own default.

### All steps

| Step               | Trigger                                                                                                                 | Default                                                                    |
| ------------------ | ----------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------- |
| `write_task`       | `barn new`                                                                                                              | Writes `TASK.md` from the command's text                                   |
| `choose_account`   | `barn start` without `--account`                                                                                        | `default_account`                                                          |
| `check_launch`     | Before anything changes when `barn start`, `switch`, `reopen`, `restore` or a switch by `barn watch` launches a session | No check, so every launch goes ahead                                       |
| `setup_folder`     | `barn start`, and `switch`, `reopen` and `restore` when the session's folder is gone                                    | `--work-dir`, else the task's `work_dir` key, else the task folder         |
| `start_message`    | `barn start`                                                                                                            | "Do the task in TASK.md at `<path>`."                                      |
| `open_session`     | After `barn start`, `switch` or `reopen` launches, unless `--no-open` or `--json`                                       | Runs the harness's attach command in this terminal                         |
| `continue_message` | `switch`, `reopen`, `restore`                                                                                           | `start_message`'s default, plus "Continue where the last session stopped." |
| `on_limit`         | When `barn watch` finds an account at a limit, once for each task *in progress* on it                                   | Nothing, so the task stays on its account                                  |
| `check_finish`     | `barn finish`                                                                                                           | No check, so the task always finishes                                      |

### Value types

| Steps                                                                                           | Take                                      |
| ----------------------------------------------------------------------------------------------- | ----------------------------------------- |
| `write_task`, `choose_account`, `setup_folder`, `start_message`, `continue_message`, `on_limit` | One [handler](handlers.md)                |
| `check_launch`, `open_session`, `check_finish`                                                  | A handler or a list of them, run in order |

## `[events]`

Each line runs a handler or a list of them after every event of one kind:

```toml
[events]
"task.finished" = { shell = 'echo "$BARN_TASK" >> ~/barn-done.log' }
```

`"*"` matches every [kind](../events.md#kinds).
