# Steps

A step is one decision or action inside a command, such as the account a task starts on. Each step has a plain default, and a [handler](handlers.md) can replace it.

## All steps

| Step               | When                                                                                                                    | Default                                                                    | Its handler's answer                          |
| ------------------ | ----------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------- | --------------------------------------------- |
| `write_task`       | `barn new`                                                                                                              | Writes `TASK.md` from the command's text                                   | The `TASK.md` it writes                       |
| `choose_account`   | `barn start` without `--account`                                                                                        | `default_account`                                                          | The account it prints                         |
| `check_launch`     | Before anything changes when `barn start`, `switch`, `reopen`, `restore` or a switch by `barn watch` launches a session | No check, so every launch goes ahead                                       | Its exit status: non-zero refuses the launch  |
| `setup_folder`     | `barn start`, and `switch`, `reopen` and `restore` when the session's folder is gone                                    | `--work-dir`, else the task's `work_dir`, else the task folder             | The folder it prints                          |
| `start_message`    | `barn start`                                                                                                            | "Do the task in TASK.md at `<path>`."                                      | The message it prints                         |
| `open_session`     | After `barn start`, `switch` or `reopen` launches, unless `--no-open` or `--json`                                       | Opens the session in this terminal                                         | None, since it acts                           |
| `continue_message` | `switch`, `reopen`, `restore`                                                                                           | `start_message`'s default, plus "Continue where the last session stopped." | The message it prints                         |
| `on_limit`         | When `barn watch` finds an account at a limit, once for each task *in progress* on it                                   | Nothing, so the task stays on its account                                  | Any output, which says it dealt with the task |
| `check_finish`     | `barn finish`                                                                                                           | No check, so the task always finishes                                      | Its exit status: non-zero refuses the finish  |

An empty answer falls back to the default, or to [the layer before](recipes.md#how-layers-combine).

## Steps that answer and steps that act

A step that answers a question takes one handler, since a question has one answer. A step that acts takes a handler or a list of them, run in order:

| Steps                                                                                           | Take                        |
| ----------------------------------------------------------------------------------------------- | --------------------------- |
| `write_task`, `choose_account`, `setup_folder`, `start_message`, `continue_message`, `on_limit` | One handler                 |
| `check_launch`, `open_session`, `check_finish`                                                  | A handler or a list of them |

## Replace a step

Set a step under `[steps]` in your [config](../reference/config/index.md#steps) or a [recipe](recipes.md):

```toml
[steps]
open_session = { shell = 'tmux new-window "$BARN_ATTACH"' }
```

`false` puts a step back to Barn's own default. [Customize Barn](../customize/index.md#replace-a-default) with a handler for each step.

A step's shell handler reads a [step event](../reference/events.md#step-events), which Barn never logs.

## Next

- [Handlers](handlers.md): the commands and messages that replace a step or react to an event.
