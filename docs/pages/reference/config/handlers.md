# Handlers

A handler replaces a [step](steps.md)'s default or runs after an [event](../events.md). Each one gets [variables](variables.md) such as `$BARN_TASK`.

Every handler can be a [shell command](#shell-handlers). Barn builds three handlers on top of it for the jobs most setups need:

| Handler                   | What it does                            | Works on                            |
| ------------------------- | --------------------------------------- | ----------------------------------- |
| A [message](#messages)    | Gives a session the text it starts with | `start_message`, `continue_message` |
| An [agent](#agents)       | Starts an agent on a job of its own     | `write_task` and events             |
| [`switch_to`](#switch_to) | Switches the task to another account    | `on_limit`                          |

The built-in handlers use only what each harness supports and spare you its flags. A setup they don't cover can use a shell handler that calls the harness itself with `$BARN_SESSION` and the other variables.

## Shell handlers

`{ shell = "cmd" }` runs a command with `sh` in the task's folder. It works on every step and event, and gets the [event](../events.md#handler-input) on stdin.

### What its output means

A step takes something back from its handler, such as the account to use or whether to go on:

| Step                                | Its handler's answer                          |
| ----------------------------------- | --------------------------------------------- |
| `choose_account`                    | The account it prints                         |
| `setup_folder`                      | The folder it prints                          |
| `start_message`, `continue_message` | The message it prints                         |
| `write_task`                        | The `TASK.md` it writes                       |
| `check_launch`, `check_finish`      | Its exit status: non-zero refuses             |
| `on_limit`                          | Any output, which says it dealt with the task |

An empty answer falls back to the default, or to [the layer before](recipes.md#how-layers-combine).

## Built-in handlers

### Messages

A message is the text a session starts with. The `start_message` and `continue_message` steps take one, and so does an [agent](#agents).

You write it as a table with a skill, and a text or a file:

```toml
[steps]
start_message = { skill = "/work-on-task", text = "$BARN_TASK_PATH" }
continue_message = { file = "~/prompts/continue.md" }
```

| Key     | What it adds                                                                                                                                            |
| ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `skill` | A skill or slash command, such as `"/work-on-task"`. It takes only a recipe's own [variables](variables.md), so put `$BARN_TASK` and the like in `text` |
| `text`  | Literal text, with its [variables](variables.md) filled in                                                                                              |
| `file`  | The file's contents, with their variables filled in. A relative path starts from the config's folder, or the recipe's                                   |

!!! note

    Barn fills in only its own variables, so a `$HOME` in a file stays as written. Every `$$` becomes `$`, so write `$$BARN_TASK` to send the text `$BARN_TASK`.

Barn sends the message as:

```text
/skill <text>
```

`<text>` is the `text` or the `file`'s contents.

Barn sends its default prompt when there's no skill and the text is empty:

```text
Do the task in TASK.md at $BARN_TASK_PATH.
```

The default for `continue_message` adds a sentence:

```text
Do the task in TASK.md at $BARN_TASK_PATH. Continue where the last session stopped.
```

### Agents

An `agent` handler starts an agent on a job of its own, such as writing a new task's `TASK.md` or a summary once a task is done:

```toml
[steps]
write_task = { agent = "Write the task in $BARN_TASK_PATH/TASK.md from this: $BARN_TEXT" }

[events]
"task.finished" = { agent = { file = "summary.md" }, session = "task" }
```

| Key       | Meaning                                                                                                                                            |
| --------- | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| `agent`   | The [message](#messages) it starts with. A string is its `text`. Required                                                                          |
| `session` | [Which session](#an-agents-session) it runs in: `"new"` (the default) or `"task"`                                                                  |
| `account` | The account a new session runs on. It defaults to the task's account, or to `default_account` for a task without one                               |
| `args`    | Arguments for that session only, such as `["--model", "haiku"]`. Barn adds them after the harness's `args`. Claude Code ignores them with `"task"` |

The handler fails and starts nothing when its message comes out empty, such as from a blank file.

#### An agent's session

| `session` | Where the message goes                                         |
| --------- | -------------------------------------------------------------- |
| `"new"`   | A new background session in the task's folder                  |
| `"task"`  | The task's own session, which Barn continues if it has stopped |

- `"task"` runs on the task's account in its session's folder, so it takes no `account`.
- It fails on a task without a session, and Barn refuses it on `write_task`, `task.created`, `task.removed` and `harness.limit`.

A session that's still running gets the message only on a harness that can take one mid-run. A handler on `task.finished` works on every harness, because `barn finish` stops the session first unless you pass `--keep-session`.

!!! note "Claude Code"

    A running session gets the message live, sent from another session named `barn`.

    The agent weighs it as a teammate's request rather than your own prompt, so it may decline one that doesn't fit its task. The session's permission prompts and rules still apply.

!!! note "Codex and Grok Build"

    They can't take a message while a session runs, so the handler fails there.

    You can still reach a running session by continuing it once its run ends. You can also stop it and continue it at once, but that interrupts the agent mid-step.

    A shell handler can do either with the harness's own commands and `$BARN_SESSION`.

### `switch_to`

`{ switch_to = "claude-code:personal" }` switches the task to that account at a limit, as `barn switch` does. It works only on `on_limit`, and [Work around usage limits](../../handlers/limits.md) shows it in use.

## Failures

A step handler that fails stops the command. An event handler that fails is logged as `barn.handler_failed`, and the command still succeeds.

A step handler times out after 600 seconds, and an event handler after 60.
