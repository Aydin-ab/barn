# Cookbooks

A cookbook is a git repository of [recipes](recipes.md) and [views](views.md). `barn cookbook add` [clones](../reference/cli/recipes.md#barn-cookbook-add) one into your [cookbooks folder](../reference/files.md#cookbooks-folder), and its recipes and views then work like your own.

[barn-cookbook](https://aydin-ab.github.io/barn-cookbook/) is Barn's community cookbook, with recipes its users share.

## Names

A cookbook's recipes and views are named `<cookbook>/<name>`, such as `alice/daily`. The cookbook takes the name you give `barn cookbook add`, or else its repo's name.

## Layout

A cookbook keeps each recipe in its own folder under `recipes/`, and each view under `views/`. Barn reads only the folders there that hold a `recipe.toml` or a `view.toml`, and ignores everything else, such as the README.

[Write a cookbook](../cookbooks.md#write-a-cookbook) to share your own.

## Activation

Installing a cookbook runs nothing and installs nothing its recipes need. A recipe runs once your config lists it or a task picks it with `--recipe`. A view shows once you name it.

## Updates and links

A cookbook never updates on its own. `barn cookbook update` [pulls](../reference/cli/recipes.md#barn-cookbook-update) it, and Barn uses the new versions from your next command.

Updates skip a cookbook you link into the folder from your own repo, and `barn cookbook remove` deletes only the link.

## Next

- [Install or share a cookbook](../cookbooks.md): use recipes others wrote, or share your own.
