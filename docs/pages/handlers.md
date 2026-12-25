# Replace steps with handlers

Replace a step when Barn's default doesn't fit how you work, such as opening each session in tmux. A handler is your own shell command or prompt, run at a step of a task's life or after an event.

Handlers go in [your config](reference/files.md), or in a [recipe](recipes.md) to reuse and share them.

See [Steps](reference/config/steps.md#steps) for each step and its default, and [Handlers](reference/config/handlers.md) for every way to write one.

## Replace a step

Replace a step under `[steps]`. This one opens every session in a new tmux window:

```toml
[steps]
open = { shell = 'tmux new-window "$BARN_ATTACH"' }
```

The next `barn start` opens a tmux window instead of your terminal.

Barn passes [values](reference/config/values.md) such as `BARN_TASK`, `BARN_TASK_PATH` and `BARN_SESSION` as environment variables.

## Choose the account or the folder

A command can pick each task's account with `choose`, or its folder with `setup`. Barn takes what it prints. Here they run scripts of yours, in a `scripts` folder next to your config:

```toml
[steps]
choose = { shell = '~/.config/barn/scripts/pick-account.sh "$BARN_TASK"' }
setup = { shell = '~/.config/barn/scripts/make-worktree.sh "$BARN_TASK"' }
```

Print only the answer on stdout and anything else on stderr, or nothing to keep Barn's default. See [Write a recipe](recipes.md#write-the-recipe) for a `setup` that makes a worktree per task.

## Refuse a launch or a finish

The `launch` step runs before every launch: `barn start`, `switch`, `reopen`, `restore`, and a switch by `barn watch`. The `finish` step runs before `barn finish`. A command that exits non-zero refuses it, with the reason on stderr:

```toml
[steps]
launch = { shell = 'git -C ~/src/api diff --quiet || { echo "~/src/api has uncommitted changes" >&2; exit 1; }' }
finish = { shell = '! grep -q "\[ \]" TASK.md || { echo "TASK.md has unchecked boxes" >&2; exit 1; }' }
```

Each command runs in the task's folder, next to its `TASK.md`. Barn shows the reason and changes nothing, so a failed `finish` keeps the task *in progress*. Add `--force` to finish anyway:

```sh
barn finish fix-login --force
```

`$BARN_COMMAND` names the launching command: `start`, `switch`, `reopen`, `restore` or `watch`. This script checks only `barn start`, so switches, reopens and restores go through:

```sh
#!/bin/sh
[ "$BARN_COMMAND" = start ] || exit 0
git -C ~/src/api diff --quiet || { echo "~/src/api has uncommitted changes" >&2; exit 1; }
```

Save it as `~/.config/barn/scripts/check-api.sh` and set `launch = { shell = '~/.config/barn/scripts/check-api.sh' }`.

## Set your own prompt

Set what a new session is told with `prompt`, and what it's told after a switch, a reopen or a restore with `handoff`:

```toml
[steps]
prompt = { skill = "/work-on-task", text = "$BARN_TASK_PATH" }
handoff = { file = "~/prompts/handoff.md" }
```

`barn start` now sends `/work-on-task <task folder>`, and a switch sends the file's contents.

A message can also take its text from a command:

```toml
[steps]
prompt = { skill = "/work-on-task", shell = 'cat "$BARN_TASK_PATH/TASK.md"' }
```

Use a `skill`, a text source (`text`, `file` or `shell`), or both. See [Messages](reference/config/handlers.md#messages) for the rules.

## Run a command on an event

Run a command after a change with a handler under `[events]`. Key it by the event's kind, or `"*"` for every kind. These add each finished task to a log and post every event to a webhook:

```toml
[events]
"task.finished" = { shell = 'echo "$BARN_TASK" >> ~/barn-done.log' }
"*" = { shell = 'curl -s -d @- https://example.com/barn-hook' }
```

It gets the event as JSON on stdin. If it fails, Barn warns and the command still succeeds. See [Events](reference/events.md) for every kind.

## Run a prompt on an event

Or send a prompt to a new background session:

```toml
[events]
"task.finished" = { prompt = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", account = "claude-code:work" }
```

Without `account`, it runs on the task's account. Barn fills in `$BARN_TASK` and the other values.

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

A prompt handler starts a new session by default. `session = "fork"` sends it to a copy of the task's session instead, so the agent knows what it did:

```toml
[events]
"task.finished" = { prompt = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", session = "fork" }
```

The copy leaves the task's session untouched. Not every harness [can fork](reference/harnesses.md).

`session = "task"` continues the task's session itself:

```toml
[events]
"task.finished" = { prompt = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", session = "task" }
```

Barn forks instead when it can't continue in place, such as while the session runs.

See [A prompt handler's session](reference/config/handlers.md#a-prompt-handlers-session) for where each one works.

## Go back to a default

In a recipe, `false` puts a step back to Barn's default, whatever handlers came before it:

```toml
[steps]
open = false
```

The [fast-track recipe](recipes.md#skip-your-usual-steps-for-a-small-fix) does this for three steps.

## Pass arguments to a harness

Pass arguments to every session Barn launches on a harness with `args`:

```toml
[harness.claude-code]
args = ["--model", "opus"]
```

Or for one launch, after `--`:

```sh
barn start fix-login -- --model haiku
```

Or for one prompt handler, with its own `args`:

```toml
[events]
"task.finished" = { prompt = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", args = ["--model", "haiku"] }
```

The later ones come last on the command line. See [Harness arguments](reference/config/accounts.md#harness-arguments) for the order, the values you can use and the flags Barn sets itself.

## Look through the event log

Read what Barn logged, whether or not a handler ran:

```sh
barn events
```

It shows the last 20 changes, newest last. Add `--tail` for more:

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

A failed handler shows as `barn.handler_failed`, with its step or event.
