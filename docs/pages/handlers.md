# Replace steps with handlers

Replace a step when Barn's default doesn't fit how you work, such as opening each session in tmux. A [step](reference/config/steps.md#steps) is one decision or action in a command, and each has a default.

A [handler](reference/config/handlers.md) is your own shell command or prompt, run at a step of a task's life or after an [event](events.md). Handlers go in [your config](reference/files.md), or in a [recipe](recipes.md) to reuse and share them.

## Replace a step

Replace a step under `[steps]`. This one opens every session in a new tmux window:

```toml
[steps]
open = { shell = 'tmux new-window "$BARN_ATTACH"' }
```

The next `barn start` opens a tmux window instead of your terminal.

Barn sets [variables](reference/config/variables.md) such as `BARN_TASK`, `BARN_TASK_PATH` and `BARN_SESSION` in the command's environment.

## Choose the account or the folder

A shell command on `choose` picks each task's account, and one on `setup` picks its folder. Barn uses what the command prints.

Here both run scripts of yours:

```toml
[steps]
choose = { shell = '~/.config/barn/scripts/pick-account.sh "$BARN_TASK"' }
setup = { shell = '~/.config/barn/scripts/make-worktree.sh "$BARN_TASK"' }
```

Print only the answer on stdout, and anything else on stderr. Print nothing to keep Barn's default.

A `setup` script can also [make a worktree for each task](recipes.md#write-the-recipe).

## Refuse a launch or a finish

The `launch` step runs before every launch, and `finish` before `barn finish`. A command that exits non-zero refuses it, with the reason on stderr:

```toml
[steps]
launch = { shell = 'git -C ~/src/api diff --quiet || { echo "~/src/api has uncommitted changes" >&2; exit 1; }' }
finish = { shell = '! grep -q "\[ \]" TASK.md || { echo "TASK.md has unchecked boxes" >&2; exit 1; }' }
```

Each command runs in the task's folder, next to its `TASK.md`.

Barn shows the reason and changes nothing, so a failed `finish` keeps the task *in progress*. You can still [force the finish](tasks.md#finish-a-task).

`$BARN_COMMAND` names the launching command: `start`, `switch`, `reopen`, `restore` or `watch`. This script checks only `barn start`, so switches, reopens and restores go through:

```sh
#!/bin/sh
[ "$BARN_COMMAND" = start ] || exit 0
git -C ~/src/api diff --quiet || { echo "~/src/api has uncommitted changes" >&2; exit 1; }
```

Save it as `~/.config/barn/scripts/check-api.sh`, then make it your `launch` handler:

```toml
[steps]
launch = { shell = '~/.config/barn/scripts/check-api.sh' }
```

## Set your own prompt

Set what a new session is told with `prompt`. Set what it's told after a switch, a reopen or a restore with `handoff`:

```toml
[steps]
prompt = { skill = "/work-on-task", text = "$BARN_TASK_PATH" }
handoff = { file = "~/prompts/handoff.md" }
```

`barn start` now sends `/work-on-task <task folder>`, and a switch sends the file's contents.

A [message](reference/config/handlers.md#messages) can also take its text from a command:

```toml
[steps]
prompt = { skill = "/work-on-task", shell = 'cat "$BARN_TASK_PATH/TASK.md"' }
```

Use a `skill`, a text source, or both. The text source is one of `text`, `file` or `shell`.

## Have an agent handle a step

A prompt can handle the `intake`, `open` and `on_limit` steps in a new background session:

```toml
[steps]
# On barn new, an agent writes the task from your text
intake = { prompt = "Write the task in $BARN_TASK_PATH/TASK.md from this: $BARN_TEXT" }
# On barn start, a second agent reviews the plan, and you don't attach
open = { prompt = "Review the plan in $BARN_TASK_PATH/TASK.md and list its risks at the end" }
# At a usage limit, an agent on another account notes where each task stands
on_limit = { prompt = "Write where the task in $BARN_TASK_PATH/TASK.md stands in $BARN_TASK_PATH/STATUS.md", account = "claude-code:personal" }
```

## Go back to a default

`false` in a recipe puts a step back to Barn's default, whatever handlers came before it:

```toml
[steps]
open = false
```

The [fast-track recipe](recipes.md#skip-your-usual-steps-for-a-small-fix) does this for three steps.
