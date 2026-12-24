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

List it in your config and set its inputs:

```toml
recipes = ["alice/daily"]

[recipe."alice/auto-switch"]
to = "claude-code:personal"
```

Your next task gets it.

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

They apply first, in order, then the recipe itself, so it can override them.

A bare name means a recipe in the same cookbook, or your own recipes for one of yours. `alice/worktree` names that cookbook's. [How includes apply](explanation.md#how-includes-apply) has the rest.

## Write a cookbook

Make a git repo with a `recipes/` folder that holds one folder per recipe:

```text
barn-cookbook/            # cloned as <name>/, in your cookbooks folder
  README.md               # what each recipe does and needs, with install steps
  install.sh              # optional: the user reads it, then runs it
  recipes/                # one folder per recipe
    daily/                # recipe.toml with includes = [...]
    worktree/             # recipe.toml, setup.sh, check.sh (a launch-step check)
    work-on-task/         # recipe.toml, prompt.md (the prompt text, kept in a file)
    auto-switch/          # recipe.toml with [inputs]
```

Keep the repo with your other code, and link it into your cookbooks folder to use it while you work on it:

```sh
ln -s ~/src/my-cookbook ~/.config/barn/cookbooks/mine
```

Barn reads the folders in `recipes/` that hold a `recipe.toml`. The other files are for people. Then prepare it for other users:

1. Give a default only for a value that's right for everyone. Make account names, paths and profiles required [inputs](recipes.md#ask-each-user-for-a-value).
2. List everything a recipe needs in the README, with install steps: command-line tools, and anything the harness needs, such as plugins or MCP servers. `recipe.toml` has no `requires` key.
3. Check a dependency in the recipe's `launch` step, with a clear message on stderr. Barn then refuses the launch before anything changes:

    ```toml
    [steps]
    launch = { shell = '"$BARN_RECIPE/check.sh"' }
    ```

4. Put a prompt in a file such as `prompt.md`, so it doesn't rely on a skill only you have:

    ```toml
    [steps]
    prompt = { file = "$BARN_RECIPE/prompt.md" }
    ```

5. Refer to your scripts as `"$BARN_RECIPE/setup.sh"`, never by an absolute path.
6. If you add an `install.sh`, say what it does. Your users read it, then run it themselves.
7. For [editor checks](install.md#check-your-config-as-you-type), keep a copy of the schema at the top:

    ```sh
    barn recipe schema > recipe.schema.json
    ```

    Start each recipe with `#:schema ../../recipe.schema.json`, which works wherever the cookbook is cloned.

A complete small recipe:

```toml
# recipes/auto-switch/recipe.toml
description = "Move tasks to another account at a limit"

[inputs]
to = { description = "the account to move tasks to at a limit" }

[steps]
on_limit = { switch_to = "$BARN_INPUT_TO" }
```

## Check it before you share

Check each recipe as a new user would, with a scratch config that sets only its inputs:

```sh
barn recipe show <name>/daily --config scratch.toml
barn doctor --config scratch.toml
```

Every line should say `ok`.
