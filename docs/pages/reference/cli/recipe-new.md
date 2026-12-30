<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn recipe new`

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
