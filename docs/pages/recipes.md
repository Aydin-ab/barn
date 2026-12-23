# Write a recipe

Bundle [handlers](handlers.md) into a folder you can reuse, share, and turn on or off per task.

## Write the recipe

Make a folder in [your recipes folder](reference/files.md), named with lowercase letters, digits and `-`, and put a `recipe.toml` in it:

```toml
# repo-folder/recipe.toml, in your recipes folder
description = "Work in a folder of its own for a task with a repo"
when = { repo = "*" }

[steps]
setup = { shell = '"$BARN_RECIPE/make-folder.sh" "$BARN_TASK"' }
```

This one sets the [`setup` step](reference/config.md#steps) for each task whose `TASK.md` has a `repo`. [`recipe.toml`](reference/config.md#recipetoml) lists every key.

Then add the script it runs. This one makes a worktree of the task's repo and prints its path, so the session starts there:

```sh
#!/bin/sh
# repo-folder/make-folder.sh, in your recipes folder
set -e
repo=$(sed -n 's/^repo: *//p' "$BARN_TASK_PATH/TASK.md")
dir="$HOME/worktrees/$1"
git -C "$repo" worktree add "$dir" >&2
echo "$dir"
```

Make it executable, with `chmod +x make-folder.sh`. Refer to a script as `"$BARN_RECIPE/make-folder.sh"`: `BARN_RECIPE` is the recipe's own folder, so its scripts travel with it.

## Check what it runs

```sh
barn recipe show repo-folder
```

This prints the recipe's steps and events with its inputs filled in, and runs nothing. `barn doctor` checks that every recipe parses, that its `when` is well formed, and that its scripts exist and are executable.

To have [your editor check it](install.md#check-your-config-as-you-type) as you type, start the file with a `#:schema` line. From `recipes/<name>/recipe.toml`, the schema is two folders up:

```toml
#:schema ../../recipe.schema.json
description = "Work in a folder of its own for a task with a repo"
```

## Choose which tasks get it

For every task that matches its `when`, list the recipe in your config. Without a `when`, it applies to every task:

```toml
recipes = ["repo-folder", "notify"]
```

A `when` can ask for several keys, and each can take a list. This one matches a coding or research task with a repo:

```toml
when = { type = ["coding", "research"], repo = "*" }
```

For one task, pick or drop a recipe on the command line:

```sh
barn start fix-login --recipe repo-folder
barn start fix-login --no-recipe notify
```

`barn show <task>` lists the recipes in effect, each with its reason. [Which recipes a task gets](explanation.md#which-recipes-a-task-gets) explains how long a pick lasts, and [How layers combine](explanation.md#how-layers-combine) what happens when two recipes set the same step.

## Ship a prompt with it

Put the prompt in a file in the recipe's folder, and point the step at it:

```toml
[steps]
prompt = { skill = "/work-on-task", file = "$BARN_RECIPE/prompt.md" }
handoff = { text = "Pick up $BARN_TASK in $BARN_TASK_PATH. Notes are in $BARN_INPUT_NOTES." }

[inputs]
notes = { description = "the notes folder", default = "~/notes" }
```

The file's contents are sent as written. `text`, the `file` path and a `shell` command take [values](reference/config.md#values), such as `$BARN_TASK`. [Messages](reference/config.md#messages) has the rules.

## Ask each user for a value

Declare anything that differs from user to user, such as an account or a folder, as an input:

```toml
[inputs]
to = { description = "the account to move tasks to at a limit" }
window = { description = "the tmux window name", default = "barn" }

[steps]
on_limit = { switch_to = "$BARN_INPUT_TO" }
open = { shell = 'tmux new-window -n "$BARN_INPUT_WINDOW" "$BARN_ATTACH"' }
```

`$BARN_INPUT_<NAME>` works in shell commands, prompts, messages, `args`, `account` and `switch_to`. An input without a `default` is required.

Each user sets the inputs in their config, one table per recipe, as strings. A value starting with `~/` means the home folder:

```toml
[recipe.auto-switch]
to = "claude-code:personal"
```

If a required input has no value, Barn refuses the command and says what to add. [Inputs](reference/config.md#inputs) has the rules.

## Pass a value for one command

`--var key=value` gives the command's handlers `$BARN_VAR_KEY`:

```sh
barn start fix-login --recipe guard --var confirm=staging
```

Here a `guard` recipe's `queue` step can refuse the start unless `$BARN_VAR_CONFIRM` names the right environment.

A var isn't remembered or written to a file, so it may carry a secret. Data that should stay with a task belongs in its `TASK.md`.

## Skip your usual steps for a small fix

Write a recipe that sets steps back to Barn's defaults with `false`:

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

`--start` creates the task and starts it in one go. The recipe applies to both, and so do any `--var`s. `--account`, `--folder`, `--no-open` and `-- <args>` work as on `barn start`.

## Put a whole setup together

List the recipes every task should get, with their inputs:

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

To share recipes like these, put them in a [cookbook](cookbooks.md).
