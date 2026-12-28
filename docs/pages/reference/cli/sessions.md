<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# Session commands

A [session](../../concepts/sessions.md) is one run of an agent on a task, in a harness.

## `barn start`

Starts a task.

```text
barn start <task> [--account ACCOUNT] [--work-dir DIR] [--no-open] [--recipe NAME] [--no-recipe NAME] [-- <args>]
```

It moves the task from *to do* to *in progress*. It runs the [steps](../../concepts/steps.md#all-steps) `choose_account`, `check_launch`, `setup_folder` and `start_message`, starts the session, then runs `open_session`.

`--account` skips `choose_account`, and `--work-dir` skips `setup_folder`.

| Argument    | Description                                   |
| ----------- | --------------------------------------------- |
| `<task>`    | Task name, or a unique start of one           |
| `-- <args>` | Arguments for the harness, passed as they are |

| Option              | Description                                            |
| ------------------- | ------------------------------------------------------ |
| `--account ACCOUNT` | The account to start it on, such as `claude-code:work` |
| `--work-dir DIR`    | The folder its session works in                        |
| `--no-open`         | Don't open the session once it starts                  |
| `--recipe NAME`     | Add this recipe to the ones that match (repeatable)    |
| `--no-recipe NAME`  | Leave out this recipe and its includes (repeatable)    |

## `barn attach`

Opens a task's session in this terminal.

```text
barn attach <task> [--session ID]
```

It opens the session in the folder it works in, and resumes it if it stopped. It works on any task that has been started, even a *done* one.

`--json` prints the command it would run and its folder instead of attaching.

| Argument | Description                         |
| -------- | ----------------------------------- |
| `<task>` | Task name, or a unique start of one |

| Option         | Description                                          |
| -------------- | ---------------------------------------------------- |
| `--session ID` | An earlier session: its id, or a unique start of one |

## `barn switch`

Moves a task to another account.

```text
barn switch <task> <account> [--no-open] [--recipe NAME] [--no-recipe NAME] [-- <args>]
```

The task stays *in progress*. Barn runs `check_launch` and `continue_message`, stops the current session if the harness can, and starts a new session on the other account in the same folder.

`setup_folder` picks a new folder first if that folder is gone.

| Argument    | Description                                     |
| ----------- | ----------------------------------------------- |
| `<task>`    | Task name, or a unique start of one             |
| `<account>` | The account to move it to, such as `codex:work` |
| `-- <args>` | Arguments for the harness, passed as they are   |

| Option             | Description                                         |
| ------------------ | --------------------------------------------------- |
| `--no-open`        | Don't open the new session                          |
| `--recipe NAME`    | Add this recipe to the ones that match (repeatable) |
| `--no-recipe NAME` | Leave out this recipe and its includes (repeatable) |

## `barn restart`

Stops a task's session and resumes it.

```text
barn restart <task> [--fresh] [--no-open] [--recipe NAME] [--no-recipe NAME] [-- <args>]
```

The task stays *in progress*. Barn runs `check_launch`, stops the session, then resumes it on the same account with the `continue_message` message. The session then picks up a harness update, and new [arguments](../../arguments.md) on a harness that [takes them on resume](../harnesses.md).

`--fresh` starts a new session instead, which gets the current arguments on every harness. `barn restart` refuses `-- <args>` without it on a harness that can't take them on resume.

Barn also starts a new session when the harness can't resume the last one. `setup_folder` picks a new folder first if the session's folder is gone.

| Argument    | Description                                   |
| ----------- | --------------------------------------------- |
| `<task>`    | Task name, or a unique start of one           |
| `-- <args>` | Arguments for the harness, passed as they are |

| Option             | Description                                         |
| ------------------ | --------------------------------------------------- |
| `--fresh`          | Start a new session instead of resuming this one    |
| `--no-open`        | Don't open the session                              |
| `--recipe NAME`    | Add this recipe to the ones that match (repeatable) |
| `--no-recipe NAME` | Leave out this recipe and its includes (repeatable) |

## `barn finish`

Marks a task done.

```text
barn finish <task> [--force] [--keep-session] [--recipe NAME] [--no-recipe NAME]
```

It moves the task from *in progress* to *done*. It runs `check_finish` first: a [handler](../../concepts/handlers.md) that exits non-zero keeps the task *in progress* unless you add `--force`.

It then stops the session unless you add `--keep-session`, and prints whether the session stopped or still runs. Barn warns you and still finishes the task when the harness can't stop sessions.

| Argument | Description                         |
| -------- | ----------------------------------- |
| `<task>` | Task name, or a unique start of one |

| Option             | Description                                         |
| ------------------ | --------------------------------------------------- |
| `--force`          | Finish even when the `check_finish` step refuses    |
| `--keep-session`   | Leave the session running                           |
| `--recipe NAME`    | Add this recipe to the ones that match (repeatable) |
| `--no-recipe NAME` | Leave out this recipe and its includes (repeatable) |

## `barn reopen`

Takes a done task back to in progress.

```text
barn reopen <task> [--fresh] [--no-open] [--recipe NAME] [--no-recipe NAME] [-- <args>]
```

It moves the task from *done* back to *in progress*. It runs `check_launch`, then resumes the task's last session with the `continue_message` message.

It starts a new session instead with `--fresh`, or when the harness can't resume the last one. `--fresh` first stops a session that's still running, as `barn switch` does. `setup_folder` picks a new folder first if the session's folder is gone.

A session you kept running at `barn finish` gets the message only on a harness that [takes messages mid-run](../harnesses.md). `barn reopen` refuses while that session runs on any other harness: try again once its turn ends, or add `--fresh`. It also refuses `-- <args>` without `--fresh` on a harness that can't [take them on resume](../harnesses.md).

| Argument    | Description                                   |
| ----------- | --------------------------------------------- |
| `<task>`    | Task name, or a unique start of one           |
| `-- <args>` | Arguments for the harness, passed as they are |

| Option             | Description                                                 |
| ------------------ | ----------------------------------------------------------- |
| `--fresh`          | Start a new session, and stop the last one if it still runs |
| `--no-open`        | Don't open the session                                      |
| `--recipe NAME`    | Add this recipe to the ones that match (repeatable)         |
| `--no-recipe NAME` | Leave out this recipe and its includes (repeatable)         |

## `barn restore`

Brings back sessions that stopped.

```text
barn restore [<task>...]
```

Run it after a reboot or a crash. It resumes each task *in progress* whose session stopped, or only the tasks you name.

It runs `check_launch` for each one, and `setup_folder` too if the session's folder is gone. It then resumes the session with the `continue_message` message, or starts a new one when the harness can't resume it.

The sessions stay in the background until you open them with `barn attach`. Tasks on harnesses that [can't restore](../harnesses.md) are skipped unless you name them.

It prints a line for each task it restores, and `Nothing to restore.` when there's none. A failed task prints its error and the others go on, then Barn exits 1.

| Argument | Description                         |
| -------- | ----------------------------------- |
| `<task>` | Task name, or a unique start of one |

## `barn reset`

Puts a task back in to do.

```text
barn reset <task> [--keep-session] [--recipe NAME] [--no-recipe NAME]
```

It moves the task from *in progress* back to *to do*. It stops the session unless you add `--keep-session`, and prints whether it stopped or still runs.

| Argument | Description                         |
| -------- | ----------------------------------- |
| `<task>` | Task name, or a unique start of one |

| Option             | Description                                         |
| ------------------ | --------------------------------------------------- |
| `--keep-session`   | Leave the session running                           |
| `--recipe NAME`    | Add this recipe to the ones that match (repeatable) |
| `--no-recipe NAME` | Leave out this recipe and its includes (repeatable) |

## Next

- [Status and usage commands](status.md): the dashboard, each account's usage, the event log and the watcher.
