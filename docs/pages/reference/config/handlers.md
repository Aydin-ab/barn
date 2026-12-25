# Handlers

Write a handler to run your own command or prompt in place of a step's default, or after an event. A handler is a table in one of three forms:

| Form | Runs |
|---|---|
| `{ shell = "cmd" }` | A shell command, run with `sh -c` in the task's folder, with the event as JSON on stdin |
| `{ prompt = "…", session = "new", account = "H:A", args = ["--model", "haiku"] }` | A prompt, in a background session. See [Prompt handlers](#prompt-handlers) |
| `{ switch_to = "H:A" }` | Switches the task to the account `H:A`, on `on_limit` only |

Handlers go under [`[steps]` and `[events]`](steps.md), and each gets the run's [values](values.md), such as the task's name.

## Answers

Some steps use what their handler gives back:

- `choose` and `setup` take what their shell command prints on stdout, trimmed: an account for `choose`, a folder for `setup`.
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
| `args` | Arguments for that session only, as a list of strings, after the harness's `args` |

Steps that need an answer or an exit status refuse a prompt handler: `choose`, `setup`, `prompt`, `handoff`, `launch` and `finish`.

## A prompt handler's session

| `session` | Where the prompt goes |
|---|---|
| `"new"` | A new background session in the task's folder (the default) |
| `"task"` | The task's own session. Barn continues it when it has stopped, and forks it when it can't, such as while it's running |
| `"fork"` | A copy of the task's current session, which stays untouched |

- `"task"` and `"fork"` run in the session's folder, on the task's account, so they don't take `account`.
- They need a task with a session, so `intake`, `task.created`, `task.removed` and `harness.limit` refuse them. Elsewhere, a handler that finds no session fails.
- Barn doesn't record the session they continue or start, so the task's own session stays the one `barn attach` opens and `barn finish` stops.
- On a harness that [can't fork](../harnesses.md), `"fork"` fails.
- With `"task"`, Claude Code keeps the session's first arguments, so `args` apply only when Barn forks instead.
- When the harness can't continue the session, Barn forks it and warns. It doesn't fork after a timeout, since the prompt may already have gone through.

## Messages

`prompt` and `handoff` take a message: the prompt a session starts with. A message is a table with a skill, a text or both:

```toml
[steps]
prompt = { skill = "/work-on-task", text = "$BARN_TASK_PATH" }
handoff = { file = "~/prompts/handoff.md" }
```

| Key | What it adds |
|---|---|
| `skill` | A skill or slash command, such as `"/work-on-task"`. It takes only a recipe's own [values](values.md), so put `$BARN_TASK` and the like in `text` |
| `text` | Literal text, with its [values](values.md) filled in |
| `file` | The file's contents, sent as written with no values filled in. A relative path starts from the config's folder, or the recipe's |
| `shell` | The output of this command, trimmed, run as any shell handler is |

Use at most one of `text`, `file` and `shell`. The message is the skill, then a space and the text. With no skill and an empty text, Barn falls back to its default prompt.
