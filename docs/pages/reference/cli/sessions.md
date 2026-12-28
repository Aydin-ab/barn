# Session commands

A [session](../../explanation/what-barn-is.md#barn-and-the-harness) is one run of an agent on a task, in a harness.

| Command                         | Status change           | Event           |
| ------------------------------- | ----------------------- | --------------- |
| [`barn start`](#barn-start)     | *to do* → *in progress* | `task.started`  |
| [`barn attach`](#barn-attach)   | none                    |                 |
| [`barn switch`](#barn-switch)   | stays *in progress*     | `task.switched` |
| [`barn finish`](#barn-finish)   | *in progress* → *done*  | `task.finished` |
| [`barn reopen`](#barn-reopen)   | *done* → *in progress*  | `task.reopened` |
| [`barn restore`](#barn-restore) | stays *in progress*     | `task.restored` |
| [`barn reset`](#barn-reset)     | *in progress* → *to do* | `task.reset`    |

See [Shared options](index.md#shared-options) for `--recipe`, `--no-open` and `-- <args>`.

## `barn start`

`barn start` puts an agent to work on a task.

```text
barn start <task> [--account H:A] [--work-dir DIR] [--no-open] [-- <args>]
```

It runs the [steps](../config/steps.md#all-steps) `choose_account` → `check_launch` → `setup_folder` → `start_message` before it starts the session and the `open_session` step after.

`--account` skips `choose_account`, and `--work-dir` skips `setup_folder`.

## `barn attach`

`barn attach` opens a task's session in this terminal so you can talk to its agent.

```text
barn attach <task> [--session ID]
```

The session opens in the folder it works in. A stopped session resumes when you attach.

You can attach to any task that has been started, even a *done* one.

You can open an earlier session with its id from `barn show` or just the start of that id:

```sh
barn attach fix-login --session 4645
```

With `--json`, it prints the command it would run and its folder instead of attaching:

```json
{"api_version": 1, "task": {…}, "attach": […], "work_dir": "…"}
```

## `barn switch`

`barn switch` moves a task to another account, such as one that still has usage left.

```text
barn switch <task> <account> [--no-open] [-- <args>]
```

It runs `check_launch` and `continue_message` and stops the current session if the harness can. The new session then starts on the other account in the same folder:

```sh
barn switch fix-login claude-code:personal
```

If the session's folder is gone, `setup_folder` picks a new one first.

## `barn finish`

`barn finish` marks a task *done* when its work is complete.

```text
barn finish <task> [--force] [--keep-session]
```

It first runs the `check_finish` step and stops the current session if the harness can.

A `check_finish` [handler](../config/handlers.md) that exits non-zero keeps the task from finishing unless you add `--force`. You can leave the session running with `--keep-session`.

It then says what happened to the session:

```text
Finished fix-login; session 46457969 stopped.
Finished fix-login. Session 46457969 on claude-code:work is still running.
```

It prints the second line with `--keep-session` or when the session couldn't be stopped. If the harness can't stop sessions, Barn warns you and still finishes the task.

## `barn reopen`

`barn reopen` takes a *done* task back to *in progress* when it needs more work.

```text
barn reopen <task> [--fresh] [--no-open] [-- <args>]
```

It runs `check_launch` and then resumes the task's last session with the `continue_message` prompt.

A session you kept running at `barn finish` gets the prompt only on a harness that can take one mid-run.

!!! note

    A running Claude Code session gets the prompt as a message. With a running Codex or Grok Build session, `barn reopen` fails until its run ends.

If you add `--fresh` or the harness can't resume the last session, `barn reopen` starts a new one instead.

If the session's folder is gone, `setup_folder` picks a new one first.

## `barn restore`

`barn restore` brings back sessions that stopped on their own, such as after a reboot.

```text
barn restore [<task> ...]
```

You can restore every stopped session or only the tasks you name:

```sh
barn restore              # every task in progress whose session stopped
barn restore fix-login    # only this task
```

For each task, it:

1. runs `check_launch`.
2. runs `setup_folder` to pick a new folder, if the session's folder is gone.
3. resumes the session with the `continue_message` prompt, or starts a new one when the harness can't resume it.

The sessions stay in the background until you open them with `barn attach`. Without task names, it skips tasks on harnesses that [can't restore](../harnesses.md).

It prints one line per restored task, or `Nothing to restore.`:

```text
Restored fix-login on claude-code:work (session 46457969).
```

If a task fails, Barn prints its error, continues with the others and exits 1 at the end.

## `barn reset`

`barn reset` sets a task aside by putting it back in *to do*.

```text
barn reset <task> [--keep-session]
```

It stops the current session and prints what happened to it, as `barn finish` does. `--keep-session` leaves it running.
