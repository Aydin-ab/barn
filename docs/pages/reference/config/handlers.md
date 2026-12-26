# Handlers

A handler runs your own command or prompt in place of a step's default or after an event. You write it as a table in one of three forms:

| Form | Runs |
|---|---|
| `{ shell = "cmd" }` | A shell command, run by `sh` in the task's folder. It gets the [event](../events.md#what-a-handler-receives) on stdin |
| `{ prompt = "…" }` | A prompt, in a background session. See [Prompt handlers](#prompt-handlers) |
| `{ switch_to = "claude-code:personal" }` | Switches the task to that account, on `on_limit` only |

Handlers go under [steps and events](steps.md), and each one gets [variables](variables.md) such as the task's name.

## Answers

| Step | Its handler's answer |
|---|---|
| `choose` | The account its shell command prints |
| `setup` | The folder its shell command prints |
| `prompt`, `handoff` | Its [message](#messages) |
| `intake` | The `TASK.md` it writes |
| `launch`, `finish` | Its exit status: non-zero refuses |

An empty answer falls back to the default, or to [the layer before](../../explanation/steps-and-recipes.md#how-layers-combine).

## Failures

A step handler that fails stops the command. An event handler that fails is logged as `barn.handler_failed`, and the command still succeeds.

A step handler times out after 600 seconds, and an event handler after 60.

## Prompt handlers

| Key | Meaning |
|---|---|
| `prompt` | The prompt. Required |
| `session` | [Which session](#a-prompt-handlers-session): `"new"` (the default), `"task"` or `"fork"` |
| `account` | The account a new session runs on. It defaults to the task's account, but on `on_limit` or for a task without an account it defaults to `default_account` |
| `args` | Arguments for that session only, such as `["--model", "haiku"]`. Barn adds them after the harness's `args`. Claude Code ignores them when `"task"` continues a session |

The `choose`, `setup`, `prompt`, `handoff`, `launch` and `finish` steps refuse a prompt handler because they need an answer or an exit status.

## A prompt handler's session

| `session` | Where the prompt goes |
|---|---|
| `"new"` | A new background session in the task's folder (the default) |
| `"task"` | The task's own session. Barn continues it when it has stopped and forks it when it can't be continued, such as while it's running |
| `"fork"` | A copy of the task's current session, which stays untouched. Fails on a harness that [can't fork](../harnesses.md) |

- `"task"` and `"fork"` run on the task's account in its session's folder, so they take no `account`.
- They fail on a task without a session, and Barn refuses them on `intake`, `task.created`, `task.removed` and `harness.limit`.

## Messages

`prompt` and `handoff` take a message, which is the prompt a session starts with. You write it as a table with a skill, a text or both:

```toml
[steps]
prompt = { skill = "/work-on-task", text = "$BARN_TASK_PATH" }
handoff = { file = "~/prompts/handoff.md" }
```

| Key | What it adds |
|---|---|
| `skill` | A skill or slash command, such as `"/work-on-task"`. It takes only a recipe's own [variables](variables.md), so put `$BARN_TASK` and the like in `text` |
| `text` | Literal text, with its [variables](variables.md) filled in |
| `file` | The file's contents, sent as written with no values filled in. A relative path starts from the config's folder, or the recipe's |
| `shell` | The output of this command, which runs like any shell handler |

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
