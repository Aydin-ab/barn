<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# Recipe and cookbook commands

A [recipe](../../concepts/recipes.md) is a folder with a `recipe.toml`. A [cookbook](../../cookbooks.md) is a git repository of recipes and views.

## `barn recipe show`

Shows what a recipe would run.

```text
barn recipe show <name>
```

It runs nothing. The name can be a cookbook's recipe, such as `alice/daily`.

It prints the recipe's description, folder, `match`, includes, inputs, args, steps and events. Each input is marked `yours`, `default` or `missing` to show where its value comes from. Includes show as a tree in the order they apply.

## `barn cookbook add`

Installs a cookbook.

```text
barn cookbook add <repo> [<name>]
```

It clones the repo with your `git` into your [cookbooks folder](../files.md#cookbooks-folder). The cookbook is named `<name>`, or after the repo. It prints the cookbook's recipes and views, and warns when the cookbook has neither a `recipes/` nor a `views/` folder.

Nothing in it runs until you turn its recipes and views on.

## `barn cookbook update`

Updates cookbooks.

```text
barn cookbook update [<name>...]
```

It pulls every cookbook, or only the ones you name. It prints one line for each:

- `updated`, with the recipes and views that changed.
- `up to date` when there was nothing new.
- `skipped` for a cookbook you [linked in](../../cookbooks.md#write-a-cookbook), or that isn't a git repo.
- git's reason when git can't update it. The others still update.

## `barn cookbook remove`

Deletes a cookbook.

```text
barn cookbook remove <name> [-f]
```

It refuses while one of the cookbook's recipes is in use or `default_view` names one of its views. `-f` removes it anyway. A recipe is in use when your config lists it, another recipe includes it, or a task *to do* or *in progress* picked it with `--recipe`.

It deletes the cookbook's folder with any edits you made in it. Barn deletes only the link for a cookbook you linked in.

| Option          | Description                                |
| --------------- | ------------------------------------------ |
| `-f`, `--force` | Delete it even when its recipes are in use |

## Next

- [Setup commands](setup.md): write a starter config, check your setup and add tab completion.
