# Steps, handlers and recipes

People disagree on how to name a task, where a session should start and what to do at a limit. Barn turns each of those decisions into a step with a plain default that you can replace.

## The parts

| Part | What it is |
|---|---|
| Step | A decision or action inside a command that has a plain default |
| Handler | Your shell command or prompt that replaces a step's default or runs after an [event](../reference/events.md) |
| Recipe | A named folder of handlers that you turn on or off for each task |
| Cookbook | A collection of recipes, shared in a repository for example |

Barn clones or updates a cookbook only when you run `barn cookbook add` or `barn cookbook update`. It never installs what the recipes need, and it runs no recipe until you list it in your config or pick it with `--recipe`.

## Steps that answer and steps that act

`intake`, `choose`, `setup`, `prompt`, `handoff` and `on_limit` answer a question such as which folder to start in. A question has only one answer, so each of these steps takes a single handler.

`launch`, `open` and `finish` act instead. Several actions can run one after another, so each of these takes a list.

A prompt handler starts a background session and returns nothing, so [the steps that need an answer or an exit status](../reference/config/handlers.md#prompt-handlers) refuse it. Use the `task.finished` event to wrap up a task with a prompt.

## Which recipes a task gets

The `recipes` list in your config holds the defaults. A default with a `match` applies only to the tasks it matches while one without applies to every task.

A default with a `match` doesn't apply to `intake` because `barn new` has no `TASK.md` to match yet.

`--recipe` picks a recipe for one task even if it doesn't match that task. `--no-recipe` drops one.

Barn remembers a pick made on `barn new` or `barn start` until the task is done because that pick describes the task. A pick on [any other command](../reference/cli/index.md#shared-options) holds for that command only.

`barn show` lists the recipes a task gets and [why it gets each one](../reference/cli/tasks.md#barn-show).

## How layers combine

A task's layers come in this order: your config → the defaults that apply in their order → the recipes you picked. A later layer is more specific to the task, so it wins:

| Kind | What happens |
|---|---|
| A step that answers | The last layer that sets it wins. An empty answer falls back to the layer before it and so on down to Barn's default |
| A step that acts | Every layer's handlers run in order |
| An event | Every layer's handlers run |

So a recipe can handle the cases it knows and leave the others to the layers before it.

Setting a step to `false` brings back Barn's own default. A step that answers then ignores every layer before it, and `open` drops the earlier handlers and opens the session in this terminal.

## How includes apply

A recipe can include others to put a whole setup under one name.

Its includes apply before it and theirs before them, so a recipe can override anything it includes. Each recipe applies once at its first place in that order.

An included recipe keeps its own `match`. That's why `barn-cookbook/worktree` still skips a task that has no repo even when another recipe includes it. Picking a recipe bypasses only that recipe's own `match`.

A recipe brings its includes only when it applies.
