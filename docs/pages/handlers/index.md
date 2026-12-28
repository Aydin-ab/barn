# Replace steps with handlers

You can change what Barn does at each step of a command, such as how it opens a new session.

A [step](../reference/config/steps.md#steps) is one decision or action in a command. Each step has a default that you can replace with a handler.

A [handler](../reference/config/handlers.md) runs at a step or after an [event](../events.md). It's a shell command, or one of the handlers Barn builds in for common jobs, such as a message.

You can put handlers in [your config](../reference/files.md) or in a [recipe](../recipes.md) to reuse and share them.

## Replace a step

You can replace a step under `[steps]`. For example, this handler opens every session in a new tmux window instead of your terminal:

```toml
[steps]
open_session = { shell = 'tmux new-window "$BARN_ATTACH"' }
```

Barn sets [variables](../reference/config/variables.md) such as `BARN_TASK`, `BARN_TASK_PATH` and `BARN_SESSION` in the command's environment.

## Choose the account or the folder

Barn starts each task on the account that your `choose_account` command prints and in the folder that your `setup_folder` command prints:

```toml
[steps]
choose_account = { shell = '~/.config/barn/scripts/pick-account.sh "$BARN_TASK"' }
setup_folder = { shell = '~/.config/barn/scripts/make-worktree.sh "$BARN_TASK"' }
```

Print only the answer on stdout and send everything else to stderr. Barn uses its default when the command prints nothing.

## Refuse a launch or a finish

The `check_launch` step runs before every launch and the `check_finish` step runs before `barn finish`. Your command can refuse either one by exiting non-zero and printing the reason on stderr:

```toml
[steps]
check_launch = { shell = 'git -C ~/src/api diff --quiet || { echo "~/src/api has uncommitted changes" >&2; exit 1; }' }
check_finish = { shell = '! grep -q "\[ \]" TASK.md || { echo "TASK.md has unchecked boxes" >&2; exit 1; }' }
```

Each command runs in the task's folder, where its `TASK.md` is.

Barn shows the reason and changes nothing, so a failed `check_finish` keeps the task *in progress*. You can still [force the finish](../tasks.md#finish-a-task).

`$BARN_COMMAND` names the launching command: `start`, `switch`, `reopen`, `restore` or `watch`. This script checks only `barn start`, so switches, reopens and restores go through:

```sh
#!/bin/sh
[ "$BARN_COMMAND" = start ] || exit 0
git -C ~/src/api diff --quiet || { echo "~/src/api has uncommitted changes" >&2; exit 1; }
```

Save it as `~/.config/barn/scripts/check-api.sh` and set it as your `check_launch` handler:

```toml
[steps]
check_launch = { shell = '~/.config/barn/scripts/check-api.sh' }
```

## Set the messages a session gets

`start_message` sets what a new session is told, and `continue_message` sets what a session is told after a switch, a reopen or a restore:

```toml
[steps]
start_message = { skill = "/work-on-task", text = "$BARN_TASK_PATH" }
continue_message = { file = "~/prompts/continue.md" }
```

Now `barn start` sends `/work-on-task <task folder>` and a switch sends the contents of `continue.md`.

!!! tip "Variables in a file"

    Barn fills in its [variables](../reference/config/variables.md) in a file's contents too, so `continue.md` can use `$BARN_TASK`. Other `$` words such as `$HOME` stay as written.

    Write `$$` for a literal `$`: `$$BARN_TASK` sends the text `$BARN_TASK`.

A [message](../reference/config/handlers.md#messages) can have a `skill`, and a `text` or a `file`. A shell handler can work out the message with a command instead: whatever it prints is the message.

```toml
[steps]
start_message = { shell = '~/.config/barn/scripts/start-message.sh' }
```

## Have an agent write the task

A [message](../reference/config/handlers.md#where-a-message-goes) on `write_task` can start a new session that writes each new task:

```toml
[steps]
write_task = { text = "Write the task in $BARN_TASK_PATH/TASK.md from this: $BARN_TEXT", session = "new" }
```

Put a message under [`[events]`](../events.md) to have a session act after something happens. For example, it can write a summary when a task finishes.

## Go back to a default

Set a step to `false` in a recipe to go back to Barn's default and ignore any handlers set before it:

```toml
[steps]
open_session = false
```

The [fast-track recipe](../recipes.md#put-steps-back-to-their-defaults) does this for three steps.
