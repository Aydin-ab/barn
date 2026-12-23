# Handlers

A handler is a table in one of three forms. A plain string isn't one: `"cmd"` is `E005`, which says to write `{ shell = "cmd" }`.

| Form | Runs |
|---|---|
| `{ shell = "cmd" }` | A shell command (`sh -c`), run as written in the task folder, with the event as JSON on stdin |
| `{ prompt = "…", session = "new", account = "H:A", args = ["--model", "haiku"] }` | The prompt, in a background session, with its [values](values.md) filled in. Only `prompt` is required. See [Prompt handlers](#prompt-handlers) |
| `{ switch_to = "H:A" }` | Built in. `on_limit` only: moves the task to `H:A` |

A handler gets the run's [values](values.md), such as the task's name.

## Answers

- A step that answers takes its shell handler's stdout, trimmed: `choose` a `harness:account`, `setup` a folder.
- `prompt` and `handoff` answer with their [message](#messages).
- An empty answer falls back to the default, or to [the layer before](../../explanation.md#how-layers-combine).
- An `intake` handler writes `TASK.md` itself.
- `queue` and `finish` answer with the handler's exit status.

## Timeouts

600 seconds for a step handler, 60 seconds for an event handler. A step handler that fails or times out is `E009`. An event handler that fails is logged as `barn.handler_failed` and never fails the command.

## Prompt handlers

| Key | Meaning |
|---|---|
| `prompt` | The prompt. Required |
| `session` | [Which session](#a-prompt-handlers-session): `"new"` (the default), `"task"` or `"fork"` |
| `account` | The account a new session runs on. Without it, that's the task's current account. It's `default_account` for `on_limit`, whose task is on the account at its limit, and when there's no task or the task has no account |
| `args` | A list of strings, for that session only, after the harness's own `[harness.<h>] args`. `args` on any other form is a bad handler (`E005`) |

A prompt handler gives no answer or exit status, so `choose`, `setup`, `prompt`, `handoff`, `queue` and `finish` refuse it with `E005`. Events and the other steps take it.

## A prompt handler's session

| `session` | Where the prompt goes |
|---|---|
| `"new"` | A new background session in the task's folder. The default |
| `"task"` | The task's current session. One that has stopped continues. When it can't continue in place, it forks instead. That happens while it's running, or after `barn finish` has moved the task's folder |
| `"fork"` | A copy of the task's current session. The session itself is untouched |

- `"task"` and `"fork"` run in the session's folder, on the task's account, since the session lives there. `account` with either is `E005`.
- They need a task with a session. `intake`, `task.created`, `task.removed` and `harness.limit` never have one, so there they're `E005`. Elsewhere, a handler that finds none fails, as any handler does.
- Barn doesn't record the session they continue or start. The task's own session stays the one `barn attach` opens and `barn finish` stops.
- A harness that can't fork, as [Supported harnesses](../harnesses.md) lists, takes only `"task"`, and `"fork"` there fails with `E010`.
- With `"task"`, Claude Code keeps the arguments the session started with, so `args` don't apply. They do apply to a fork Barn starts instead.
- When the harness refuses to continue the session and Barn forks it, it warns `<task>: couldn't continue its session in place, so Barn forked it`. If the fork fails too, the handler fails with the fork's error. On a harness that can't fork, the handler fails with the first error.
- When continuing times out or gives no session id, Barn doesn't fork, since the prompt may already have gone through. The handler fails with that error.
- For a `task.finished` handler, write `"fork"`, since `barn finish` has moved the folder by then.

## Messages

`prompt` and `handoff` take a message, the prompt the session starts with, as a table with a skill, a text or both:

```toml
[steps]
prompt = { skill = "/work-on-task", text = "$BARN_TASK_PATH" }
handoff = { file = "~/prompts/handoff.md" }
```

| Key | What it adds |
|---|---|
| `skill` | A skill or slash command to start with, such as `"/work-on-task"`. It must start with `/`, and is fixed text: it takes only a recipe's own [values](values.md), and any other name, such as `$BARN_TASK`, is `E005`. Put such a name in `text` |
| `text` | Literal text, with its [values](values.md) filled in |
| `file` | The contents of the file at this path, as written: no name inside it is filled in. The path takes [values](values.md), any other `$VAR`, and a `~/` at its start. A relative one starts from the config's folder, or the recipe's in a recipe. A file that's missing or can't be read fails the step (`E009`) |
| `shell` | The output of this command, trimmed. It runs as any shell handler does, with the same variables |

Use at most one of `text`, `file` and `shell`. The message is the skill, a space, then the text. With no text, it's the skill alone. With no skill and an empty text, Barn falls back to its default prompt.

Any other key, two text sources, a prompt handler or `switch_to` here is `E005`, and so is `skill`, `text` or `file` on any other step or an event. `barn doctor` checks that a `file` exists, unless its path has a value known only when a task runs.
