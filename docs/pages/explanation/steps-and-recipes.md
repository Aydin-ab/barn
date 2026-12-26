# Steps, handlers and recipes

Read this before you change how Barn runs your tasks. People disagree on how to name a task, where a session should start or what to do at a limit.

So Barn makes each such decision a step with a plain default, which you can replace.

## The parts

| Part | What it is |
|---|---|
| Step | One decision or action in a command, with a plain default |
| Handler | Your shell command or prompt, in place of a step's default or after an [event](../reference/events.md) |
| Recipe | A named folder of handlers, which you turn on and off per task |
| Cookbook | A git repo of recipes |

Barn clones and updates a cookbook when you ask, but you install what its recipes need. Nothing from someone else runs before you choose it.

## Steps that answer and steps that act

`intake`, `choose`, `setup`, `prompt`, `handoff` and `on_limit` answer a question, such as which folder to start in. There can be only one answer, so each takes one handler.

`launch`, `open` and `finish` act. Several actions can follow each other, so each takes a list.

A prompt handler starts a background session and returns nothing. So [the steps that need an answer or an exit status](../reference/config/handlers.md#prompt-handlers) refuse it.

To wrap up a task with a prompt, use the `task.finished` event.

## Which recipes a task gets

The `recipes` list in your config holds the defaults. A default with a `match` applies only to the tasks it matches, and one without applies to every task.

`barn new` has no `TASK.md` to match yet, so a default with a `match` doesn't apply to `intake`.

`--recipe` picks a recipe for one task, even one that doesn't match it. `--no-recipe` drops one.

A pick on `barn new` or `barn start` describes the task, so Barn remembers it until the task is done. On [other commands](../reference/cli/index.md#shared-options), a pick holds for that command only.

`barn show` lists the recipes a task gets, each with its [reason](../reference/cli/tasks.md#barn-show).

## How layers combine

A task's layers come in this order: your config → the defaults that apply, in order → the recipes you picked. A later layer is more specific to the task, so it wins:

| Kind | What happens |
|---|---|
| A step that answers | The last layer that sets it wins. An empty answer falls back to the layer before, down to Barn's default |
| A step that acts | Every layer's handlers run, in order |
| An event | Every layer's handlers run |

So a recipe can handle the cases it knows and leave the others to the layers before it.

`false` on a step means Barn's own default. For a step that answers, it ignores every layer before it.

For `open`, it drops the earlier handlers and opens the session in this terminal.

## How includes apply

A recipe can include others, which puts a whole setup under one name.

Its includes apply before it, and theirs before them. So a recipe can override what it includes.

Each recipe applies only once, at its first place in that order.

An included recipe keeps its own `match`, so `barn-cookbook/worktree` still skips a task without a repo. Picking a recipe bypasses only its own `match`.

A recipe brings its includes only when it applies.
