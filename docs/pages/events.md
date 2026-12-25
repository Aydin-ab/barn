# React to events

React to events when something should happen after a change, such as logging each finished task or posting it to a webhook. An event is a record of one change, such as a task finishing.

Event handlers go under `[events]`, in your config or a [recipe](recipes.md), and Barn runs them after each change it logs.

## Run a command on an event

Key a handler by the event's kind, or `"*"` for every kind. These add each finished task to a log and post every event to a webhook:

```toml
[events]
"task.finished" = { shell = 'echo "$BARN_TASK" >> ~/barn-done.log' }
"*" = { shell = 'curl -s -d @- https://example.com/barn-hook' }
```

It gets the event as JSON on stdin. If it fails, Barn warns and the command still succeeds. See [Events](reference/events.md) for every kind.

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

See [A prompt handler's session](reference/config/handlers.md#a-prompt-handlers-session) for where each one works.

## Look through the event log

Read what Barn logged, whether or not a handler ran:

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
