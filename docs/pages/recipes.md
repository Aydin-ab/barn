# Write a recipe

A [recipe](concepts/recipes.md) bundles your [handlers](customize/index.md) so you can reuse them across tasks and share them.

## Make a recipe

1. Create the recipe's folder in your [recipes folder](reference/files.md#recipes-folder):

    ```sh
    barn recipe new repo-folder
    ```

    ```text
    Created repo-folder in ~/.config/barn/recipes/repo-folder.
    ```

    It holds a starter `recipe.toml`, a `README.md`, and a `check.sh` that checks what the recipe needs before each launch.

2. Set what the recipe does in its `recipe.toml`:

    ```toml
    description = "Work in a folder of its own for a task with a repo"
    match = { repo = "*" }

    [steps]
    check_launch = { shell = '"$BARN_RECIPE/check.sh"' }
    setup_folder = { shell = '"$BARN_RECIPE/make-folder.sh" "$BARN_TASK"' }
    ```

    This one sets the `setup_folder` [step](concepts/steps.md#replacing-a-step) for each task whose `TASK.md` has a `repo`, and keeps the starter's `check_launch`. See [every key](reference/config/index.md#recipetoml) a recipe takes.

3. Write the script it runs. This one makes a worktree of the task's repo and prints its path so the session starts there:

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

        Make the script executable:

        ```sh
        chmod +x ~/.config/barn/recipes/repo-folder/make-folder.sh
        ```

4. Preview what the recipe runs:

    ```sh
    barn recipe show repo-folder
    ```

    `barn doctor` checks all your recipes along with the rest of your setup.

5. Optionally, declare [inputs](concepts/recipes.md#inputs) in the `recipe.toml` for values that each user sets in their config, such as an account.

## Clean up after a task

`barn remove` deletes the task's folder and logs a `task.removed` event with the folder the session ran in.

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

## Choose matching tasks

List the recipe in your config:

```toml
recipes = ["repo-folder", "notify"]
```

A recipe without a `match` applies to every task. A `match` reads the keys you put in `TASK.md`. This one matches a coding or research task with a repo:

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

See [how long a pick lasts](concepts/recipes.md#default-recipes) and [what happens](concepts/recipes.md#layers) when two recipes set the same step.

## Bundle a prompt

Keep a prompt file in the recipe's folder and point to it in the step's [message](concepts/handlers.md#messages):

```toml
[steps]
start_message = { skill = "/work-on-task", file = "$BARN_RECIPE/prompt.md" }
continue_message = { text = "Pick up $BARN_TASK in $BARN_TASK_PATH. Notes are in $BARN_INPUT_NOTES." }

[inputs]
notes = { description = "the notes folder", default = "~/notes" }
```

## Restore default steps

A recipe can put steps back to Barn's defaults with `false`:

```toml
# quick/recipe.toml, in your recipes folder
description = "Fast track: Barn's own write_task, start_message and open_session"

[steps]
write_task = false
start_message = false
open_session = false
```

Leave it out of `recipes` and pick it for one task:

```sh
barn new "fix the typo in README" --recipe quick --start
```

`--start` creates and starts the task in one go, so the recipe's `write_task`, `start_message` and `open_session` all apply.

The [community cookbook](cookbooks.md#add-the-community-cookbook) has this recipe as `barn-cookbook/quick`.

## Combine recipes

This setup mixes the `repo-folder` recipe [made above](#make-a-recipe) with four from the [community cookbook](cookbooks.md#add-the-community-cookbook):

```toml
recipes = ["barn-cookbook/write-task", "repo-folder", "barn-cookbook/tmux-window", "barn-cookbook/auto-switch", "barn-cookbook/finish-summary"]

[recipe."barn-cookbook/write-task"]
account = "claude-code:work"

[recipe."barn-cookbook/auto-switch"]
account = "claude-code:personal"

[recipe."barn-cookbook/finish-summary"]
account = "claude-code:work"
```

| Recipe                                                                                             | What it does                                                                                      |
| -------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------- |
| [`barn-cookbook/write-task`](https://aydin-ab.github.io/barn-cookbook/recipes/write-task/)         | Has an agent on the account in `account` write each new task's `TASK.md` from what you type       |
| `repo-folder`                                                                                      | Starts each task that has a `repo` in a worktree of its own                                       |
| [`barn-cookbook/tmux-window`](https://aydin-ab.github.io/barn-cookbook/recipes/tmux-window/)       | Opens each session in a new tmux window                                                           |
| [`barn-cookbook/auto-switch`](https://aydin-ab.github.io/barn-cookbook/recipes/auto-switch/)       | Moves tasks to the account in `account` at a usage limit                                          |
| [`barn-cookbook/finish-summary`](https://aydin-ab.github.io/barn-cookbook/recipes/finish-summary/) | Uses the account in `account` to write a short summary in the task's folder once the task is done |

`--recipe` still adds a recipe such as `quick` to one task. It brings back Barn's own `write_task` so that `--start` can start the task at once:

```sh
barn new "fix the typo in README" --recipe quick --start
```

## Share a recipe

Put the recipe in a `recipes/` folder in [your cookbook](cookbooks.md#write-a-cookbook):

```text
my-cookbook/
  recipes/
    repo-folder/
      README.md
      recipe.toml
      check.sh
      make-folder.sh
      remove-folder.sh
```

Or start it there with `--dir`:

```sh
barn recipe new repo-folder --dir ~/src/my-cookbook/recipes
```

Its users pick it by its full name:

```toml
recipes = ["my-cookbook/repo-folder"]
```

## Validate a recipe

Check each recipe and view in your cookbook as a new user's Barn would load them:

```sh
barn cookbook check ~/src/my-cookbook
```

```text
ok   recipe my-cookbook/repo-folder: /home/you/src/my-cookbook/recipes/repo-folder/recipe.toml
ok   recipe my-cookbook/repo-folder step check_launch: /home/you/src/my-cookbook/recipes/repo-folder/check.sh
ok   recipe my-cookbook/repo-folder step setup_folder: /home/you/src/my-cookbook/recipes/repo-folder/make-folder.sh
```

Every line should say `ok`. Barn also warns about a recipe or view with no `README.md` or `description`.

## Next

- [Install or share a cookbook](cookbooks.md): use recipes others wrote, or share your own.
