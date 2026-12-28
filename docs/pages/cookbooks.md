# Install or share a cookbook

A [cookbook](concepts/cookbooks.md) shares recipes and views as a git repository.

## Install a cookbook

Add a cookbook by its repo:

```sh
barn cookbook add <repo>
```

Its recipes and views are then named `<cookbook>/<name>`, such as `alice/daily`.

Give a name after the repo to call it something else:

```sh
barn cookbook add <repo> alice
```

Barn doesn't install a cookbook's dependencies, so follow its README to install them. Install a harness's plugins on every account a task may run on.

## Add the community cookbook

[barn-cookbook](https://github.com/Aydin-ab/barn-cookbook) is Barn's community cookbook, with recipes its users share. [Its catalog](https://aydin-ab.github.io/barn-cookbook/) describes each one, such as:

- [`tmux-window`](https://aydin-ab.github.io/barn-cookbook/recipes/tmux-window/): a tmux window for each session
- [`auto-switch`](https://aydin-ab.github.io/barn-cookbook/recipes/auto-switch/): a switch to another account at a usage limit
- [`worktree`](https://aydin-ab.github.io/barn-cookbook/recipes/worktree/): a git worktree for each task

Install the cookbook:

```sh
barn cookbook add https://github.com/Aydin-ab/barn-cookbook
```

Use its recipes anywhere a recipe name goes, such as in your config:

```toml
recipes = ["barn-cookbook/tmux-window"]

[recipe."barn-cookbook/auto-switch"]
to = "claude-code:personal"
```

Or for one task:

```sh
barn start fix-login --recipe barn-cookbook/auto-switch
```

## Try a cookbook recipe

[Install](#install-a-cookbook) your teammate Alice's cookbook as `alice`:

```sh
barn cookbook add <her repo> alice
```

1. Preview what a recipe runs:

    ```sh
    barn recipe show alice/daily
    ```

    ```text
    Recipe    alice/daily
    About     Alice's daily setup
    Folder    ~/.config/barn/cookbooks/alice/recipes/daily
    Match     every task
    Includes  alice/worktree
              alice/auto-switch
    ```

    Do the same for each recipe it [includes](#include-recipes):

    ```sh
    barn recipe show alice/auto-switch
    ```

    ```text
    Recipe    alice/auto-switch
    About     Move tasks to another account at a limit
    Folder    ~/.config/barn/cookbooks/alice/recipes/auto-switch
    Match     every task
    Inputs    to (missing): the account to move tasks to at a limit
    Steps     on_limit = { switch_to = "$BARN_INPUT_TO" }
    ```

2. Set the inputs it needs in your config:

    ```toml
    [recipe."alice/auto-switch"]
    to = "claude-code:personal"
    ```

3. Try it on one task:

    ```sh
    barn start fix-login --recipe alice/daily
    ```

4. List it in your config so every task gets it:

    ```toml
    recipes = ["alice/daily"]
    ```

## Drop a recipe

Drop a recipe and everything it includes for one task:

```sh
barn start fix-login --no-recipe alice/daily
```

Take it out of `recipes` in your config to stop using it.

## Update cookbooks

Update all your cookbooks at once:

```sh
barn cookbook update
```

Or only the ones you name:

```sh
barn cookbook update barn-cookbook
```

## Remove a cookbook

Remove a cookbook you no longer use:

```sh
barn cookbook remove alice
```

Barn refuses while one of its recipes or views [is in use](reference/cli/recipes.md#barn-cookbook-remove).

Add `-f` to remove it anyway:

```sh
barn cookbook remove -f alice
```

## Include recipes

Bundle recipes under one name with `includes` in a `recipe.toml`:

```toml
# daily/recipe.toml
description = "My daily setup"
includes = ["worktree", "auto-switch"]
```

The [includes](concepts/recipes.md#includes) apply first, so the recipe itself can override them.

## Write reusable recipes

- Use a required [input](concepts/recipes.md#inputs) for anything that differs between users, such as an account, a path or a profile. Give a default only when it's right for everyone:

    ```toml
    # recipes/auto-switch/recipe.toml
    description = "Move tasks to another account at a limit"

    [inputs]
    to = { description = "the account to move tasks to at a limit" }

    [steps]
    on_limit = { switch_to = "$BARN_INPUT_TO" }
    ```

- Check each dependency in the `check_launch` step and print what's missing on stderr. A non-zero exit refuses the launch before anything changes:

    ```toml
    [steps]
    check_launch = { shell = '"$BARN_RECIPE/check.sh"' }
    ```

- Point the `start_message` step at a prompt file rather than a skill. The file travels with the recipe while a skill may exist only on your machine:

    ```toml
    [steps]
    start_message = { file = "$BARN_RECIPE/prompt.md" }
    ```

## Write a cookbook

Put each recipe in its own folder in `recipes/` with its scripts and prompt files, and each [view](views.md) in its own folder in `views/`:

```text
my-cookbook/
  README.md            # what each recipe and view does and needs
  recipes/
    auto-switch/
      recipe.toml
    worktree/
      recipe.toml
      check.sh         # checks that git is installed
      setup.sh         # makes the task's worktree
    work-on-task/
      recipe.toml
      prompt.md        # the prompt each session starts with
  views/
    focus/
      view.toml
      focus.sh         # prints the dashboard
```

Link the repo into your cookbooks folder under its own name while you work on it:

```sh
ln -s ~/src/my-cookbook ~/.config/barn/cookbooks/my-cookbook
```

[Check each recipe as a new user would](recipes.md#validate-a-recipe) before you share it.

## Write the README

Say what each recipe does and what it needs, with the install steps for each command-line tool, plugin and MCP server it uses:

````markdown
# my-cookbook

Recipes for [Barn](https://github.com/Aydin-ab/barn). Install it:

```sh
barn cookbook add https://github.com/you/my-cookbook
```

## `work-on-task`

Starts each session with the steps in `prompt.md`: plan, build, then open a pull request.

**Needs**

- The GitHub CLI, signed in:

  ```sh
  brew install gh
  gh auth login
  ```

- Claude Code's `commit-commands` plugin, on every account a task may run on:

  ```sh
  claude plugin install commit-commands@claude-plugins-official
  ```

**Inputs** None.

## `worktree`

…
````

!!! tip

    Ship a setup script that installs everything your recipes need, so users set up the whole cookbook with one command.

## Next

- [Script Barn](scripting.md): drive Barn from a program, a scheduled job or another agent.
