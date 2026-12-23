# Recipes

A recipe bundles handlers for [steps](everyday-use.md#steps) and events, so your own way of working lives in your files, not in Barn. You choose which recipes a task gets: some always, some by a rule on its `TASK.md`, some per task.

## What a recipe is

A recipe is a folder in [your recipes folder](install.md#where-barn-keeps-things), holding a `recipe.toml` and any scripts it needs. Its name is lowercase letters, digits and `-`.

```toml
# repo-folder/recipe.toml, in your recipes folder
description = "Work in a folder of its own for a task with a repo"
when = { repo = "*" }

[steps]
setup = { shell = '"$BARN_RECIPE/make-folder.sh" "$BARN_TASK"' }
```

`BARN_RECIPE` is the recipe's own folder, so its scripts travel with it. A `recipe.toml` has seven keys, all optional:

| Key | What it holds |
|---|---|
| `description` | One line, shown by `barn config` and `barn recipe show` |
| `when` | A rule on `TASK.md` that says which tasks the recipe applies to |
| `includes` | Other recipes to apply first. See [Cookbooks](cookbooks.md#includes) |
| `[inputs]` | Values the recipe needs from each user |
| `[harness.<h>]` | `args` only: the harness's arguments for the task's own sessions on it, after the config's `[harness.<h>] args` (see [Args](reference/config.md#args)) |
| `[steps]` | Handlers for steps, in the same forms as the config |
| `[events]` | A handler, or a list of them, per event kind |

## Writing one

A step handler is a table: `{ shell = "…" }` for a shell command or `{ prompt = "…" }` for a prompt. For a step that answers, such as `setup`, the shell command prints the answer on stdout. A prompt gives no answer, so `choose`, `setup`, `prompt` and `handoff` refuse one with `E005`. `queue` and `finish` answer with the shell command's exit status, which a prompt can't give either, so they refuse one too. For a wrap-up prompt when a task finishes, put it on the `task.finished` event, which takes a prompt handler (see [Events and handlers](everyday-use.md#events-and-handlers)). Here `make-folder.sh` creates a fresh worktree of the task's repo and prints its path, so the session starts there:

```sh
#!/bin/sh
# repo-folder/make-folder.sh, in your recipes folder
set -e
repo=$(sed -n 's/^repo: *//p' "$BARN_TASK_PATH/TASK.md")
dir="$HOME/worktrees/$1"
git -C "$repo" worktree add "$dir" >&2
echo "$dir"
```

`prompt` and `handoff` take a message instead: a `skill`, and one of `text`, `file` or `shell` for the text after it. A recipe can carry its prompt as a file:

```toml
[steps]
prompt = { skill = "/work-on-task", file = "$BARN_RECIPE/prompt.md" }
handoff = { text = "Pick up $BARN_TASK in $BARN_TASK_PATH. Notes are in $BARN_INPUT_NOTES." }

[inputs]
notes = { description = "the notes folder", default = "~/notes" }
```

`$BARN_RECIPE` is the recipe's folder and `$BARN_INPUT_<NAME>` an input, in every handler field, `skill` included. `text`, the `file` path and a `shell` command also take the run's values, such as `$BARN_TASK`. The file's contents are sent as written. [Messages](reference/config.md#messages) has the rules.

[Values](reference/config.md#values) lists everything a handler gets, and [Events](reference/events.md) the JSON on a shell handler's stdin. Before you use a recipe, see what it would run:

```sh
barn recipe show repo-folder
```

To have your editor check a `recipe.toml` as you write it, start it with a [`#:schema` line](reference/config.md#checking-as-you-type). `barn doctor` checks every recipe: it parses, its `when` is well formed, and the scripts it names exist and are executable.

## Which recipes a task gets

- **Defaults.** List them in your config, in order: `recipes = ["repo-folder", "notify"]`. A default with no `when` applies to every task.
- **`when`.** A table of `TASK.md` keys, all of which must match: `"*"` means the key is there and not empty, a string means equal, a list means any of them. A missing key never matches. `barn new` has no `TASK.md` yet, so only defaults without `when`, and picks, apply to its intake.
- **Per task.** `--recipe <name>` picks a recipe, whatever its `when` says. `--no-recipe <name>` drops one. On `barn new` and `barn start` the choice is remembered until the task is done. On `switch`, `reopen`, `finish` and `reset` it holds for that command only. A `--no-recipe` on a later command drops an earlier pick.

```toml
when = { type = ["coding", "research"], repo = "*" }
```

`barn show <task>` lists the recipes in effect, each with its reason: `default`, `when: repo`, `picked`, `dropped` or `included by <name>`. `barn config` lists every recipe with its description.

## How they combine

The config comes first, then each default that applies, in order, then each pick.

- For a step that answers (`intake`, `choose`, `setup`, `prompt`, `handoff`, `on_limit`), the last recipe that sets it wins, and an empty answer falls back to the one before. These steps take one handler, not a list.
- For `queue`, `open` and `finish`, every recipe's handlers run, in order. These steps also take a list.
- Event handlers all run.

A recipe picked for a task sets that task's `on_limit`, and no other task's.

`false` on a step means Barn's own default. For a step that answers, it ignores everything before it. For `open`, it drops the earlier handlers, so the session opens in this terminal.

## Inputs

A recipe that needs a value that differs from user to user, such as an account or a folder, declares it as an input instead of hard-coding it:

```toml
[inputs]
to = { description = "the account to move tasks to at a limit" }
window = { description = "the tmux window name", default = "barn" }

[steps]
on_limit = { switch_to = "$BARN_INPUT_TO" }
open = { shell = 'tmux new-window -n "$BARN_INPUT_WINDOW" "$BARN_ATTACH"' }
```

An input without a default is required. Each user sets inputs in their config, one table per recipe, as strings. A value starting with `~/` means the home folder:

```toml
[recipe.auto-switch]
to = "claude-code:personal"
```

A recipe's shell commands, prompts, messages, `args`, `account` and `switch_to` use each input as `$BARN_INPUT_<NAME>`. An input is fixed text: a name such as `$BARN_TASK` in its value isn't filled in, and `barn doctor` warns about it. If a recipe in effect needs an input with no value, Barn refuses the command and says what to add. [Cookbooks](cookbooks.md#inputs) has the details.

## Values for one command: `--var`

`--var key=value`, repeatable, gives every handler the command runs the value: `$BARN_VAR_KEY` in a shell command, a prompt or a message, and a `vars` object in the JSON on stdin. It isn't remembered, and Barn never writes it to a file, so it may carry a secret: only the handlers that name it get it, and the programs they start inherit it. A key is lowercase letters, digits and `_`.

```sh
barn start fix-login --recipe guard --var confirm=staging
```

Here a `guard` recipe's `queue` step can refuse to start unless `$BARN_VAR_CONFIRM` names the right environment. Data that should stay with a task belongs in `TASK.md` instead.

## Fast track

For a small fix, skip your usual intake, prompt and open with a recipe that turns them back to Barn's defaults:

```toml
# quick/recipe.toml, in your recipes folder
description = "Fast track: Barn's built-in intake, prompt and open"

[steps]
intake = false
prompt = false
open = false
```

Leave it out of `recipes`, and pick it when you want it:

```sh
barn new "fix the typo in README" --recipe quick --start
```

`--start` creates the task and starts it in one go. It takes `start`'s `--account`, `--folder`, `--no-open` and `-- <args>`, and the picks and vars reach both the intake and the start.

## Example: one setup

A setup with four defaults and two recipes picked per task:

```toml
recipes = ["write-task", "repo-folder", "tmux-session", "auto-switch"]

[recipe.write-task]
account = "claude-code:work"

[recipe.repo-folder]
root = "~/src"

[recipe.auto-switch]
to = "claude-code:personal"
```

| Recipe | What it does |
|---|---|
| `write-task` | Writes `TASK.md` with a prompt session on the input `account`, which asks for the details |
| `repo-folder` | A worktree as the session's folder, with `when = { repo = "*" }`, so a task without a repo gets none. The input `root` is where repos live |
| `tmux-session` | Opens each session in a tmux window, with `tmux new-window "$BARN_ATTACH"` |
| `auto-switch` | Moves tasks to another account at a limit. The input `to` names it |
| `quick` | Not listed, but picked for fast-track tasks, as above |
| `guard` | Not listed, but picked per task, with `--var confirm=<environment>` |

To share recipes like these with others, put them in a [cookbook](cookbooks.md).
