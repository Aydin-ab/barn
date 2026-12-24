# Replace steps with handlers

Change what Barn does at a step of a task's life, or act on an event, with a shell command or a prompt of your own.

Handlers go in [your config](reference/files.md), or in a [recipe](recipes.md) to reuse and share them. [Steps](reference/config/steps.md#steps) lists each step and its default, and [Handlers](reference/config/handlers.md) every way to write one.

## Replace a step

You can replace a step under `[steps]`. For example, to open every session in a new tmux window:

```toml
[steps]
open = { shell = 'tmux new-window "$BARN_ATTACH"' }
```

The next `barn start` opens a tmux window instead of using your terminal.

Barn passes [values](reference/config/values.md) such as `BARN_TASK`, `BARN_TASK_PATH` and `BARN_SESSION` as environment variables.

## Choose the account or the folder

You can have a command pick each task's account with `choose`, or its folder with `setup`. Barn takes what the command prints. Here they run scripts of yours, from a `scripts` folder next to your config:

```toml
[steps]
choose = { shell = '~/.config/barn/scripts/pick-account.sh "$BARN_TASK"' }
setup = { shell = '~/.config/barn/scripts/make-worktree.sh "$BARN_TASK"' }
```

Print only the answer on stdout, and anything else on stderr. Print nothing to keep Barn's default. [Write a recipe](recipes.md#write-the-recipe) has a `setup` that makes a worktree per task.

## Refuse a launch or a finish

The `launch` step runs before every launch: `barn start`, `switch`, `reopen`, `restore`, and a switch by `barn watch`. The `finish` step runs before `barn finish`. Give either one a command that exits non-zero, with the reason on stderr:

```toml
[steps]
launch = { shell = 'git -C ~/src/api diff --quiet || { echo "~/src/api has uncommitted changes" >&2; exit 1; }' }
finish = { shell = '! grep -q "\[ \]" TASK.md || { echo "TASK.md has unchecked boxes" >&2; exit 1; }' }
```

Each command runs in the task's folder, next to its `TASK.md`. Barn shows the reason and changes nothing. A failed `finish` keeps the task *in progress*. Add `--force` to finish it anyway:

```sh
barn finish fix-login --force
```

`$BARN_COMMAND` names the command that launches: `start`, `switch`, `reopen`, `restore` or `watch`. This script checks only `barn start`, so switches, reopens and restores go through:

```sh
#!/bin/sh
[ "$BARN_COMMAND" = start ] || exit 0
git -C ~/src/api diff --quiet || { echo "~/src/api has uncommitted changes" >&2; exit 1; }
```

Save it as `~/.config/barn/scripts/check-api.sh`, then point the step at it with `launch = { shell = '~/.config/barn/scripts/check-api.sh' }`.

## Set your own prompt

You can set what a new session is told with `prompt`, and what it's told after a switch or a reopen with `handoff`:

```toml
[steps]
prompt = { skill = "/work-on-task", text = "$BARN_TASK_PATH" }
handoff = { file = "~/prompts/handoff.md" }
```

`barn start` now sends `/work-on-task`, a space, then the task's folder. A switch sends the file's contents.

A message can also take its text from a command:

```toml
[steps]
prompt = { skill = "/work-on-task", shell = 'cat "$BARN_TASK_PATH/TASK.md"' }
```

Use a `skill`, a text source (`text`, `file` or `shell`), or both. [Messages](reference/config/handlers.md#messages) has the rules for each.

## Run a command on an event

You can run a command after a change, with a handler under `[events]`. Key it by the event's kind, or `"*"` for every kind. These add each finished task to a log, and post every event to a webhook:

```toml
[events]
"task.finished" = { shell = 'echo "$BARN_TASK" >> ~/barn-done.log' }
"*" = { shell = 'curl -s -d @- https://example.com/barn-hook' }
```

It gets the event as JSON on stdin. If it fails, Barn warns and the command still succeeds. [Events](reference/events.md) lists every kind.

## Run a prompt on an event

You can send a prompt to a new background session instead:

```toml
[events]
"task.finished" = { prompt = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", account = "claude-code:work" }
```

Without `account`, it runs on the task's account. Barn fills in `$BARN_TASK` and its other values.

A prompt can also handle the `intake`, `open` and `on_limit` steps:

```toml
[steps]
# On barn new, an agent writes the task from your text
intake = { prompt = "Write the task in $BARN_TASK_PATH/TASK.md from this: $BARN_TEXT" }
# On barn start, a second agent reviews the plan, and you don't attach
open = { prompt = "Review the plan in $BARN_TASK_PATH/TASK.md and list its risks at the end" }
# At a usage limit, an agent on another account notes where each task stands
on_limit = { prompt = "Write where the task in $BARN_TASK_PATH/TASK.md stands in $BARN_TASK_PATH/STATUS.md", account = "claude-code:personal" }
```

The other steps need an answer or an exit status, which a prompt can't give.

## Send a prompt to the task's own session

A prompt handler starts a new session by default. You can send the prompt to a copy of the task's session instead, so the agent knows what it did:

```toml
[events]
"task.finished" = { prompt = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", session = "fork" }
```

The copy leaves the task's session untouched. [Supported harnesses](reference/harnesses.md) says which harnesses can fork.

You can also continue the task's session itself:

```toml
[events]
"task.finished" = { prompt = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", session = "task" }
```

Barn forks instead when it can't continue in place, such as while the session is still running.

[A prompt handler's session](reference/config/handlers.md#a-prompt-handlers-session) says where each one works.

## Go back to a default

You can put a step back to Barn's default in a recipe, whatever handlers came before it. Write `false` for it:

```toml
[steps]
open = false
```

The [fast-track recipe](recipes.md#skip-your-usual-steps-for-a-small-fix) does this for three steps.

## Pass arguments to a harness

You can pass arguments to every session Barn launches on a harness. List them as `args`:

```toml
[harness.claude-code]
args = ["--model", "opus"]
```

You can pass them for one launch after `--`:

```sh
barn start fix-login -- --model haiku
```

For one prompt handler, give the handler its own `args`:

```toml
[events]
"task.finished" = { prompt = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", args = ["--model", "haiku"] }
```

The later ones come last on the command line. [Args](reference/config/accounts.md#args) has the order, the values you can use and the flags Barn sets itself.

## Look through the event log

You can read what Barn logged, whether or not a handler ran:

```sh
barn events
```

It shows the last 20 changes, newest last. Add `--tail` to show more:

```sh
barn events --tail 50
```

Add `--follow` to keep printing new ones:

```sh
barn events --follow
```

Add `--since`, `--kind` or `--task` to narrow it down:

```sh
barn events --since 2h --kind task.finished --task fix-login
```

A handler that failed shows as `barn.handler_failed`, with the step or event it was for.
