# Handlers

A handler is a table in one of three forms. A plain string such as `"cmd"` isn't one: write `{ shell = "cmd" }`.

| Form | Runs |
|---|---|
| `{ shell = "cmd" }` | A shell command, run with `sh -c` in the task's folder. It gets the event as JSON on stdin |
| `{ prompt = "…", session = "new", account = "H:A", args = ["--model", "haiku"] }` | The prompt, in a background session, with its [values](values.md) filled in. Only `prompt` is required. See [Prompt handlers](#prompt-handlers) |
| `{ switch_to = "H:A" }` | For `on_limit` only: switches the task to the account `H:A` |

A handler gets the run's [values](values.md), such as the task's name.

## Answers

Some steps use what their handler gives back:

- `choose` and `setup` take what their shell command prints on stdout, trimmed: an account for `choose`, a folder for `setup`.
- `prompt` and `handoff` answer with their [message](#messages).
- An empty answer falls back to the default, or to [the layer before](../../explanation.md#how-layers-combine).
- An `intake` handler writes `TASK.md` itself.
- `launch` and `finish` use the exit status: non-zero refuses.

## Timeouts

A step handler has 600 seconds, and an event handler 60. A step handler that fails or times out is an error, `E009`. An event handler that fails is logged as `barn.handler_failed`, and the command still succeeds.

## Prompt handlers

A prompt handler takes these keys:

| Key | Meaning |
|---|---|
| `prompt` | The prompt. Required |
| `session` | [Which session](#a-prompt-handlers-session): `"new"` (the default), `"task"` or `"fork"` |
| `account` | The account a new session runs on. The default is the task's account. For `on_limit`, or when there's no task account, it's `default_account` |
| `args` | Arguments for that session only, as a list of strings. They come after the harness's `args`. Only a prompt handler takes `args` |

A prompt handler gives no answer or exit status, so `choose`, `setup`, `prompt`, `handoff`, `launch` and `finish` refuse it. Events and the other steps take it.

## A prompt handler's session

`session` sets where the prompt goes:

| `session` | Where the prompt goes |
|---|---|
| `"new"` | A new background session in the task's folder. The default |
| `"task"` | The task's own session. Barn continues it when it has stopped, and forks it when it can't, such as while it's running |
| `"fork"` | A copy of the task's current session. The session itself is untouched |

- `"task"` and `"fork"` run in the session's folder, on the task's account, so they don't take `account`.
- They need a task with a session. `intake`, `task.created`, `task.removed` and `harness.limit` never have one, so they refuse `"task"` and `"fork"`. Elsewhere, a handler that finds no session fails.
- Barn doesn't record the session they continue or start. The task's own session stays the one `barn attach` opens and `barn finish` stops.
- On a harness that can't fork, `"fork"` fails with `E010`. [Supported harnesses](../harnesses.md) says which can.
- With `"task"`, Claude Code keeps the session's first arguments, so `args` don't apply. They do apply when Barn forks instead.
- When the harness refuses to continue the session, Barn forks it and warns `<task>: couldn't continue its session in place, so Barn forked it`. If the fork fails too, the handler fails with the fork's error. On a harness that can't fork, it fails with the first error.
- When continuing times out or gives no session id, Barn doesn't fork, since the prompt may already have gone through, and the handler fails with that error.

## Messages

`prompt` and `handoff` take a message: the prompt a session starts with. A message is a table with a skill, a text or both:

```toml
[steps]
prompt = { skill = "/work-on-task", text = "$BARN_TASK_PATH" }
handoff = { file = "~/prompts/handoff.md" }
```

| Key | What it adds |
|---|---|
| `skill` | A skill or slash command to start with, such as `"/work-on-task"`. It starts with `/`. It's fixed text, so it takes only a recipe's own [values](values.md). Put a name such as `$BARN_TASK` in `text` |
| `text` | Literal text, with its [values](values.md) filled in |
| `file` | The file's contents, sent as written. Names inside the file aren't filled in, but the path takes [values](values.md), other `$VAR`s and a leading `~/`. A relative path starts from the config's folder, or the recipe's. A file that's missing or unreadable fails the step (`E009`) |
| `shell` | The output of this command, trimmed. It runs as any shell handler does, with the same variables |

Use at most one of `text`, `file` and `shell`. The message is the skill, a space, then the text. With no text, it's the skill alone. With no skill and an empty text, Barn falls back to its default prompt.

Barn refuses any other key, two text sources, a prompt handler or `switch_to` in a message. It also refuses `skill`, `text` or `file` on other steps and on events. `barn doctor` checks that a `file` exists, unless its path holds a value known only when a task runs.
