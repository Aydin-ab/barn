# Tasks and sessions

Read this to see what Barn keeps track of, and what it leaves to others. Barn tracks agent tasks and starts their sessions.

The agent's work stays with the harness, and your way of working stays in your own files.

## Tasks are folders

A task is a folder with a `TASK.md`. Barn keeps its status in a `.barn.json` beside it.

The folder never moves, so the harness's sessions and any path that names it keep working. You and your agents can read and edit a task with any tool, with no database to keep in step.

## Only Barn changes a status

Only a `barn` command changes a task's status. A session that ends or crashes leaves its task *in progress*, since Barn can't tell a finished job from an interrupted one.

The cost is that you say when a task is done. After a reboot, [`barn restore`](../tasks.md#bring-sessions-back-after-a-reboot) brings the stopped sessions back.

## Barn starts sessions, and the harness runs them

A session is the harness's own background session, started with the harness's own command. Barn records its id. Later, it asks the harness to open, stop or resume it.

This keeps Barn small, and a session works as it would without Barn. It also means Barn can do only what [each harness allows](../reference/harnesses.md).

Each harness command runs with the account's own config folder. That's how two accounts of one harness stay signed in side by side.

## Why a switch starts a fresh session

A session lives in one account's config folder, and another account can't open it. So `barn switch` starts a new session on the other account and hands the task over.

The handoff is a prompt that points to `TASK.md` and says to continue where the last session stopped. The new session sees the task folder and the working folder, but none of the old conversation.

Notes in the task folder carry over, so it pays to have agents write them.

`barn reopen` stays on the same account, so it can resume the last session with its history.
