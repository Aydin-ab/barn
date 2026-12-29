# Customize Barn

Barn works out of the box: it starts each session in the task's folder, tells it to do the task and opens it in your terminal.

A [handler](../concepts/handlers.md) replaces any of that or runs when something changes. It's a shell command or a message Barn sends to a session. Handlers go in [your config](../reference/files.md), or in a [recipe](../recipes.md) to reuse and share them.

Harness flags such as `--model` are set as [arguments](../arguments.md), and a [view](../views.md) replaces the dashboard.

## Replace a default

A command runs a few [steps](../concepts/steps.md#replacing-a-step), such as choosing the account or opening the session. Each step has a default that a handler under `[steps]` can replace.

This handler opens every session in a new tmux window instead of your terminal:

```toml
[steps]
open_session = { shell = 'tmux new-window "$BARN_ATTACH"' }
```

Barn sets [variables](../reference/variables.md) such as `BARN_TASK`, `BARN_TASK_PATH` and `BARN_SESSION` in the command's environment.

### Choose the account or the folder

Barn starts each task on the account your `choose_account` command prints and in the folder your `setup_folder` command prints:

```toml
[steps]
choose_account = { shell = '~/.config/barn/scripts/pick-account.sh "$BARN_TASK"' }
setup_folder = { shell = '~/.config/barn/scripts/make-worktree.sh "$BARN_TASK"' }
```

Print only the answer on stdout and send everything else to stderr. An [empty answer](../concepts/steps.md#all-steps) keeps the default.

### Refuse a launch or a finish

The `check_launch` step runs before every launch and `check_finish` before `barn finish`. Your command can refuse either one by exiting non-zero and printing the reason on stderr:

```toml
[steps]
check_launch = { shell = 'git -C ~/src/api diff --quiet || { echo "~/src/api has uncommitted changes" >&2; exit 1; }' }
check_finish = { shell = '! grep -q "\[ \]" TASK.md || { echo "TASK.md has unchecked boxes" >&2; exit 1; }' }
```

Each command runs in the task's folder, where its `TASK.md` is.

Barn shows the reason and changes nothing, so a failed `check_finish` keeps the task *in progress*. A [forced finish](../tasks.md#finish-a-task) still goes through.

The `$BARN_COMMAND` [variable](../reference/variables.md) names the launching command. This script checks only `barn start`, so switches, restarts, reopens and restores go through:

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

### Set session messages

`start_message` sets what a new session is told. `continue_message` sets what a session is told after a switch, a restart, a reopen or a restore:

```toml
[steps]
start_message = { skill = "/work-on-task", text = "$BARN_TASK_PATH" }
continue_message = { file = "~/prompts/continue.md" }
```

Now `barn start` sends `/work-on-task <task folder>` and a switch sends the contents of `continue.md`.

!!! tip "Variables in a file"

    Barn fills in its [variables](../reference/variables.md) in a file's contents too, so `continue.md` can use `$BARN_TASK`. Other `$` words such as `$HOME` stay as written.

    Write `$$` for a literal `$`: `$$BARN_TASK` sends the text `$BARN_TASK`.

A shell handler can print the message instead:

```toml
[steps]
start_message = { shell = '~/.config/barn/scripts/start-message.sh' }
```

### Restore a default

Set a step to `false` in a recipe to go back to Barn's default and ignore any handlers set before it:

```toml
[steps]
open_session = false
```

The [fast-track recipe](../recipes.md#restore-default-steps) does this for two steps.

## React to events

Barn logs an [event](../concepts/events.md) each time something changes, such as a task finishing. A handler under `[events]` runs after each event of the [kind](../concepts/events.md#kinds) it names. A `"*"` handler runs after every event.

These handlers add each finished task to a log and post every event to a webhook:

```toml
[events]
"task.finished" = { shell = 'echo "$BARN_TASK" >> ~/barn-done.log' }
"*" = { shell = 'curl -s -d @- https://example.com/barn-hook' }
```

Each handler reads the event as JSON on stdin.

### Shape new tasks

`task.created` comes as soon as `barn new` has written the task's folder and `TASK.md`, and Barn runs its handlers before `barn new` returns. A handler can add files, or header keys to `TASK.md`:

```toml
[events]
"task.created" = [
  { shell = 'mkdir -p "$BARN_TASK_PATH/refs"' },
  { shell = 'case "$BARN_TASK" in fix-*) touch "$BARN_TASK_PATH/REPRO.md" ;; esac' },
]
```

The first gives every task a `refs/` folder, and the second gives each `fix-` task a `REPRO.md`.

`barn start` reads `TASK.md` afresh, so a recipe that [matches](../concepts/recipes.md#matching) a key a handler added applies from the first start. A key you know as you create the task is simpler to pass with `barn new --set`.

A handler has [60 seconds](../concepts/handlers.md#shell-commands). A clone or other slow setup belongs in [`setup_folder`](#choose-the-account-or-the-folder) at start.

### Start a session on an event

A [message](../concepts/handlers.md#send-to-a-new-session) with `session = "new"` starts a new background session:

```toml
[events]
"task.finished" = { text = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", session = "new", account = "claude-code:work" }
```

It runs on the task's account unless you set `account`. Barn doesn't track it, so [open it yourself](../concepts/handlers.md#send-to-a-new-session) to follow along.

A longer message can live in a file:

```toml
[events]
"task.finished" = { file = "~/prompts/summary.md", session = "new" }
```

### Message the task's session

Set `session = "task"` to send the message to the task's own session, which already knows what the agent did:

```toml
[events]
"task.finished" = { text = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", session = "task" }
```

!!! note

    `barn finish` stops the session before this handler runs, so it works on every harness. A session kept running with `--keep-session` gets it live on Claude Code only, and [the handler fails](../concepts/handlers.md#send-to-the-tasks-session) on Codex and Grok Build until the run ends.

### Read the event log

`barn events` prints the latest changes, newest last:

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

Filter the JSON on each event's `kind` or `time`:

```sh
barn events --json --tail 500 | jq '.events[] | select(.kind == "task.finished")'
```

## Next

- [Work around usage limits](limits.md): switch tasks to another account when one hits its limit.
- [Write a recipe](../recipes.md): bundle your handlers to reuse them across tasks.
