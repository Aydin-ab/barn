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

A prompt handler starts a background session and returns nothing. So [the steps that need an answer or an exit status](../reference/config/handlers.md#prompt-handlers) refuse it. To wrap up a task with a prompt, use the `task.finished` event.

## Which recipes a task gets

The `recipes` list in your config holds the defaults. A default with a `match` applies only to the tasks it matches, and one without applies to every task.

`barn new` has no `TASK.md` to match yet, so a default with a `match` doesn't apply to `intake`.

`--recipe` picks a recipe for one task, even one that doesn't match it. `--no-recipe` drops one.

A pick on `barn new` or `barn start` describes the task, so Barn remembers it until the task is done. On `switch`, `reopen`, `finish` and `reset`, a pick holds for that command only. A later `--no-recipe` drops an earlier pick.

`barn show` gives each recipe's reason: `default`, `match: repo`, `picked`, `dropped` or `included by <name>`.

## How layers combine

Your config comes first. Then come the defaults that apply, in order. The recipes you picked come last. A later layer is more specific to the task, so it wins:

| Kind | What happens |
|---|---|
| A step that answers | The last layer that sets it wins. An empty answer falls back to the layer before, down to Barn's default |
| A step that acts | Every layer's handlers run, in order |
| An event | Every layer's handlers run |

So a recipe can handle the cases it knows and leave the others to the layers before it.

`false` on a step means Barn's own default. For a step that answers, it ignores every layer before it. For `open`, it drops the earlier handlers and opens the session in this terminal.

## How includes apply

A recipe can include others, which puts a whole setup under one name.

Its includes apply before it, and theirs before them. So a recipe can override what it includes.

Each recipe applies only once, at its first place in that order.

An included recipe keeps its own `match`, so a worktree recipe still skips a task without a repo. Picking a recipe bypasses only its own `match`. A recipe that doesn't apply brings none of its includes.

`--no-recipe X` removes `X` and its includes, wherever `X` comes from. An include cycle or a missing recipe is an error that names the chain.
