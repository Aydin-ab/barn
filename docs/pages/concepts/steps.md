# Steps

A step is one decision or action inside a command, such as the account a task starts on. Each step has a plain default, and a [handler](handlers.md) can replace it.

## All steps

| Step               | When                                                                                                           | Default                                                                    | Its handler's answer                          |
| ------------------ | -------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------- | --------------------------------------------- |
| `choose_account`   | `barn start` without `--account`                                                                               | `default_account`                                                          | The account it prints                         |
| `check_launch`     | `barn start`, `switch`, `restart`, `reopen`, `restore` or a switch by `barn watch`, before it changes anything | No check, so every launch goes ahead                                       | Its exit status: non-zero refuses the launch  |
| `setup_folder`     | `barn start`, and `switch`, `restart`, `reopen` and `restore` when the session's folder is gone                | `--work-dir`, else the task's `work_dir`, else the task folder             | The folder it prints                          |
| `start_message`    | `barn start`                                                                                                   | "Do the task in TASK.md at `<path>`."                                      | The message it prints                         |
| `open_session`     | After `barn start`, `switch`, `restart` or `reopen` launches, unless `--no-open` or `--json`                   | Opens the session in this terminal                                         | None, since it acts                           |
| `continue_message` | `switch`, `restart`, `reopen`, `restore`                                                                       | `start_message`'s default, plus "Continue where the last session stopped." | The message it prints                         |
| `on_limit`         | When `barn watch` finds an account at a limit, once for each task *in progress* on it                          | Nothing, so the task stays on its account                                  | Any output, which says it dealt with the task |
| `check_finish`     | `barn finish`                                                                                                  | No check, so the task always finishes                                      | Its exit status: non-zero refuses the finish  |

An empty answer falls back to the default, or to [the layer before](recipes.md#layers).

## Step types

A step that answers a question takes one handler, since a question has one answer. A step that acts takes a handler or a list of them, run in order:

| Steps                                                                                           | Take                        |
| ----------------------------------------------------------------------------------------------- | --------------------------- |
| `choose_account`, `setup_folder`, `start_message`, `continue_message`, `on_limit` | One handler                 |
| `check_launch`, `open_session`, `check_finish`                                                  | A handler or a list of them |

## Replacing a step

Set a step under `[steps]` in your [config](../reference/configuration.md#steps) or a [recipe](recipes.md):

```toml
[steps]
open_session = { shell = 'tmux new-window "$BARN_ATTACH"' }
```

`false` puts a step back to Barn's own default. [Customize Barn](../customize/index.md#replace-a-default) with a handler for each step.

## Step events

A step's shell handler reads an event that Barn makes for it and never logs. For example, `setup_folder` reads this one:

```json
{"schema_version": 1, "kind": "step.setup_folder", "source": "barn", "time": "2026-12-20T09:00:00+01:00",
 "task": "fix-login", "account": "claude-code:work",
 "data": {"path": "/home/you/barn-tasks/fix-login", "session_id": null}}
```

`account` is null until `choose_account` has picked one. `data` ends with `session_id`, the session the step is about, as [`BARN_SESSION`](../reference/variables.md) gives it, or null.

| Step                                | `data` adds                                                                   |
| ----------------------------------- | ----------------------------------------------------------------------------- |
| `start_message`, `continue_message` | `work_dir`                                                                    |
| `check_launch`                      | `command`: the launching command, such as `start`                             |
| `open_session`                      | `work_dir` and `attach`. `attach` is the command that attaches to the session |
| `on_limit`                          | The `harness.limit` event's `data`                                            |

## Next

- [Events](events.md): the changes Barn records, which handlers react to.
