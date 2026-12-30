# Handlers

A handler replaces a [step](steps.md)'s default or runs after an [event](events.md). Each one gets [variables](../reference/variables.md) such as `$BARN_TASK`.

A shell command is the general form of a handler: it runs any command, on any step or event. Messages and switches are [built-in handlers](#built-in-handlers) for what most setups need, so each takes one line of config and no harness flags.

| Form                               | What it does                                                              | Works on                                                     |
| ---------------------------------- | ------------------------------------------------------------------------- | ------------------------------------------------------------ |
| A [shell command](#shell-commands) | Runs your command                                                         | Every step and event                                         |
| A [message](#messages)             | Sends text to a session: the one Barn starts, a new one or the task's own | `start_message`, `continue_message` and events              |
| A [switch](#switches)              | Switches the task to another account                                      | `on_limit`                                                   |

Fall back to a shell command for anything the built-in handlers don't cover, such as calling the harness itself with `$BARN_SESSION`. Each form has its own [keys](../reference/configuration.md#handlers).

## Shell commands

`{ shell = "cmd" }` runs a command in the task's folder. It reads the event as JSON on stdin and gets the variables in its environment.

A step's command has 10 minutes to finish, and an event's 60 seconds. Barn ends a command that runs longer, and the handler fails.

!!! note "Which shell"

    Barn uses `/bin/sh` whatever your own shell is, so a recipe runs the same for everyone. Call a script for anything that needs another shell.

A step takes [its answer](steps.md#all-steps) from its shell command, such as the account it prints.

## Built-in handlers

Messages and switches are conveniences that rely on features a harness may lack or change between releases. A shell command works on every harness and gives full control.

### Messages

A message is the text Barn sends to a session: a skill, and a text or a file.

```toml
[steps]
start_message = { skill = "/work-on-task", text = "$BARN_TASK_PATH" }
continue_message = { file = "~/prompts/continue.md" }
```

Barn sends it as `/skill <text>`, where `<text>` is the `text` or the file's contents. It sends the step's [default](steps.md#all-steps) when there's no skill and the text is empty.

Barn fills in its [variables](../reference/variables.md#scope) in the text and in a file's contents. An event's message fails when it comes out empty, such as from a blank file.

A step's message goes to the session Barn starts for the task. An event's message picks its session with `session`:

```toml
[events]
"task.created" = { text = "Draft a plan for $BARN_TASK in $BARN_TASK_PATH/PLAN.md", session = "new" }
"task.finished" = { file = "summary.md", session = "task" }
```

#### Send to a new session

`session = "new"` starts a background session in the task's folder. It runs on the task's account unless the message sets `account`.

Barn doesn't track it, so `barn attach` can't open it. Claude Code names it after the task, the event and the time, such as `fix-login-task-finished-20261229-143205`. Open it by part of its name, after setting `CLAUDE_CONFIG_DIR` to the account's [sign-in folder](../reference/harnesses.md) unless it's the default:

```sh
claude attach fix-login-task-finished
```

Codex and Grok Build run it headless, so there's nothing to open.

#### Send to the task's session

`session = "task"` sends the message to [the task's current session](sessions.md). Barn continues a stopped session with it. The session keeps its own account, so the message takes no `account`.

Only Claude Code takes a message while the session runs. The agent weighs it as a teammate's request, so it may decline one that doesn't fit its task. The session's permission rules still apply.

The handler fails on Codex and Grok Build while the session runs. A handler on `task.finished` works on every harness, since `barn finish` stops the session first unless you pass `--keep-session`.

A `"task"` message fails on a task without a session. Barn refuses one on `task.created`, `task.removed`, `harness.limit` and `harness.reset`, which never have one.

### Switches

`{ switch_to = "claude-code:personal" }` switches the task to that account at a limit, as `barn switch` does. It works only on `on_limit`. [Switch tasks at a limit](../customize/limits.md#switch-tasks-at-a-limit) with it.

## Failures

A step handler that fails stops the command. An event handler that fails is logged as `barn.handler_failed`, and the command still succeeds.

A step handler times out after 600 seconds, and an event handler after 60.

## Next

- [Usage and limits](usage-and-limits.md): how Barn reads each account's usage, and what happens at a limit.
