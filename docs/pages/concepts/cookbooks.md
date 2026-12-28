# Cookbooks

A cookbook is a git repository of [recipes](recipes.md) and [views](views.md). [`barn cookbook add`](../reference/cli/recipes.md#barn-cookbook-add) clones one into your [cookbooks folder](../reference/files.md#your-cookbooks-folder), and its recipes and views then work like your own.

[barn-cookbook](https://github.com/Aydin-ab/barn-cookbook) is Barn's official cookbook.

## Names

A cookbook's recipes and views are named `<cookbook>/<name>`, such as `alice/daily`. The cookbook takes the name you give `barn cookbook add`, or else its repo's name.

## Layout

```text
my-cookbook/
  README.md            # what each recipe and view does and needs
  recipes/
    worktree/
      recipe.toml
      setup.sh         # a script the recipe runs
  views/
    focus/
      view.toml
      focus.sh
```

Barn reads only the folders in `recipes/` and `views/` that hold a `recipe.toml` or a `view.toml`, and ignores everything else.

## Nothing runs until you pick it

Installing a cookbook runs nothing, and it installs none of what the recipes need. A recipe runs once your config lists it or a task picks it with `--recipe`. A view shows once you name it.

## Updates and links

A cookbook never updates on its own. [`barn cookbook update`](../reference/cli/recipes.md#barn-cookbook-update) pulls it, and Barn uses the new versions from your next command.

A cookbook you link into the folder from your own repo stays as you leave it. Updates skip it, and `barn cookbook remove` deletes only the link.
