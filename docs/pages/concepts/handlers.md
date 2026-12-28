# Handlers

A handler replaces a [step](steps.md)'s default or runs after an [event](events.md). Each one gets [variables](../reference/variables.md) such as `$BARN_TASK`.

A handler takes one of three forms, and [Configuration files](../reference/config/index.md#handlers) lists their keys:

| Form                               | What it does                                                              | Works on                                                     |
| ---------------------------------- | ------------------------------------------------------------------------- | ------------------------------------------------------------ |
| A [shell command](#shell-commands) | Runs your command                                                         | Every step and event                                         |
| A [message](#messages)             | Sends text to a session: the one Barn starts, a new one or the task's own | `start_message`, `continue_message`, `write_task` and events |
| [`switch_to`](#switch_to)          | Switches the task to another account                                      | `on_limit`                                                   |

A message and `switch_to` use only what each harness supports and spare you its flags. A setup they don't cover can use a shell command that calls the harness itself with `$BARN_SESSION` and the other variables.

## Shell commands

`{ shell = "cmd" }` runs a command with `sh` in the task's folder. It reads the event as JSON on stdin and gets the variables in its environment.

A step takes something back from its shell command, such as the account it prints. [All steps](steps.md#all-steps) says what each step takes.

## Messages

A message is the text Barn sends to a session: a skill, and a text or a file.

```toml
[steps]
start_message = { skill = "/work-on-task", text = "$BARN_TASK_PATH" }
continue_message = { file = "~/prompts/continue.md" }
```

Barn sends it as `/skill <text>`, where `<text>` is the `text` or the file's contents. It sends the step's [default](steps.md#all-steps) when there's no skill and the text is empty.

!!! note "Variables in a message"

    Barn fills in only its own variables, so a `$HOME` in a file stays as written. Every `$$` becomes `$`, so write `$$BARN_TASK` to send the text `$BARN_TASK`.

### Where a message goes

A message on `start_message` or `continue_message` goes to the session Barn starts for the task. A message on `write_task` or an event says where it goes with `session`:

```toml
[steps]
write_task = { text = "Write the task in $BARN_TASK_PATH/TASK.md from this: $BARN_TEXT", session = "new" }

[events]
"task.finished" = { file = "summary.md", session = "task" }
```

`"new"` starts a background session in the task's folder, on the task's account unless the message names another. A new session uses its account's usage like any other.

The handler fails and starts nothing when its message comes out empty, such as from a blank file.

### The task's session

`session = "task"` sends the message to [the task's current session](sessions.md), on its account and in its folder, so it takes no `account`. Barn continues the session first if it has stopped.

It fails on a task without a session. Barn refuses it on `write_task`, `task.created`, `task.removed`, `harness.limit` and `harness.reset`.

A session that's still running gets the message only on a harness that can take one mid-run. A handler on `task.finished` works on every harness, because `barn finish` stops the session first unless you add `--keep-session`.

!!! note "Claude Code"

    A running session gets the message live, sent from another session named `barn`.

    The agent weighs it as a teammate's request rather than your own prompt, so it may decline one that doesn't fit its task. The session's permission prompts and rules still apply.

!!! note "Codex and Grok Build"

    They can't take a message while a session runs, so the handler fails there.

    You can still reach a running session by continuing it once its run ends. You can also stop it and continue it at once, but that interrupts the agent mid-step. A shell command can do either with the harness's own commands and `$BARN_SESSION`.

## `switch_to`

`{ switch_to = "claude-code:personal" }` switches the task to that account at a limit, as `barn switch` does. It works only on `on_limit`. [Work around usage limits](../customize/limits.md) shows it in use.

## Failures

A step handler that fails stops the command. An event handler that fails is logged as `barn.handler_failed`, and the command still succeeds.

A step handler times out after 600 seconds, and an event handler after 60.
