# Handlers

Write a handler to run your own command or prompt in place of a step's default, or after an event. A handler is a table in one of three forms:

| Form | Runs |
|---|---|
| `{ shell = "cmd" }` | A shell command, run with `sh -c` in the task's folder, with the event as JSON on stdin |
| `{ prompt = "…", session = "new", account = "H:A", args = ["--model", "haiku"] }` | A prompt, in a background session. See [Prompt handlers](#prompt-handlers) |
| `{ switch_to = "H:A" }` | Switches the task to the account `H:A`, on `on_limit` only |

Handlers go under [`[steps]` and `[events]`](steps.md), and each gets the run's [variables](variables.md), such as the task's name.

## Answers

Some steps use what their handler gives back:

- `choose` and `setup` take what their shell command prints on stdout: an account for `choose`, a folder for `setup`.
- `prompt` and `handoff` answer with their [message](#messages).
- An empty answer falls back to the default, or to [the layer before](../../explanation.md#how-layers-combine).
- An `intake` handler writes `TASK.md` itself.
- `launch` and `finish` use the exit status: non-zero refuses.

## Failures

A step handler that fails or [times out](index.md#fixed-timeouts) stops the command. An event handler that fails is logged as `barn.handler_failed`, and the command still succeeds.

## Prompt handlers

| Key | Meaning |
|---|---|
| `prompt` | The prompt. Required |
| `session` | [Which session](#a-prompt-handlers-session): `"new"` (the default), `"task"` or `"fork"` |
| `account` | The account a new session runs on. Defaults to the task's, or to `default_account` on `on_limit` or for a task without one |
| `args` | Arguments for that session only, as a list of strings, after the harness's `args`. Claude Code ignores them when `"task"` continues a session |

Steps that need an answer or an exit status refuse a prompt handler: `choose`, `setup`, `prompt`, `handoff`, `launch` and `finish`.

## A prompt handler's session

| `session` | Where the prompt goes |
|---|---|
| `"new"` | A new background session in the task's folder (the default) |
| `"task"` | The task's own session. Barn continues it when it has stopped, and forks it when it can't, such as while it's running |
| `"fork"` | A copy of the task's current session, which stays untouched. Fails on a harness that [can't fork](../harnesses.md) |

- `"task"` and `"fork"` run on the task's account, in its session's folder, so they take no `account`.
- They need a task with a session: Barn refuses them on `intake`, `task.created`, `task.removed` and `harness.limit`, and they fail on a task without one.

## Messages

`prompt` and `handoff` take a message: the prompt a session starts with. A message is a table with a skill, a text or both:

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
| `shell` | The output of this command, run as any shell handler is |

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
