# Tasks and sessions

Barn keeps track of your tasks and starts their sessions. Everything else stays with the harness and your own files.

## Tasks are folders

A task is a folder holding a `TASK.md` and a `.barn.json` where Barn keeps its status.

Sessions and paths that point to the folder keep working because it never moves. You and your agents can read and edit a task with any tool since there's no database to keep in sync.

## Only Barn changes a status

Only a `barn` command changes a task's status. When a session ends or crashes, its task stays *in progress* because Barn can't tell a finished job from an interrupted one.

`barn restore` [brings stopped sessions back](../tasks.md#bring-sessions-back-after-a-reboot) after a reboot.

## Barn starts sessions and the harness runs them

Barn starts each session with the harness's own command and keeps its id so it can later ask the harness to open, stop or resume it.

This keeps Barn small and lets each session work just as it would without Barn. It also means Barn can only do what [each harness allows](../reference/harnesses.md).

Every harness command runs with its account's own config folder. That's how two accounts on the same harness stay signed in side by side.

## Why a switch starts a fresh session

A session lives in its account's config folder where no other account can open it. That's why `barn switch` starts a new session on the other account and hands the task over.

The handoff is a prompt that points to `TASK.md` and asks the agent to continue where the last session stopped. The new session sees the task folder and its work folder but none of the old conversation.

Agents should keep notes in the task folder because those carry over.

`barn reopen` stays on the same account, so it can resume the last session with its history.
