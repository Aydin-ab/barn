# Handlers

A handler replaces a [step](steps.md)'s default or runs after an [event](../events.md). Each one gets [variables](variables.md) such as `$BARN_TASK`.

Any handler can be a shell command. Barn also builds in the jobs most setups need:

| Form                                     | What it does                                                                                            |
| ---------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| `{ shell = "cmd" }`                      | Runs a command with `sh` in the task's folder. It gets the [event](../events.md#handler-input) on stdin |
| `{ skill = "…", text = "…" }`            | A [message](#messages): the text a session starts with                                                  |
| `{ agent = "…" }`                        | Starts an [agent](#agents) on a job of its own                                                          |
| `{ switch_to = "claude-code:personal" }` | Switches the task to that account                                                                       |

The built-in forms use only what each harness supports, and spare you its flags. For a setup they don't cover, write a shell handler that calls the harness yourself, with `$BARN_SESSION` and the other variables.

## Where each form works

| Where                      | Forms                  |
| -------------------------- | ---------------------- |
| `intake`                   | `shell` or `agent`     |
| `choose`, `setup`          | `shell`                |
| `prompt`, `handoff`        | A message              |
| `launch`, `open`, `finish` | `shell`                |
| `on_limit`                 | `switch_to` or `shell` |
| Events                     | `shell` or `agent`     |

## Answers

A step takes something back from its handler, such as the account to use or whether to go on:

| Step                | Its handler's answer                                                 |
| ------------------- | -------------------------------------------------------------------- |
| `choose`            | The account its shell command prints                                 |
| `setup`             | The folder its shell command prints                                  |
| `prompt`, `handoff` | Its [message](#messages)                                             |
| `intake`            | The `TASK.md` it writes                                              |
| `launch`, `finish`  | Its exit status: non-zero refuses                                    |
| `on_limit`          | Any output from its shell command, which says it dealt with the task |

An empty answer falls back to the default, or to [the layer before](recipes.md#how-layers-combine).

## Failures

A step handler that fails stops the command. An event handler that fails is logged as `barn.handler_failed`, and the command still succeeds.

A step handler times out after 600 seconds, and an event handler after 60.

## Messages

A message is the text a session starts with. The `prompt` and `handoff` steps take one, and so does an [agent](#agents).

You write it as a table with a skill, a text or both:

```toml
[steps]
prompt = { skill = "/work-on-task", text = "$BARN_TASK_PATH" }
handoff = { file = "~/prompts/handoff.md" }
```

| Key     | What it adds                                                                                                                                            |
| ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `skill` | A skill or slash command, such as `"/work-on-task"`. It takes only a recipe's own [variables](variables.md), so put `$BARN_TASK` and the like in `text` |
| `text`  | Literal text, with its [variables](variables.md) filled in                                                                                              |
| `file`  | The file's contents, with their variables filled in. A relative path starts from the config's folder, or the recipe's                                   |
| `shell` | The output of this command, which runs like any shell handler                                                                                           |

!!! note

    Barn fills in only its own variables, so a `$HOME` in a file stays as written. Every `$$` becomes `$`, so write `$$BARN_TASK` to send the text `$BARN_TASK`.

Barn sends the message as:

```text
/skill <text>
```

`<text>` is the `text`, the `file`'s contents or the `shell` command's output.

With no skill and an empty text, Barn sends its default prompt:

```text
Do the task in TASK.md at $BARN_TASK_PATH.
```

The default for `handoff` adds a sentence:

```text
Do the task in TASK.md at $BARN_TASK_PATH. Continue where the last session stopped.
```

## Agents

An `agent` handler starts an agent on a job of its own, such as writing a new task's `TASK.md` or a summary once a task is done:

```toml
[steps]
intake = { agent = "Write the task in $BARN_TASK_PATH/TASK.md from this: $BARN_TEXT" }

[events]
"task.finished" = { agent = { file = "summary.md" }, session = "task" }
```

| Key       | Meaning                                                                                                                                            |
| --------- | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| `agent`   | The [message](#messages) it starts with. A string is its `text`. Required                                                                          |
| `session` | [Which session](#an-agents-session) it runs in: `"new"` (the default) or `"task"`                                                                  |
| `account` | The account a new session runs on. It defaults to the task's account, or to `default_account` for a task without one                               |
| `args`    | Arguments for that session only, such as `["--model", "haiku"]`. Barn adds them after the harness's `args`. Claude Code ignores them with `"task"` |

If its message comes out empty, such as from a blank file, the handler fails and starts nothing.

## An agent's session

| `session` | Where the message goes                                         |
| --------- | -------------------------------------------------------------- |
| `"new"`   | A new background session in the task's folder                  |
| `"task"`  | The task's own session, which Barn continues if it has stopped |

- `"task"` runs on the task's account in its session's folder, so it takes no `account`.
- It fails on a task without a session, and Barn refuses it on `intake`, `task.created`, `task.removed` and `harness.limit`.

A session that's still running gets the message only on a harness that can take one mid-run. On `task.finished` it works on every harness, because `barn finish` stops the session first unless you pass `--keep-session`.

!!! note "Claude Code"

    A running session gets the message live, sent from another session named `barn`.

    The agent weighs it as a teammate's request rather than your own prompt, so it may decline one that doesn't fit its task. The session's permission prompts and rules still apply.

!!! note "Codex and Grok Build"

    They can't take a message while a session runs, so the handler fails there.

    To reach a running session anyway, wait for its run to end and then continue it. You can also stop it and continue it at once, but that interrupts the agent mid-step.

    A shell handler can do either with the harness's own commands and `$BARN_SESSION`.
