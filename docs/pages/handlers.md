# Replace steps with handlers

You can change what Barn does at each step of a command, such as how it opens a new session.

A [step](reference/config/steps.md#steps) is one decision or action in a command. Each step has a default that you can replace with a handler.

A [handler](reference/config/handlers.md) runs at a step or after an [event](events.md). It's a shell command, or one of the forms Barn builds in for common jobs, such as starting an agent.

You can put handlers in [your config](reference/files.md) or in a [recipe](recipes.md) to reuse and share them.

## Replace a step

You can replace a step under `[steps]`. For example, this handler opens every session in a new tmux window instead of your terminal:

```toml
[steps]
open = { shell = 'tmux new-window "$BARN_ATTACH"' }
```


Barn sets [variables](reference/config/variables.md) such as `BARN_TASK`, `BARN_TASK_PATH` and `BARN_SESSION` in the command's environment.

## Choose the account or the folder

Barn starts each task on the account that your `choose` command prints and in the folder that your `setup` command prints:

```toml
[steps]
choose = { shell = '~/.config/barn/scripts/pick-account.sh "$BARN_TASK"' }
setup = { shell = '~/.config/barn/scripts/make-worktree.sh "$BARN_TASK"' }
```

Print only the answer on stdout and send everything else to stderr. If the command prints nothing, Barn uses its default.

A `setup` script can also [make a worktree for each task](recipes.md#make-a-recipe).

## Refuse a launch or a finish

The `launch` step runs before every launch and the `finish` step runs before `barn finish`. Your command can refuse either one by exiting non-zero and printing the reason on stderr:

```toml
[steps]
launch = { shell = 'git -C ~/src/api diff --quiet || { echo "~/src/api has uncommitted changes" >&2; exit 1; }' }
finish = { shell = '! grep -q "\[ \]" TASK.md || { echo "TASK.md has unchecked boxes" >&2; exit 1; }' }
```

Each command runs in the task's folder, where its `TASK.md` is.

Barn shows the reason and changes nothing, so a failed `finish` keeps the task *in progress*. You can still [force the finish](tasks.md#finish-a-task).

`$BARN_COMMAND` names the launching command: `start`, `switch`, `reopen`, `restore` or `watch`. This script checks only `barn start`, so switches, reopens and restores go through:

```sh
#!/bin/sh
[ "$BARN_COMMAND" = start ] || exit 0
git -C ~/src/api diff --quiet || { echo "~/src/api has uncommitted changes" >&2; exit 1; }
```

Save it as `~/.config/barn/scripts/check-api.sh` and set it as your `launch` handler:

```toml
[steps]
launch = { shell = '~/.config/barn/scripts/check-api.sh' }
```

## Set your own prompt

The `prompt` step sets what a new session is told and the `handoff` step sets what a session is told after a switch, a reopen or a restore:

```toml
[steps]
prompt = { skill = "/work-on-task", text = "$BARN_TASK_PATH" }
handoff = { file = "~/prompts/handoff.md" }
```

With this config, `barn start` sends `/work-on-task <task folder>` and a switch sends the contents of `handoff.md`.

A [message](reference/config/handlers.md#messages) can also take its text from a command:

```toml
[steps]
prompt = { skill = "/work-on-task", shell = 'cat "$BARN_TASK_PATH/TASK.md"' }
```

A message can have a `skill`, a text source or both. The text source is one of `text`, `file` or `shell`.

## Have an agent write the task

An [agent](reference/config/handlers.md#agents) can write each new task in a background session:

```toml
[steps]
intake = { agent = "Write the task in $BARN_TASK_PATH/TASK.md from this: $BARN_TEXT" }
```

To have an agent act after something happens, put it under [`[events]`](events.md). For example, it can write a summary when a task finishes.

## Go back to a default

Set a step to `false` in a recipe to go back to Barn's default and ignore any handlers set before it:

```toml
[steps]
open = false
```

The [fast-track recipe](recipes.md#put-steps-back-to-their-defaults) does this for three steps.
