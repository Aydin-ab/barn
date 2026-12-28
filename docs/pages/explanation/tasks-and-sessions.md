# Why tasks outlive sessions

A [task](../concepts/tasks.md) is a piece of work, and a [session](../concepts/sessions.md) is one run of an agent on it. Barn keeps the two apart, so a task survives any number of sessions.

## Why a task is a folder

Barn needs one shape for work that it can start, move and resume on any harness. A folder with a `TASK.md` is the smallest shape that does that:

- Every harness starts in a folder and reads files, so the same task runs on Claude Code, Codex or Grok Build.
- Sessions end, crash, hit limits or move to another account, but the folder stays. The next session picks the work up from `TASK.md`.
- Plain files work with any tool: your editor, git, your scripts and your agents.
- The folder never moves, so sessions and paths that point to it keep working.

## Why only a command changes a status

A session that ends looks the same whether its work is done or it was cut off. Barn can't tell the two apart, so it never guesses.

A task stays *in progress* until you run the command that moves it, such as `barn finish`.

## Why a switch starts a new session

Each account keeps its sessions in its own config folder. That's how two accounts on one harness stay signed in side by side, and it's also why no other account can open them.

So `barn switch` starts a new session on the other account and points it at `TASK.md`. The new session doesn't see the old conversation.

`barn reopen` stays on the same account, so it can resume the last session with its history.

## Next

- [Why every decision is a step](steps-and-recipes.md): why each of Barn's defaults is yours to replace.
