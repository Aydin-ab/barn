<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# Recipe and cookbook commands

A [recipe](../../concepts/recipes.md) is a folder with a `recipe.toml`. A [cookbook](../../cookbooks.md) is a git repository of recipes and views.

## `barn recipe list`

Lists every recipe with its description.

```text
barn recipe list [<cookbook>]
```

It prints each recipe in your [recipes folder](../files.md#recipes-folder), then each cookbook's, with its description. A cookbook's name narrows it to that cookbook's recipes. Your [default recipes](../../concepts/recipes.md#default-recipes) say `(default)`, and a recipe that can't load says why.

## `barn recipe show`

Shows what a recipe would run.

```text
barn recipe show <name>
```

It runs nothing. The name can be a cookbook's recipe, such as `alice/daily`.

It prints the recipe's description, folder, `match`, includes, inputs, args, steps and events. Each input is marked `yours`, `default` or `missing` to show where its value comes from. Includes show as a tree in the order they apply.

## `barn recipe new`

Creates a recipe.

```text
barn recipe new <name> [--dir DIR]
```

It makes the recipe's folder in your [recipes folder](../files.md#recipes-folder), or in `--dir`, with three files:

- `recipe.toml`, with a description to replace and a `check_launch` step that runs `check.sh`
- `check.sh`, which checks what the recipe needs before each launch
- `README.md`, with the sections a [shared recipe](../../cookbooks.md#write-the-readmes) has

The README names it `<cookbook>/<name>` in a cookbook's `recipes/` folder.

| Option      | Description                                     |
| ----------- | ----------------------------------------------- |
| `--dir DIR` | Make it in this folder, not your recipes folder |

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

## `barn cookbook check`

Checks a cookbook before you share it.

```text
barn cookbook check [<folder>] [<name>]
```

It checks each recipe and view in a cookbook folder, the current one by default, as a new user's Barn would load them. It installs nothing.

Each must load under a name Barn can use, its includes must resolve, and each handler's program must exist. An include can name a recipe in one of your installed cookbooks. Your own recipes, views and inputs don't count, so a required input left unset is fine.

The cookbook is named `<name>`, or after its folder. It prints a line for each check, as `barn doctor` does, and warns about a recipe or view with no `README.md` or description. It exits 1 when a check fails.
