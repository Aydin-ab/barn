# Tasks and sessions

A task is a piece of work, and a session is one run of an agent on it. Barn keeps the two apart, so a task outlives any one session.

```mermaid
stateDiagram-v2
    direction LR
    state "to do" as todo
    state "in progress" as doing
    [*] --> todo: barn new
    todo --> doing: barn start
    doing --> doing: barn switch
    doing --> done: barn finish
    done --> doing: barn reopen
    doing --> todo: barn reset
    todo --> [*]: barn remove
    done --> [*]: barn remove
```

`barn start` starts a session. `barn switch` starts a new one on another account, and `barn reopen` resumes the last one.

## Why a task is a folder

Barn needs one shape for work that it can start, move and resume on any harness. A folder with a `TASK.md` is the smallest shape that does that:

- Every harness starts in a folder and reads files, so the same task runs on Claude Code, Codex or Grok Build.
- Sessions end, crash, hit limits or move to another account, but the folder stays. The next session picks the work up from `TASK.md`.
- Plain files work with any tool: your editor, git, your scripts and your agents.
- The folder never moves, so sessions and paths that point to it keep working.

## Only Barn changes a status

A task's status changes only when you run a `barn` command. A task stays *in progress* when its session ends or crashes, because Barn can't tell a finished job from an interrupted one.

## Why a switch starts a fresh session

Each account keeps its own config folder, which is how two accounts on one harness stay signed in side by side. A session lives in its account's folder, where no other account can open it.

So `barn switch` starts a new session on the other account and hands the task over with a prompt that points to `TASK.md`.

The new session sees the task's files but not the old conversation.

`barn reopen` stays on the same account, so it resumes the last session with its history.
