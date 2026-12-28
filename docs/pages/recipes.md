# Write a recipe

A recipe is a folder with a `recipe.toml` that sets [handlers](handlers/index.md) you can reuse across tasks.

You can list recipes in your config to apply them to every task they match, or pick one for a single task with `--recipe`.

## Make a recipe

1. Write the recipe's `recipe.toml` in a new folder of your [recipes folder](reference/files.md#your-recipes-folder), such as `~/.config/barn/recipes/repo-folder/`:

    ```toml
    description = "Work in a folder of its own for a task with a repo"
    match = { repo = "*" }

    [steps]
    setup_folder = { shell = '"$BARN_RECIPE/make-folder.sh" "$BARN_TASK"' }
    ```

    This one sets the `setup_folder` [step](reference/config/steps.md#steps) for each task whose `TASK.md` has a `repo`. See [every key](reference/config/recipes.md#recipetoml) a recipe takes.

2. Write the script it runs. This one makes a worktree of the task's repo and prints its path so the session starts there:

    ```sh
    #!/bin/sh
    set -e
    repo=$(sed -n 's/^repo: *//p' "$BARN_TASK_PATH/TASK.md")
    dir="$HOME/worktrees/$1"
    git -C "$repo" worktree add "$dir" >&2
    echo "$dir"
    ```

    Refer to a script as `"$BARN_RECIPE/make-folder.sh"` so it still works when you share the recipe. `BARN_RECIPE` is the recipe's own folder.

    !!! warning

        Don't forget to make the script executable:

        ```sh
        chmod +x ~/.config/barn/recipes/repo-folder/make-folder.sh
        ```

3. Check what it runs with its inputs filled in, without running anything:

    ```sh
    barn recipe show repo-folder
    ```

    `barn doctor` checks all your recipes along with the rest of your setup.

4. Optionally, declare [inputs](reference/config/recipes.md#inputs) in the `recipe.toml` for values that each user sets in their config, such as an account.

## Clean up after a task

A recipe can also clean up after itself. `barn rm` deletes the task's folder and raises a `task.removed` event with the folder the session ran in.

This handler uses it to remove the worktree:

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

See [how long a pick lasts](reference/config/recipes.md#which-recipes-a-task-gets) and [what happens](reference/config/recipes.md#how-layers-combine) when two recipes set the same step.

## Ship a prompt with it

You can keep a prompt file in the recipe's folder and point to it in the step's [message](reference/config/handlers.md#messages):

```toml
[steps]
start_message = { skill = "/work-on-task", file = "$BARN_RECIPE/prompt.md" }
continue_message = { text = "Pick up $BARN_TASK in $BARN_TASK_PATH. Notes are in $BARN_INPUT_NOTES." }

[inputs]
notes = { description = "the notes folder", default = "~/notes" }
```

You can use [variables](reference/config/variables.md) such as `$BARN_TASK` in `text`, in the `file` path and its contents, and in a `shell` command.

## Put steps back to their defaults

A recipe can put steps back to Barn's defaults with `false`:

```toml
# quick/recipe.toml, in your recipes folder
description = "Fast track: Barn's own write_task, start_message and open_session"

[steps]
write_task = false
start_message = false
open_session = false
```

Leave it out of `recipes` and pick it when you want it:

```sh
barn new "fix the typo in README" --recipe quick --start
```

With `--start`, Barn creates and starts the task in one go, so the recipe's `write_task`, `start_message` and `open_session` all apply.

[barn-cookbook](cookbooks.md#add-barns-official-cookbook) has this recipe as `barn-cookbook/quick`.

## Combine recipes

You can combine your own recipes with a cookbook's. This setup uses `repo-folder` from [Make a recipe](#make-a-recipe) and four recipes from [barn-cookbook](cookbooks.md#add-barns-official-cookbook):

```toml
recipes = ["barn-cookbook/write-task", "repo-folder", "barn-cookbook/tmux-window", "barn-cookbook/auto-switch", "barn-cookbook/finish-summary"]

[recipe."barn-cookbook/write-task"]
account = "claude-code:work"

[recipe."barn-cookbook/auto-switch"]
to = "claude-code:personal"

[recipe."barn-cookbook/finish-summary"]
account = "claude-code:work"
```

| Recipe                         | What it does                                                                                      |
| ------------------------------ | ------------------------------------------------------------------------------------------------- |
| `barn-cookbook/write-task`     | Has an agent on the account in `account` write each new task's `TASK.md` from what you type       |
| `repo-folder`                  | Starts each task that has a `repo` in a worktree of its own                                       |
| `barn-cookbook/tmux-window`    | Opens each session in a new tmux window                                                           |
| `barn-cookbook/auto-switch`    | Moves tasks to the account in `to` at a usage limit                                               |
| `barn-cookbook/finish-summary` | Uses the account in `account` to write a short summary in the task's folder once the task is done |

You can still pick a recipe such as `quick` for one task. It brings back Barn's own `write_task` so that `--start` can start the task at once:

```sh
barn new "fix the typo in README" --recipe quick --start
```

## Share it in a cookbook

Put the recipe in a `recipes/` folder in [your cookbook](cookbooks.md#write-a-cookbook):

```text
my-cookbook/
  recipes/
    repo-folder/
      recipe.toml
      make-folder.sh
      remove-folder.sh
```

Its users pick it by its full name:

```toml
recipes = ["my-cookbook/repo-folder"]
```

Nothing in a cookbook runs until they pick it.

## Check it before you share

Check each recipe as a new user would, with a scratch config that sets only its inputs:

```sh
barn recipe show my-cookbook/repo-folder --config scratch.toml
barn doctor --config scratch.toml
```

Every line of `barn doctor` should say `ok`.
