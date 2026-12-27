# What Barn is and isn't

Barn is a task manager for coding agents. It keeps track of your tasks and starts each one's session in a harness, the program an agent runs in, such as Claude Code.

It doesn't run agents itself.

```mermaid
flowchart LR
    you(["You"]) -->|barn commands| barn["Barn<br>tasks and their status"]
    barn -->|the harness's own commands| harness["Harness<br>sessions, history and sign-in"]
    harness -->|the agent works in| files[("Task folders and code")]
    you -->|any editor| files
```

## Barn and the harness

Barn starts a session with the harness's own command and keeps its id. Later it asks the harness to open, stop or resume that session.

The conversation and the account's sign-in stay with the harness, so a session works the same with Barn as without it, and you can always open it with the harness alone.

This keeps Barn small. It also means Barn can only do what [each harness allows](../reference/harnesses.md).

## How Barn talks to a harness

Barn prefers the parts a harness documents over its internals, which can change in any release.

The documented parts include its commands, its flags and its config folder.

## When a harness can't do something

Barn says so with an error and leaves the choice to you. It doesn't fake the result.

For example, it never sends a prompt to a copy of a session when you asked for the session itself, because the copy's work would happen where the task can't see it.

## Where your work lives

A task is a folder that you and your agents can read and edit with any tool. `TASK.md` is yours, and Barn keeps its own record in `.barn.json` beside it.

There's no database or server. The only thing Barn runs in the background is a watcher, and only while a task needs one.

## Defaults you can replace

Each decision Barn makes, such as where a session starts, has a plain default that you can replace with your own command. See [Steps, handlers and recipes](steps-and-recipes.md).
