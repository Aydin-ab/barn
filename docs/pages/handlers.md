# Replace steps with handlers

Change what Barn does at a step of a task's life, or act on an event, with a shell command or a prompt of your own.

Handlers go in [your config](reference/files.md), or in a [recipe](recipes.md) to reuse and share them. [Steps](reference/config/steps.md#steps) lists each step and its default, and [Handlers](reference/config/handlers.md) every form.

## Replace a step

Set the step under `[steps]`. To open every session in a new tmux window:

```toml
[steps]
open = { shell = 'tmux new-window "$BARN_ATTACH"' }
```

The next `barn start` opens a tmux window instead of using your terminal.

Barn passes [values](reference/config/values.md) such as `BARN_TASK`, `BARN_TASK_PATH` and `BARN_SESSION` as environment variables.

## Choose the account or the folder

`choose` and `setup` take their shell command's output as the answer: an account for `choose`, a folder for `setup`. Print only the answer on stdout, and send anything else to stderr.

Print nothing to use the default. [Write a recipe](recipes.md#write-the-recipe) has a `setup` that makes a worktree per task.

## Refuse a start or a finish

Give `queue` or `finish` a shell command that exits non-zero. `queue` refuses the start before anything changes, and `finish` stops the finish unless you pass `--force`. What a `queue` command prints on stderr is the reason Barn shows.

## Set your own prompt

`prompt` sets what a new session is told, and `handoff` what it's told after a switch or a reopen:

```toml
[steps]
prompt = { skill = "/work-on-task", text = "$BARN_TASK_PATH" }
handoff = { file = "~/prompts/handoff.md" }
```

`barn start` now sends `/work-on-task`, a space, then the task's folder. A switch sends the file's contents.

Use a `skill`, one of `text`, `file` and `shell`, or both. [Messages](reference/config/handlers.md#messages) has the rules for each.

## Run a command on an event

Add a handler under `[events]`, keyed by the event's kind, or `"*"` for all:

```toml
[events]
"task.finished" = { shell = '~/.config/barn/log-done.sh "$BARN_TASK"' }
```

It runs after the command's change is made, with the event as JSON on stdin. If it fails, Barn warns, logs `barn.handler_failed`, and the command still succeeds. [Events](reference/events.md) lists every kind.

## Run a prompt on an event

`{ prompt = "…" }` starts a background session with that prompt:

```toml
[events]
"task.finished" = { prompt = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", account = "claude-code:work" }
```

Without `account`, it runs on the task's account. Barn fills in `$BARN_TASK` and its other values. Any other `$NAME` stays as written, and `$$` is a literal `$`.

A prompt can also handle the `intake`, `open` and `on_limit` steps. The other steps need an answer or an exit status, which a prompt can't give, so they refuse one.

## Send a prompt to the task's own session

A prompt handler starts a new session by default. Set `session` to use the task's instead:

```toml
[events]
"task.finished" = { prompt = "Write what you learned to $BARN_TASK_PATH/NOTES.md", session = "fork" }
```

- `session = "task"` continues the task's current session, so the agent still knows what it did. It forks instead when the session can't continue in place, for example after `barn finish` has moved the task's folder.
- `session = "fork"` continues a copy, and leaves the session itself untouched. [Supported harnesses](reference/harnesses.md) says which harnesses can fork.
- `session = "new"` is the default.

For a `task.finished` handler, use `session = "fork"`. The task's folder has already moved by then.

[A prompt handler's session](reference/config/handlers.md#a-prompt-handlers-session) says where each one works.

## Require a summary before a task is done

Ask for one in the prompt, and have the `finish` step check that it exists:

```toml
[steps]
prompt = { text = "Do the task in $BARN_TASK_PATH/TASK.md. When it's done, write a short summary in $BARN_TASK_PATH/SUMMARY.md." }
finish = { shell = 'test -s "$BARN_TASK_PATH/SUMMARY.md" || { echo "no SUMMARY.md yet" >&2; exit 1; }' }
```

`barn finish` then refuses a task with no summary, unless you pass `--force`. For a summary written after the task is done, use a `task.finished` prompt with `session = "fork"`, as above.

## Go back to a default

Write `false` for the step in a recipe, such as `open = false`, to ignore the handlers set before it. The [fast-track recipe](recipes.md#skip-your-usual-steps-for-a-small-fix) does this for three steps.

## Pass arguments to a harness

List them as `args`, for every session Barn launches on that harness:

```toml
[harness.claude-code]
args = ["--model", "opus"]
```

For one launch, put them after `--`: `barn start fix-login -- --model haiku`. For one prompt handler, give the handler its own `args`. The later ones come last on the command line.

[Args](reference/config/accounts.md#args) has the order, the values you can use and the flags Barn sets itself.

## Look through the event log

Every change is logged, whether or not a handler runs:

```sh
barn events --tail 50                           # the last 50 (20 by default), newest last
barn events --since 2h                          # all of the last two hours; or 30m, 3d
barn events --since 2026-12-20 --until 2026-12-21T09:00
barn events --kind task.finished --task fix-login
barn events --follow                            # keep printing new events as they come
barn events --tail 0 --follow                   # only the new ones
```

A handler that failed shows as `barn.handler_failed`, with the step or event it was for.
