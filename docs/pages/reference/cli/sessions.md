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

It runs the steps `choose`, `launch`, `setup` and `prompt`, launches the session, then runs `open`. `choose` runs only without `--account`. `--folder` sets the session's folder instead of `setup`.

## `barn attach`

Opens a task's session in this terminal.

```text
barn attach <task> [--session ID]
```

It opens the task's current session, in the task's folder. `--session` opens an earlier one instead, by the id `barn show` gives, or a unique start of it. It works on a task in any status, *done* included. A Claude Code session that stopped resumes here.

With `--json`, it prints `{"api_version": 1, "task": {…}, "attach": [ … ], "folder": "…"}` instead of attaching. `attach` is the command it would run, as a list of arguments, and `folder` is where. It refuses a task that was never started.

## `barn switch`

Moves a task to another account.

```text
barn switch <task> <account> [--no-open] [-- <args>]
```

It runs `launch` and `handoff`, stops the current session if the harness can, and launches on the account, written `harness:account`. The new session starts in the same folder. When that folder is gone, it runs `setup` first, as `reopen` does.

## `barn finish`

Marks a task *done*.

```text
barn finish <task> [--force] [--keep-session]
```

It runs the `finish` step, stops the current session where the harness can, then marks the task *done*. A `finish` handler that exits non-zero stops the finish, unless `--force`. `--keep-session` leaves the session running.

It prints `Finished <task>; session <id> stopped.`, or `Finished <task>. Session <id> on <H:A> is still running.` when the session was kept or couldn't be stopped. On a harness that can't stop sessions, Barn warns and the finish goes on.

Events: `task.finished`, and `task.ready` for each task *to do* that now waits on nothing.

## `barn reopen`

Takes a *done* task back to *in progress*.

```text
barn reopen <task> [--fresh] [--no-open] [-- <args>]
```

It runs `launch`, then resumes the last session with the `handoff` prompt where the harness can. Otherwise, or with `--fresh`, it starts a new session. It runs `setup` again if the session's folder is gone.

## `barn restore`

Brings back sessions that stopped.

```text
barn restore [<task> ...] [--var KEY=VALUE]
```

For each task *in progress* whose session no longer runs, such as after a reboot, it runs `launch`, then resumes the session with the `handoff` prompt. Where the harness can't resume a session, it starts a new one, and it runs `setup` first if the session's folder is gone.

Task names limit it to those tasks. It doesn't open the sessions: `barn attach` opens one.

It prints a line for each task, or `Nothing to restore.` A task it can't restore prints its error, and Barn goes on with the others, then exits 1.

It works on the harnesses that [can restore](../harnesses.md). Without names, it leaves out the tasks on the others.

With `--json`, it prints `restored` (the tasks), `running` (their names) and `failed` (each task with its error).

Event: `task.restored`.

## `barn reset`

Puts a task back in *to do*.

```text
barn reset <task> [--keep-session]
```

It stops the current session as `finish` does, unless `--keep-session`.

It prints what happened to the session, as `finish` does.
