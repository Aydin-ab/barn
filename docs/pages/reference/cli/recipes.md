# Recipe and cookbook commands

Use these to check what a recipe would run and to manage cookbooks.

A [recipe](../config/recipes.md) is a folder with a `recipe.toml`, and a [cookbook](../../cookbooks.md) is a git repo of recipes.

## `barn recipe show`

Shows what a recipe would run.

```text
barn recipe show <name>
```

It runs nothing. The name can be a cookbook recipe, such as `alice/daily`.

For the cookbook's `worktree` recipe, it prints:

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

Each input shows where its value comes from: `yours`, `default` or `missing`. Includes show as a tree in the order they apply. See [Recipes](../config/recipes.md) for each part.

## `barn recipe schema`

Prints the recipe schema.

```text
barn recipe schema
```

It prints the JSON Schema of `recipe.toml`, as `barn config --schema` does for the config.

## `barn cookbook add`

Installs a cookbook.

```text
barn cookbook add <repo> [<name>]
```

It clones the repo into [`cookbooks_dir`](../config/index.md#top-level-keys) with your `git`.

It prints the cookbook's recipes and views, and warns when it has neither a `recipes/` nor a `views/` folder. It installs nothing they need and turns none on. With `--json`, it prints `name`, `path`, `recipes` and `views`.

## `barn cookbook update`

Updates cookbooks.

```text
barn cookbook update [<name>...]
```

It runs `git pull --ff-only` in every cookbook, or in the ones named. It prints a line for each, and with `--json`, `cookbooks` lists each one's `name` and `status`:

| When | Line | With `--json` |
|---|---|---|
| It pulled new commits | `updated`, with the recipes and views that changed | `updated`, with `recipes` and `views` |
| There was nothing new | `up to date` | `unchanged` |
| It's a link to your own repo, or not a git repo | `skipped` | `skipped`, with a `reason` |
| git can't update it | An error with git's reason. The others still update | `failed`, with an `error` |

## `barn cookbook rm`

Deletes a cookbook.

```text
barn cookbook rm [-f] <name>
```

It refuses a cookbook while one of its recipes is in use, unless you add `-f`. A recipe is in use when your config lists it, another recipe includes it, or a task *to do* or *in progress* picked it with `--recipe`. It also refuses while `default_view` names one of its views.

It deletes the folder, edits included. For a link, it deletes only the link. With `--json`, it prints `removed` and `path`, plus `link` for a link.
