# Recipe and cookbook commands


A [recipe](../config/recipes.md) is a folder with a `recipe.toml`. A [cookbook](../../cookbooks.md) is a git repository of recipes and views.

## `barn recipe show`

`barn recipe show` prints what a recipe would run without running anything.

```text
barn recipe show <name>
```

The name can be a cookbook recipe, such as `alice/daily`.

It prints this for a `worktree` recipe of your own:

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

Each input is marked `yours`, `default` or `missing` to show where its value comes from. Includes show as a tree in the order they apply.

See [Recipes](../config/recipes.md) for each part.

## `barn cookbook add`

Run `barn cookbook add` to use recipes and views someone else wrote. It installs their cookbook, such as `barn-cookbook`.

```text
barn cookbook add <repo> [<name>]
```

It clones the repo into your [cookbooks folder](../config/index.md#top-level-keys) with your `git`.

It prints the cookbook's recipes and views and warns you when the cookbook has neither a `recipes/` nor a `views/` folder. You still have to install what they need and turn them on yourself.

## `barn cookbook update`

`barn cookbook update` gets the latest recipes and views from your cookbooks.

```text
barn cookbook update [<name>...]
```

It updates every cookbook, or only the ones you name.

It prints one line per cookbook:

| When                                                                                               | Line                                                |
| -------------------------------------------------------------------------------------------------- | --------------------------------------------------- |
| It pulled new commits                                                                              | `updated`, with the recipes and views that changed  |
| There was nothing new                                                                              | `up to date`                                        |
| You [linked it in](../../cookbooks.md#write-a-cookbook) from your own repo, or it's not a git repo | `skipped`                                           |
| git can't update it                                                                                | An error with git's reason. The others still update |

## `barn cookbook remove`

Run `barn cookbook remove` to delete a cookbook you no longer use.

```text
barn cookbook remove [-f] <name>
```

It refuses to delete a cookbook while one of its recipes is in use or `default_view` names one of its views. You can delete it anyway with `-f`.

A recipe is in use when your config lists it, another recipe includes it, or a task *to do* or *in progress* picked it with `--recipe`.

Any edits you made in the cookbook's folder are deleted with it. Barn deletes only the link for a cookbook you linked in.
