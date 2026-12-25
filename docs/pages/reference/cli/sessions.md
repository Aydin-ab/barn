# Session commands

Use these to start a task's agent, move it to another account and finish it. They start, open and stop the task's [session](../../explanation.md#barn-starts-sessions-and-the-harness-runs-them).

| Command | Status change | Event |
|---|---|---|
| [`barn start`](#barn-start) | *to do* → *in progress* | `task.started` |
| [`barn attach`](#barn-attach) | none | |
| [`barn switch`](#barn-switch) | stays *in progress* | `task.switched` |
| [`barn finish`](#barn-finish) | *in progress* → *done* | `task.finished` |
| [`barn reopen`](#barn-reopen) | *done* → *in progress* | `task.reopened` |
| [`barn restore`](#barn-restore) | stays *in progress* | `task.restored` |
| [`barn reset`](#barn-reset) | *in progress* → *to do* | `task.reset` |

See [Shared options](index.md#shared-options) for `--recipe`, `--var`, `--no-open` and `-- <args>`.

## `barn start`

Starts a task.

```text
barn start <task> [--account H:A] [--folder DIR] [--no-open] [-- <args>]
```

It runs the steps `choose` → `launch` → `setup` → `prompt`, launches the session, then runs `open`. `--account` skips `choose`, and `--folder` skips `setup`.

## `barn attach`

Opens a task's session in this terminal.

```text
barn attach <task> [--session ID]
```

The session opens in the task's folder. A stopped Claude Code session resumes when you attach.

It works on any task that has been started, even a *done* one.

To open an earlier session, give its id from `barn show`, or the start of it:

```sh
barn attach fix-login --session 4645
```

With `--json`, it prints the command it would run and its folder, instead of attaching:

```json
{"api_version": 1, "task": {…}, "attach": […], "folder": "…"}
```

## `barn switch`

Moves a task to another account.

```text
barn switch <task> <account> [--no-open] [-- <args>]
```

It runs `launch` and `handoff`, stops the current session if the harness can, and launches on the new account, in the same folder:

```sh
barn switch fix-login claude-code:personal
```

If the session's folder is gone, `setup` picks a new one first.

## `barn finish`

Marks a task *done*.

```text
barn finish <task> [--force] [--keep-session]
```

It runs the `finish` step, stops the current session where the harness can, then marks the task *done*. A `finish` handler that exits non-zero stops the finish, unless `--force`. `--keep-session` leaves the session running.

It then says what happened to the session:

```text
Finished fix-login; session 46457969 stopped.
Finished fix-login. Session 46457969 on claude-code:work is still running.
```

The second line comes with `--keep-session`, or when the session couldn't be stopped. On a harness that can't stop sessions, Barn warns and the finish goes on.

Events: `task.finished`, and `task.ready` for each task *to do* that now waits on nothing.

## `barn reopen`

Takes a *done* task back to *in progress*.

```text
barn reopen <task> [--fresh] [--no-open] [-- <args>]
```

It runs `launch`, then resumes the task's last session with the `handoff` prompt. It starts a new session instead with `--fresh`, or when the harness can't resume the last one.

If the session's folder is gone, `setup` picks a new one first.

## `barn restore`

Brings back sessions that stopped.

```text
barn restore [<task> ...] [--var KEY=VALUE]
```

For each task *in progress* whose session stopped, such as after a reboot, it runs `launch`, then resumes the session with the `handoff` prompt. It starts a new session instead when the harness can't resume it.

If the session's folder is gone, `setup` picks a new one first.

Task names limit it to those tasks. Without names, it skips tasks on harnesses that [can't restore](../harnesses.md).

It doesn't open the sessions: `barn attach` opens one.

It prints a line for each task, or `Nothing to restore.` A task it can't restore prints its error, and the others still restore, then it exits 1. With `--json`, it prints `restored` (the tasks), `running` (their names) and `failed` (each task with its error).

Event: `task.restored`.

## `barn reset`

Puts a task back in *to do*.

```text
barn reset <task> [--keep-session]
```

It stops the current session and prints what happened to it, as `finish` does. `--keep-session` leaves it running.
