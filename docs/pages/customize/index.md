# Customize Barn

Barn works out of the box: it starts each session in the task's folder, tells it to do the task and opens it in your terminal. You can change any of that, and run your own commands when something happens.

What you write is a [handler](../reference/config/handlers.md): a shell command, or a message Barn sends to a session. Handlers go in [your config](../reference/files.md), or in a [recipe](../recipes.md) to reuse and share them.

Harness flags and the dashboard have guides of their own: [Pass arguments to a harness](../arguments.md) and [Make your own dashboard](../views.md).

## Replace a default

A command runs a few [steps](../reference/config/steps.md#steps), such as choosing the account or opening the session. Each step has a default that a handler under `[steps]` can replace.

This handler opens every session in a new tmux window instead of your terminal:

```toml
[steps]
open_session = { shell = 'tmux new-window "$BARN_ATTACH"' }
```

Barn sets [variables](../reference/config/variables.md) such as `BARN_TASK`, `BARN_TASK_PATH` and `BARN_SESSION` in the command's environment.

### Choose the account or the folder

Barn starts each task on the account that your `choose_account` command prints and in the folder that your `setup_folder` command prints:

```toml
[steps]
choose_account = { shell = '~/.config/barn/scripts/pick-account.sh "$BARN_TASK"' }
setup_folder = { shell = '~/.config/barn/scripts/make-worktree.sh "$BARN_TASK"' }
```

Print only the answer on stdout and send everything else to stderr. Barn uses its default when the command prints nothing.

### Refuse a launch or a finish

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

### Set the messages a session gets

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

### Have an agent write the task

A [message](../reference/config/handlers.md#where-a-message-goes) on `write_task` can start a new session that writes each new task:

```toml
[steps]
write_task = { text = "Write the task in $BARN_TASK_PATH/TASK.md from this: $BARN_TEXT", session = "new" }
```

A message can also start a session after something happens, such as [when a task finishes](#start-a-session-on-an-event).

### Go back to a default

Set a step to `false` in a recipe to go back to Barn's default and ignore any handlers set before it:

```toml
[steps]
open_session = false
```

The [fast-track recipe](../recipes.md#put-steps-back-to-their-defaults) does this for three steps.

## React to a change

Barn logs an event each time something changes, such as a task finishing. A handler under `[events]` runs after it, for one [kind](../reference/events.md) of event or for every event with `"*"`.

These handlers add each finished task to a log and post every event to a webhook:

```toml
[events]
"task.finished" = { shell = 'echo "$BARN_TASK" >> ~/barn-done.log' }
"*" = { shell = 'curl -s -d @- https://example.com/barn-hook' }
```

Each handler reads the event as JSON on stdin.

Barn only warns when one fails. The command still succeeds.

### Start a session on an event

A [message](../reference/config/handlers.md#where-a-message-goes) with `session = "new"` starts a new background session:

```toml
[events]
"task.finished" = { text = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", session = "new", account = "claude-code:work" }
```

It runs on the task's account unless you set `account`. Barn fills in `$BARN_TASK` and the other [variables](../reference/config/variables.md).

A longer message can live in a file, which gets the same variables:

```toml
[events]
"task.finished" = { file = "~/prompts/summary.md", session = "new" }
```

### Send a message to the task's own session

Set `session = "task"` to send the message to the task's own session, which already knows what the agent did:

```toml
[events]
"task.finished" = { text = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", session = "task" }
```

Barn continues a stopped session with the message.

!!! note

    A Claude Code session that's still running gets the message live. Codex and Grok Build can't take one mid-run, so there [the handler fails](../reference/config/handlers.md#the-tasks-session) until the run ends.

### Look through the event log

`barn events` prints the last 20 changes from oldest to newest:

```sh
barn events
```

Add `--tail` for more:

```sh
barn events --tail 50
```

Add `--follow` to keep printing new ones:

```sh
barn events --follow
```

Add `--task` to see one task's events:

```sh
barn events --task fix-login
```

Filter the JSON to pick one kind or a time span. Each event has its `kind` and `time`:

```sh
barn events --json --tail 500 | jq '.events[] | select(.kind == "task.finished")'
```

A failed handler appears in the log as a `barn.handler_failed` event that names its step or event.
