# Write a recipe

Write a recipe to reuse a setup across tasks, such as a git worktree for each task with a repo. A recipe is a folder of [handlers](handlers.md) with a `recipe.toml`, which you can share and turn on or off per task.

Your config lists the recipes that apply to the tasks they match, and `--recipe` picks one for a single task.

## Write the recipe

Make a folder in [your recipes folder](reference/files.md), with a `recipe.toml` in it:

```toml
# repo-folder/recipe.toml, in your recipes folder
description = "Work in a folder of its own for a task with a repo"
match = { repo = "*" }

[steps]
setup = { shell = '"$BARN_RECIPE/make-folder.sh" "$BARN_TASK"' }
```

Name the folder with lowercase letters, digits and `-`. This one sets the [`setup` step](reference/config/steps.md#steps) for each task whose `TASK.md` has a `repo`. See [`recipe.toml`](reference/config/recipes.md#recipetoml) for every key.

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

Refer to a script as `"$BARN_RECIPE/make-folder.sh"`. `BARN_RECIPE` is the recipe's own folder, so its scripts travel with it.

A recipe can also clean up after itself. `barn rm` deletes the task's folder, and its `task.removed` event gives the folder the session ran in. This handler removes the worktree then:

```toml
[events]
"task.removed" = { shell = '"$BARN_RECIPE/remove-folder.sh"' }
```

```sh
#!/bin/sh
# repo-folder/remove-folder.sh, in your recipes folder
folder=$(jq -r '.data.folder // empty')
[ -n "$folder" ] && [ -d "$folder" ] || exit 0
git -C "$folder" worktree remove "$folder"
```

## Check what it runs

Print a recipe's steps and events, with its inputs filled in, without running anything:

```sh
barn recipe show repo-folder
```

Check all your recipes, with the rest of your setup:

```sh
barn doctor
```

It checks that each recipe parses, its `match` is well formed and its scripts exist and are executable.

## Choose which tasks get it

List a recipe in your config to give it to every task it matches. Without a `match`, it applies to every task:

```toml
recipes = ["repo-folder", "notify"]
```

A `match` can ask for several keys, and each can take a list. This one matches a coding or research task with a repo:

```toml
match = { type = ["coding", "research"], repo = "*" }
```

Your own `TASK.md` keys work too, since Barn keeps every key. This one matches each task with a `customer:` key:

```toml
match = { customer = "*" }
```

Pick or drop a recipe for one task:

```sh
barn start fix-login --recipe repo-folder
barn start fix-login --no-recipe notify
```

See the recipes a task gets, each with its reason:

```sh
barn show fix-login
```

See [Which recipes a task gets](explanation.md#which-recipes-a-task-gets) for how long a pick lasts, and [How layers combine](explanation.md#how-layers-combine) for what happens when two recipes set the same step.

## Ship a prompt with it

Keep a prompt in a file in the recipe's folder, and point the step at it:

```toml
[steps]
prompt = { skill = "/work-on-task", file = "$BARN_RECIPE/prompt.md" }
handoff = { text = "Pick up $BARN_TASK in $BARN_TASK_PATH. Notes are in $BARN_INPUT_NOTES." }

[inputs]
notes = { description = "the notes folder", default = "~/notes" }
```

The file's contents are sent as written. `text`, the `file` path and a `shell` command take [values](reference/config/values.md), such as `$BARN_TASK`. See [Messages](reference/config/handlers.md#messages) for the rules.

## Ask each user for a value

Ask each user for anything that differs between them, such as an account or a folder, with an input:

```toml
[inputs]
to = { description = "the account to move tasks to at a limit" }
window = { description = "the tmux window name", default = "barn" }

[steps]
on_limit = { switch_to = "$BARN_INPUT_TO" }
open = { shell = 'tmux new-window -n "$BARN_INPUT_WINDOW" "$BARN_ATTACH"' }
```

`$BARN_INPUT_<NAME>` works in shell commands, prompts, messages, `args`, `account` and `switch_to`. An input without a `default` is required.

Each user sets the inputs in their config, one table per recipe, as strings:

```toml
[recipe.auto-switch]
to = "claude-code:personal"
```

If a required input has no value, Barn refuses the command and says what to add. See [Inputs](reference/config/recipes.md#inputs) for the rules.

## Pass a value for one command

Pass a value to one command's handlers with `--var`. Unlike an [input](#ask-each-user-for-a-value), which each user sets once in their config, a var lasts for that command only. `--var confirm=staging` gives `$BARN_VAR_CONFIRM` to each handler that declares `confirm`:

```sh
barn start fix-login --recipe guard --var confirm=staging
```

A recipe declares the vars it reads under `[vars]`. Here a `guard` recipe's `launch` step refuses every launch unless `$BARN_VAR_CONFIRM` is `staging`, so `barn switch`, `reopen` and `restore` need the var too:

```toml
description = "Check the environment before each launch"

[vars]
confirm = { description = "the environment to allow" }

[steps]
launch = { shell = 'test "$BARN_VAR_CONFIRM" = staging || { echo "add --var confirm=staging" >&2; exit 1; }' }
```

Only the handlers of a file that declares a var get it. Barn never logs a var or keeps it on disk, so a var may carry a secret, as long as no prompt or message fills it in.

Your config declares its own vars under `[vars]` the same way.

`barn new --start` is one command, so a var given to it also reaches the start's handlers, such as the guard's check:

```sh
barn new fix-login --recipe guard --start --var confirm=staging
```

## Skip your usual steps for a small fix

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

`--start` creates and starts the task in one go. The recipe's `intake` applies as the task is created, then its `prompt` and `open` as it starts.

The [community cookbook](cookbooks.md#use-the-community-cookbook) has this recipe as `community/quick`.

## Put a whole setup together

Combine your own recipes with a cookbook's into one setup, with their inputs. This one uses `repo-folder` from [Write the recipe](#write-the-recipe) and four recipes from the [community cookbook](cookbooks.md#use-the-community-cookbook):

```toml
recipes = ["community/write-task", "repo-folder", "community/tmux-window", "community/auto-switch", "community/finish-summary"]

[recipe."community/write-task"]
account = "claude-code:work"

[recipe."community/auto-switch"]
to = "claude-code:personal"

[recipe."community/finish-summary"]
account = "claude-code:work"
```

| Recipe | What it does |
|---|---|
| `community/write-task` | Has an agent write each new task's `TASK.md` from what you type, on the account in `account` |
| `repo-folder` | Starts each task that has a `repo` in a worktree of its own |
| `community/tmux-window` | Opens each session in a new tmux window |
| `community/auto-switch` | Moves tasks to the account in `to` at a usage limit |
| `community/finish-summary` | Writes a short summary in the task's folder once it's done, on the account in `account` |

You can still pick a recipe for one task, such as `quick` and `guard` from above. `quick` puts Barn's own intake back, so `--start` can start the task at once:

```sh
barn new "fix the typo in README" --recipe quick --start
barn start fix-login --recipe guard --var confirm=staging
```

To share recipes like these, put them in a [cookbook](cookbooks.md#write-a-cookbook).
