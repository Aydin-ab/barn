# Recipe and cookbook commands

Use these to check what a recipe would run and to manage cookbooks.

A [recipe](../config/recipes.md) is a folder with a `recipe.toml`, and a [cookbook](../../cookbooks.md) is a git repo of recipes.

## `barn recipe show`

Run it to see what a recipe would run before you use it.

```text
barn recipe show <name>
```

It runs nothing. The name can be a cookbook recipe, such as `alice/daily`.

For a `worktree` recipe of your own, it prints:

```text
Recipe    worktree
About     Start each task with a repo in its own git worktree of it
Folder    ~/.config/barn/recipes/worktree
Match     { repo = "*" }
Inputs    dir = "/home/you/worktrees" (default): the folder the worktrees go in
Steps     launch = { shell = "\"$BARN_RECIPE/check.sh\"" }
          setup = { shell = "\"$BARN_RECIPE/setup.sh\"" }
Events    "task.removed" = [{ shell = "\"$BARN_RECIPE/remove.sh\"" }]
```

Each input shows where its value comes from: `yours`, `default` or `missing`. Includes show as a tree, in the order they apply.

See [Recipes](../config/recipes.md) for each part.

## `barn recipe schema`

Run it to let your editor check a `recipe.toml` as you type.

```text
barn recipe schema
```

It prints the JSON Schema of `recipe.toml`, as `barn config --schema` does for the config.

## `barn cookbook add`

Run it to install a cookbook, such as `barn-cookbook`.

```text
barn cookbook add <repo> [<name>]
```

It clones the repo into your [cookbooks folder](../config/index.md#top-level-keys) with your `git`.

It prints the cookbook's recipes and views, and warns when it has neither a `recipes/` nor a `views/` folder. You install what they need, and turn them on yourself.

With `--json`, it prints `name`, `path`, `recipes` and `views`.

## `barn cookbook update`

Run it to get the latest recipes and views from your cookbooks.

```text
barn cookbook update [<name>...]
```

It runs `git pull --ff-only` in every cookbook, or in the ones named.

It prints a line for each. With `--json`, `cookbooks` lists each one's `name` and `status`:

| When | Line | With `--json` |
|---|---|---|
| It pulled new commits | `updated`, with the recipes and views that changed | `updated`, with `recipes` and `views` |
| There was nothing new | `up to date` | `unchanged` |
| You [linked it in](../../cookbooks.md#2-link-it-while-you-work-on-it) from your own repo, or it's not a git repo | `skipped` | `skipped`, with a `reason` |
| git can't update it | An error with git's reason. The others still update | `failed`, with an `error` |

## `barn cookbook rm`

Run it to delete a cookbook you no longer use.

```text
barn cookbook rm [-f] <name>
```

It refuses a cookbook while one of its recipes is in use, or while `default_view` names one of its views. `-f` removes it anyway.

A recipe is in use when your config lists it, another recipe includes it, or a task *to do* or *in progress* picked it with `--recipe`.

It deletes the folder with any edits you made in it. For a cookbook you linked in, it deletes only the link.

With `--json`, it prints `name` and `path`, plus `target` for a link.
