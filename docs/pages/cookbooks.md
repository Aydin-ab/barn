# Install or share a cookbook

Install a cookbook to use recipes someone else wrote, or write one to share your own. A cookbook is a git repo of recipes, and of [views](views.md) too.

Barn clones and updates cookbooks for you. Their recipes and views work like your own.

## Install a cookbook

Add it by its repo:

```sh
barn cookbook add <repo>
```

Barn clones it into [your cookbooks folder](reference/files.md#your-cookbooks-folder) and names it after the repo. Its recipes and views are then named `<cookbook>/<name>`, such as `alice/daily`.

To call it something else, give a name after the repo:

```sh
barn cookbook add <repo> alice
```

Read its README and install what it lists. Barn installs nothing for you. A harness's plugins go on every account a task may run on.

## Use barn-cookbook

[barn-cookbook](https://github.com/Aydin-ab/barn-cookbook) is Barn's official cookbook, with starter recipes such as:

- `tmux-window`: a tmux window for each session
- `auto-switch`: a switch to another account at a usage limit
- `worktree`: a git worktree for each task

[Install it](#install-a-cookbook):

```sh
barn cookbook add https://github.com/Aydin-ab/barn-cookbook
```

Its recipes are named `barn-cookbook/<recipe>`. Use them anywhere a recipe name goes, such as in your config:

```toml
recipes = ["barn-cookbook/tmux-window"]

[recipe."barn-cookbook/auto-switch"]
to = "claude-code:personal"
```

Or for one task:

```sh
barn start fix-login --recipe barn-cookbook/auto-switch
```

## Try someone's setup

Say your teammate Alice shares her setup as a cookbook. [Install it](#install-a-cookbook) as `alice`:

```sh
barn cookbook add <her repo> alice
```

### 1. See what a recipe would run

Print what a recipe would run, without running it:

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

Do the same for each recipe it includes:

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

### 2. Try it on one task

Pick the recipe for one task:

```sh
barn start fix-login --recipe alice/daily
```

If a recipe needs an input you haven't set, Barn refuses and says how to fix it:

```text
barn: E005 config: alice/auto-switch needs input "to" (the account to move tasks to at a limit): add  to = "…"  under [recipe."alice/auto-switch"] in your config (in ~/.config/barn/config.toml)
```

### 3. Keep it

List it in your config and set its inputs, so your next task gets it:

```toml
recipes = ["alice/daily"]

[recipe."alice/auto-switch"]
to = "claude-code:personal"
```

## Drop a cookbook's recipes

Drop a recipe for one task, with everything it includes:

```sh
barn start fix-login --no-recipe alice/daily
```

To stop using it, take it out of `recipes` in your config.

## Update your cookbooks

Pull the new recipes of every cookbook:

```sh
barn cookbook update
```

Or of the ones you name:

```sh
barn cookbook update barn-cookbook
```

Barn lists the recipes and views that changed. Their new versions run from your next command.

It skips a cookbook you [linked in](#2-link-it-while-you-work-on-it). Cookbooks never update on their own.

## Remove a cookbook

Remove a cookbook you no longer use:

```sh
barn cookbook rm alice
```

Barn refuses while your config, a recipe or a task still uses one of its recipes. It also refuses while your `default_view` is one of its views. Add `-f` to remove it anyway:

```sh
barn cookbook rm -f alice
```

Barn deletes the folder with any edits you made in it. For a cookbook you linked in, it removes only the link.

## Put several recipes under one name

Bundle recipes under one name with `includes` in a `recipe.toml`:

```toml
# daily/recipe.toml
description = "My daily setup"
includes = ["worktree", "auto-switch"]
```

They apply first, in order, and the recipe itself last. So it can override them. See [How includes apply](explanation/steps-and-recipes.md#how-includes-apply) for the details.

A bare name such as `worktree` means a recipe next to this one, in the same cookbook or in your recipes folder. A full name such as `alice/worktree` means that cookbook's recipe.

## Write a cookbook

### 1. Make the repo

Give each recipe a folder in `recipes/`, with its scripts and prompt files. Give each [view](views.md) a folder in `views/`. Barn reads only the folders there that hold a `recipe.toml` or a `view.toml`. Everything else is for people:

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

### 2. Link it while you work on it

Link the repo into your cookbooks folder, under its own name. Its recipes are then named `my-cookbook/<recipe>`:

```sh
ln -s ~/src/my-cookbook ~/.config/barn/cookbooks/my-cookbook
```

### 3. Write each recipe

Ask for what differs between users with a required [input](recipes.md#ask-each-user-for-a-value), such as an account, a path or a profile. Give a default only when it's right for everyone:

```toml
# recipes/auto-switch/recipe.toml
description = "Move tasks to another account at a limit"

[inputs]
to = { description = "the account to move tasks to at a limit" }

[steps]
on_limit = { switch_to = "$BARN_INPUT_TO" }
```

### 4. Check what it needs

Check each dependency in the `launch` step, and say what's missing on stderr. Barn then refuses the launch before anything changes:

```toml
[steps]
launch = { shell = '"$BARN_RECIPE/check.sh"' }
```

Refer to scripts as `"$BARN_RECIPE/<script>"`, never by a full path. They then work wherever the cookbook is cloned.

### 5. Keep prompts in files

A prompt file travels with the recipe, while a skill may exist only on your machine:

```toml
[steps]
prompt = { file = "$BARN_RECIPE/prompt.md" }
```

### 6. Write the README

For each recipe, say what it does and what it needs.

List the install steps for each command-line tool, plugin and MCP server a recipe uses.

For example:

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

    Ship one setup script that installs everything your recipes need. Users can then set up the whole cookbook with one command.

## Check it before you share

Check each recipe as a new user would, with a scratch config that sets only its inputs:

```sh
barn recipe show my-cookbook/daily --config scratch.toml
barn doctor --config scratch.toml
```

Every line should say `ok`.
