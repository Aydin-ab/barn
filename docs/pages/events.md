# React to events

You can run your own command or prompt each time something changes, such as a task finishing.

An event is a record of one such change.

Event [handlers](handlers.md) go under `[events]` in your config or a [recipe](recipes.md). Barn runs them after each change it logs.

## Run a command on an event

You can set a handler for one [kind](reference/events.md) of event or use `"*"` to run it on every event. These handlers add each finished task to a log and post every event to a webhook:

```toml
[events]
"task.finished" = { shell = 'echo "$BARN_TASK" >> ~/barn-done.log' }
"*" = { shell = 'curl -s -d @- https://example.com/barn-hook' }
```

Each handler reads the event as JSON on stdin.

If one fails, Barn warns and the command still succeeds.

## Run a prompt on an event

A handler can also send a prompt to a new background session:

```toml
[events]
"task.finished" = { prompt = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", account = "claude-code:work" }
```

Without `account`, it runs on the task's account. Barn fills in `$BARN_TASK` and the other [variables](reference/config/variables.md).

## Send a prompt to the task's own session

A prompt handler starts a new session by default. Set `session = "task"` to send the prompt to the task's own session, which already knows what the agent did:

```toml
[events]
"task.finished" = { prompt = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", session = "task" }
```

If the session has stopped, Barn continues it with the prompt.

!!! note

    A Claude Code session that's still running gets the prompt live, as a message. Codex and Grok Build can't take a prompt mid-run, so there [the handler fails](reference/config/handlers.md#a-prompt-handlers-session) until the run ends.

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

To pick one kind or a time span, filter the JSON. Each event has its `kind` and `time`:

```sh
barn events --json --tail 500 | jq '.events[] | select(.kind == "task.finished")'
```

A failed handler appears in the log as a `barn.handler_failed` event that names its step or event.
