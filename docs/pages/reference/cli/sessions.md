# Session commands

Use these to start a task's agent, move it to another account and finish it. They start, open and stop the task's [session](../../explanation/tasks-and-sessions.md#barn-starts-sessions-and-the-harness-runs-them).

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

Run it to put an agent to work on a task.

```text
barn start <task> [--account H:A] [--work-dir DIR] [--no-open] [-- <args>]
```

It runs the steps `choose` → `launch` → `setup` → `prompt`, starts the session, then runs `open`.

`--account` skips `choose`, and `--work-dir` skips `setup`.

## `barn attach`

Run it to talk to a task's agent in this terminal.

```text
barn attach <task> [--session ID]
```

The session opens in the folder it works in. A stopped Claude Code session resumes when you attach.

It works on any task that has been started, even a *done* one.

To open an earlier session, give its id from `barn show`. The start of the id is enough:

```sh
barn attach fix-login --session 4645
```

With `--json`, it prints the command it would run and its folder instead of attaching:

```json
{"api_version": 1, "task": {…}, "attach": […], "work_dir": "…"}
```

## `barn switch`

Run it to move a task to another account, such as one with usage left.

```text
barn switch <task> <account> [--no-open] [-- <args>]
```

It runs `launch` and `handoff`, then stops the current session if the harness can. It starts the new session on the other account in the same folder:

```sh
barn switch fix-login claude-code:personal
```

If the session's folder is gone, `setup` picks a new one first.

## `barn finish`

Run it when a task's work is complete.

```text
barn finish <task> [--force] [--keep-session]
```

It runs the `finish` step and stops the current session if the harness can. Then it marks the task *done*.

A `finish` handler that exits non-zero stops the finish, unless you add `--force`. `--keep-session` leaves the session running.

It then says what happened to the session:

```text
Finished fix-login; session 46457969 stopped.
Finished fix-login. Session 46457969 on claude-code:work is still running.
```

The second line comes with `--keep-session`, or when the session couldn't be stopped. On a harness that can't stop sessions, Barn warns and the finish goes on.

## `barn reopen`

Run it when a *done* task needs more work.

```text
barn reopen <task> [--fresh] [--no-open] [-- <args>]
```

It runs `launch`, then resumes the task's last session with the `handoff` prompt. It starts a new session instead with `--fresh`, or when the harness can't resume the last one.

If the session's folder is gone, `setup` picks a new one first.

## `barn restore`

Run it after a reboot, or whenever a session stopped on its own.

```text
barn restore [<task> ...] [--var KEY=VALUE]
```

It brings back the sessions that stopped:

```sh
barn restore              # every task in progress whose session stopped
barn restore fix-login    # only this task
```

For each task, it:

1. runs `launch`.
2. runs `setup` to pick a new folder, if the session's folder is gone.
3. resumes the session with the `handoff` prompt, or starts a new one when the harness can't resume it.

It leaves the sessions in the background, for `barn attach` to open. Without task names, it skips tasks on harnesses that [can't restore](../harnesses.md).

It prints one line per restored task, or `Nothing to restore.`:

```text
Restored fix-login on claude-code:work (session 46457969).
```

If a task fails, Barn prints its error and goes on with the others. It exits 1 at the end.

With `--json`, it lists the tasks under `restored`, `running` and `failed`.

## `barn reset`

Run it to set a task aside, back in *to do*.

```text
barn reset <task> [--keep-session]
```

It stops the current session and prints what happened to it, as `finish` does. `--keep-session` leaves it running.
