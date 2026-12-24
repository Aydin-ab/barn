# Share a cookbook

Use recipes someone else wrote, or share your own as a git repo.

## Use the community cookbook

The community cookbook, [barn-cookbook](https://github.com/Aydin-ab/barn-cookbook), has starter recipes: an agent that writes each new task's `TASK.md`, a git worktree per task, a tmux window per session, a switch at a usage limit, a summary when a task finishes and a fast track for small fixes.

Clone it into [your cookbooks folder](reference/files.md), where Barn looks for cookbooks:

```sh
git clone https://github.com/Aydin-ab/barn-cookbook ~/.config/barn/cookbooks/community
```

The folder's name is the cookbook's name, so its recipes are now named `community/<recipe>`. Barn never fetches or updates a cookbook after that. Use those names anywhere a recipe name goes, such as in your config:

```toml
recipes = ["community/tmux-window"]

[recipe."community/auto-switch"]
to = "claude-code:personal"
```

Or for one task:

```sh
barn start fix-login --recipe community/auto-switch
```

## Try someone's setup

Say a teammate, Alice, shares her setup as a cookbook.

### 1. Clone it

Use a name of lowercase letters, digits and `-`:

```sh
git clone <her repo> ~/.config/barn/cookbooks/alice
```

### 2. Install what it needs

Read its README and install what it lists. Barn installs nothing for you. A harness's plugins go on every account a task may run on.

### 3. See what a recipe would run

Print what a recipe would run, without running it:

```sh
barn recipe show alice/daily
```

```text
Recipe    alice/daily
About     Alice's daily setup
Folder    ~/.config/barn/cookbooks/alice/recipes/daily
When      always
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
When      always
Inputs    to (missing): the account to move tasks to at a limit
Steps     on_limit = { switch_to = "$BARN_INPUT_TO" }
```

### 4. Try it on one task

Pick the recipe for one task:

```sh
barn start fix-login --recipe alice/daily
```

If a recipe needs an input you haven't set, Barn refuses and says how to fix it:

```text
barn: E005 config: alice/auto-switch needs input "to" (the account to move tasks to at a limit): add  to = "…"  under [recipe."alice/auto-switch"] in your config (in ~/.config/barn/config.toml)
```

### 5. Keep it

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

## Put several recipes under one name

Bundle recipes under one name with `includes` in a `recipe.toml`:

```toml
# daily/recipe.toml
description = "My daily setup"
includes = ["worktree", "auto-switch"]
```

They apply first, in order, then the recipe itself, so it can override them. [How includes apply](explanation.md#how-includes-apply) has the details.

A bare name such as `worktree` means a recipe next to this one, in the same cookbook or in your recipes folder. A full name such as `alice/worktree` means that cookbook's recipe.

## Write a cookbook

A cookbook is a git repo of recipes, which others clone into their cookbooks folder.

### 1. Make the repo

Give each recipe a folder in `recipes/`. Barn reads only the folders there that hold a `recipe.toml`, and everything else is for people:

```text
my-cookbook/
  README.md
  recipes/
    auto-switch/
      recipe.toml
    worktree/
      recipe.toml
      setup.sh
```

### 2. Link it while you work on it

Link the repo into your cookbooks folder. Its recipes are then named `mine/<recipe>`:

```sh
ln -s ~/src/my-cookbook ~/.config/barn/cookbooks/mine
```

### 3. Write each recipe

Ask for what differs between users, such as an account, a path or a profile, with a required [input](recipes.md#ask-each-user-for-a-value). Give a default only when it's right for everyone:

```toml
# recipes/auto-switch/recipe.toml
description = "Move tasks to another account at a limit"

[inputs]
to = { description = "the account to move tasks to at a limit" }

[steps]
on_limit = { switch_to = "$BARN_INPUT_TO" }
```

!!! tip

    For [editor checks](install.md#check-your-config-as-you-type), save the schema at the top with `barn recipe schema > recipe.schema.json`, then start each recipe with `#:schema ../../recipe.schema.json`.

### 4. Check what it needs

Check each dependency in the `launch` step, and say what's missing on stderr. Barn then refuses the launch before anything changes:

```toml
[steps]
launch = { shell = '"$BARN_RECIPE/check.sh"' }
```

Refer to scripts as `"$BARN_RECIPE/<script>"`, never by a full path, so they work wherever the cookbook is cloned.

### 5. Keep prompts in files

A prompt file travels with the recipe, while a skill may exist only on your machine:

```toml
[steps]
prompt = { file = "$BARN_RECIPE/prompt.md" }
```

### 6. Write the README

For each recipe, say what it does and what it needs, with install steps for command-line tools, plugins or MCP servers, since `recipe.toml` has no `requires` key. If you ship an `install.sh`, say what it does: users read it, then run it themselves.

## Check it before you share

Check each recipe as a new user would, with a scratch config that sets only its inputs:

```sh
barn recipe show <name>/daily --config scratch.toml
barn doctor --config scratch.toml
```

Every line should say `ok`.
