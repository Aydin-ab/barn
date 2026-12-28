# React to events

You can run a command or send a message to a session each time something changes, such as a task finishing.

An event is a record of one such change.

Event [handlers](handlers/index.md) go under `[events]` in your config or a [recipe](recipes.md). Barn runs them after each change it logs.

## Run a command on an event

You can set a handler for one [kind](reference/events.md) of event or use `"*"` to run it on every event. These handlers add each finished task to a log and post every event to a webhook:

```toml
[events]
"task.finished" = { shell = 'echo "$BARN_TASK" >> ~/barn-done.log' }
"*" = { shell = 'curl -s -d @- https://example.com/barn-hook' }
```

Each handler reads the event as JSON on stdin.

Barn only warns when one fails. The command still succeeds.

## Start a session on an event

A [message](reference/config/handlers.md#where-a-message-goes) with `session = "new"` starts a new background session:

```toml
[events]
"task.finished" = { text = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", session = "new", account = "claude-code:work" }
```

It runs on the task's account unless you set `account`. Barn fills in `$BARN_TASK` and the other [variables](reference/config/variables.md).

A longer message can live in a file, which gets the same variables:

```toml
[events]
"task.finished" = { file = "~/prompts/summary.md", session = "new" }
```

## Send a message to the task's own session

Set `session = "task"` to send the message to the task's own session, which already knows what the agent did:

```toml
[events]
"task.finished" = { text = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", session = "task" }
```

Barn continues a stopped session with the message.

!!! note

    A Claude Code session that's still running gets the message live. Codex and Grok Build can't take one mid-run, so there [the handler fails](reference/config/handlers.md#the-tasks-session) until the run ends.

## Look through the event log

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
