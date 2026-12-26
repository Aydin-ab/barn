# Write a recipe

A recipe is a folder with a `recipe.toml` that sets [handlers](handlers.md) you can reuse across tasks.

You can list recipes in your config to apply them to every task they match, or pick one for a single task with `--recipe`.

## Write the recipe

Make a folder in [your recipes folder](reference/files.md#your-recipes-folder) with a `recipe.toml` in it:

```toml
# repo-folder/recipe.toml, in your recipes folder
description = "Work in a folder of its own for a task with a repo"
match = { repo = "*" }

[steps]
setup = { shell = '"$BARN_RECIPE/make-folder.sh" "$BARN_TASK"' }
```

This one sets the `setup` [step](reference/config/steps.md#steps) for each task whose `TASK.md` has a `repo`. See [every key](reference/config/recipes.md#recipetoml) a recipe takes.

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

Refer to a script as `"$BARN_RECIPE/make-folder.sh"` so it still works when you share the recipe. `BARN_RECIPE` is the recipe's own folder.

A recipe can also clean up after itself. `barn rm` deletes the task's folder and raises a `task.removed` event with the folder the session ran in. This handler uses it to remove the worktree:

```toml
[events]
"task.removed" = { shell = '"$BARN_RECIPE/remove-folder.sh"' }
```

```sh
#!/bin/sh
# repo-folder/remove-folder.sh, in your recipes folder
folder=$(jq -r '.data.work_dir // empty')
[ -n "$folder" ] && [ -d "$folder" ] || exit 0
git -C "$folder" worktree remove "$folder"
```

## Check what it runs

Print a recipe's steps and events with its inputs filled in, without running anything:

```sh
barn recipe show repo-folder
```

Check all your recipes along with the rest of your setup:

```sh
barn doctor
```

## Choose which tasks get it

List the recipe in your config. Without a `match`, it applies to every task:

```toml
recipes = ["repo-folder", "notify"]
```

A `match` reads the keys you put in `TASK.md`. This one matches a coding or research task with a repo:

```toml
match = { type = ["coding", "research"], repo = "*" }
```

Pick or drop a recipe for one task:

```sh
barn start fix-login --recipe repo-folder
barn start fix-login --no-recipe notify
```

See which recipes a task gets and why:

```sh
barn show fix-login
```

See [how long a pick lasts](explanation/steps-and-recipes.md#which-recipes-a-task-gets) and [what happens](explanation/steps-and-recipes.md#how-layers-combine) when two recipes set the same step.

## Ship a prompt with it

You can keep a prompt file in the recipe's folder and point to it in the step's [message](reference/config/handlers.md#messages):

```toml
[steps]
prompt = { skill = "/work-on-task", file = "$BARN_RECIPE/prompt.md" }
handoff = { text = "Pick up $BARN_TASK in $BARN_TASK_PATH. Notes are in $BARN_INPUT_NOTES." }

[inputs]
notes = { description = "the notes folder", default = "~/notes" }
```

You can use [variables](reference/config/variables.md) such as `$BARN_TASK` in `text`, in the `file` path and in a `shell` command. Barn sends the file's contents as written, without filling in variables.

## Give it inputs

A recipe can take [inputs](reference/config/recipes.md#inputs) for anything that differs between its users, such as an account or a folder. Declare them under `[inputs]` and read each one as `$BARN_INPUT_<NAME>`:

```toml
[inputs]
to = { description = "the account to move tasks to at a limit" }
window = { description = "the tmux window name", default = "barn" }

[steps]
on_limit = { switch_to = "$BARN_INPUT_TO" }
open = { shell = 'tmux new-window -n "$BARN_INPUT_WINDOW" "$BARN_ATTACH"' }
```

An input without a `default` is required.

Each user sets the values in their config under the recipe's own table:

```toml
[recipe.auto-switch]
to = "claude-code:personal"
```

Barn refuses the command when a required input has no value.

## Pass a value for one command

A var is like an [input](#give-it-inputs) that lasts for one command only. You pass it with `--var`.

`--var confirm=staging` gives `$BARN_VAR_CONFIRM` to each handler whose file declares `confirm`:

```sh
barn start fix-login --recipe guard --var confirm=staging
```

A recipe declares the vars it reads under `[vars]`. Here a `guard` recipe's `launch` step refuses every launch unless `$BARN_VAR_CONFIRM` is `staging`:

```toml
description = "Check the environment before each launch"

[vars]
confirm = { description = "the environment to allow" }

[steps]
launch = { shell = 'test "$BARN_VAR_CONFIRM" = staging || { echo "add --var confirm=staging" >&2; exit 1; }' }
```

`barn switch`, `reopen` and `restore` need the var too because they also launch the task. `barn watch` can't switch the task at a limit because it takes no `--var`.

Your config can declare its own vars under `[vars]` the same way.

A var can carry a secret because Barn never logs it or keeps it on disk. Keep such a var out of prompts and messages so it never reaches a session.

A var you give to `barn new --start` also reaches the handlers that run when the task starts:

```sh
barn new fix-login --recipe guard --start --var confirm=staging
```

## Put steps back to their defaults

A recipe can put steps back to Barn's defaults with `false`:

```toml
# quick/recipe.toml, in your recipes folder
description = "Fast track: Barn's built-in intake, prompt and open"

[steps]
intake = false
prompt = false
open = false
```

Leave it out of `recipes` and pick it when you want it:

```sh
barn new "fix the typo in README" --recipe quick --start
```

With `--start`, Barn creates and starts the task in one go, so the recipe's `intake`, `prompt` and `open` all apply.

[barn-cookbook](cookbooks.md#use-barn-cookbook) has this recipe as `barn-cookbook/quick`.

## Combine recipes

You can combine your own recipes with a cookbook's. This setup uses `repo-folder` from [Write the recipe](#write-the-recipe) and four recipes from [barn-cookbook](cookbooks.md#use-barn-cookbook):

```toml
recipes = ["barn-cookbook/write-task", "repo-folder", "barn-cookbook/tmux-window", "barn-cookbook/auto-switch", "barn-cookbook/finish-summary"]

[recipe."barn-cookbook/write-task"]
account = "claude-code:work"

[recipe."barn-cookbook/auto-switch"]
to = "claude-code:personal"

[recipe."barn-cookbook/finish-summary"]
account = "claude-code:work"
```

| Recipe | What it does |
|---|---|
| `barn-cookbook/write-task` | Has an agent on the account in `account` write each new task's `TASK.md` from what you type |
| `repo-folder` | Starts each task that has a `repo` in a worktree of its own |
| `barn-cookbook/tmux-window` | Opens each session in a new tmux window |
| `barn-cookbook/auto-switch` | Moves tasks to the account in `to` at a usage limit |
| `barn-cookbook/finish-summary` | Uses the account in `account` to write a short summary in the task's folder once the task is done |

You can still pick a recipe such as `quick` or `guard` for one task. The `quick` recipe brings back Barn's own intake so that `--start` can start the task at once:

```sh
barn new "fix the typo in README" --recipe quick --start
barn start fix-login --recipe guard --var confirm=staging
```

To share recipes like these, put them in a [cookbook](cookbooks.md#write-a-cookbook).
