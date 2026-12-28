# Why Barn works this way

Barn manages your tasks and leaves the agents to their harnesses. That keeps it small, so it fits how you already work.

```mermaid
flowchart LR
    you(["You"]) -->|barn commands| barn["Barn<br>tasks and their status"]
    barn -->|the harness's own commands| harness["Harness<br>sessions, history and sign-in"]
    harness -->|the agent works in| files[("Task folders and code")]
    you -->|any editor| files
```

## Why Barn has one rule

Barn asks one thing of how you work: each task is a [folder](tasks-and-sessions.md#why-a-task-is-a-folder) with a `TASK.md`.

Everyone works differently, so everything else is a default you can replace:

- The account that runs a task
- Where its session starts
- What the session is told
- What happens at a usage limit
- What the dashboard shows

Most of these are [steps](steps-and-recipes.md), and the dashboard is a [view](../concepts/views.md).

## Why Barn works through the harness

Barn drives each session with the harness's own commands, and the conversation and the sign-in stay with the harness. So a session works the same without Barn, and you can always open it with the harness alone.

The cost is that Barn can only do what [each harness allows](../reference/harnesses.md).

## Why Barn uses only what a harness documents

A harness documents its commands, its flags and its config folder, and keeps them stable. Its internals can change in any release.

Barn builds on the documented parts alone, so a harness update rarely breaks it.

## Why Barn refuses what a harness can't do

A faked result looks like success but does something else. So Barn says so with an error and leaves the choice to you.

For example, it never sends a message to a copy of a session when you asked for the session itself. The copy's work would happen where the task can't see it.

## Why Barn keeps everything in plain files

`TASK.md` is yours, and Barn keeps its own record in `.barn.json` beside it. There's no database or server to run, back up or trust.

The only thing Barn runs in the background is the [watcher](../concepts/usage-and-limits.md#the-watcher), and only while a task needs it.

## Next

- [Why tasks outlive sessions](tasks-and-sessions.md): why a task is a folder, and a session only one run on it.
