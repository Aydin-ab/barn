# React to events

React to events when something should happen after a change, such as logging each finished task or posting it to a webhook. An event is a record of one change, such as a task finishing.

Event [handlers](handlers.md) go under `[events]` in your config or a [recipe](recipes.md). Barn runs them after each change it logs.

## Run a command on an event

Set a handler for an event's [kind](reference/events.md), or for `"*"` to run on every event. These add each finished task to a log and post every event to a webhook:

```toml
[events]
"task.finished" = { shell = 'echo "$BARN_TASK" >> ~/barn-done.log' }
"*" = { shell = 'curl -s -d @- https://example.com/barn-hook' }
```

Each handler reads the event as JSON on stdin.

If one fails, Barn warns and the command still succeeds.

## Run a prompt on an event

Send a prompt to a new background session:

```toml
[events]
"task.finished" = { prompt = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", account = "claude-code:work" }
```

Without `account`, it runs on the task's account. Barn fills in `$BARN_TASK` and the other [variables](reference/config/variables.md).

## Send a prompt to the task's own session

A prompt handler starts a new session by default. `session = "fork"` sends it to a copy of the task's session instead, so the agent knows what it did:

```toml
[events]
"task.finished" = { prompt = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", session = "fork" }
```

The copy leaves the task's session untouched. Not every harness [can fork](reference/harnesses.md).

`session = "task"` continues the task's session itself:

```toml
[events]
"task.finished" = { prompt = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", session = "task" }
```

Barn forks instead when it can't continue in place, such as while the session runs.

See [where each one works](reference/config/handlers.md#a-prompt-handlers-session).

## Look through the event log

Look back at what changed, such as which tasks finished:

```sh
barn events
```

It shows the last 20 changes, newest last. Add `--tail` for more:

```sh
barn events --tail 50
```

Add `--follow` to keep printing new ones:

```sh
barn events --follow
```

Add `--since`, `--kind` or `--task` to narrow it down:

```sh
barn events --since 2h --kind task.finished --task fix-login
```

A failed handler shows as `barn.handler_failed`, with its step or event.
