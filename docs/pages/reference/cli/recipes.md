# Recipe and cookbook commands

Use these to see what a recipe would run, and to install, update or remove cookbooks.

A [recipe](../config/recipes.md) is a folder with a `recipe.toml`, and a [cookbook](../../cookbooks.md) is a git repo of recipes.

## `barn recipe show`

Shows what a recipe would run.

```text
barn recipe show <name>
```

It runs nothing. The name may be a cookbook recipe, such as `alice/daily`. It prints:

- its description and folder, and its `match` (`every task` if none).
- its includes, as a tree in the order they apply.
- each input with its value and source: `yours`, `default` or `missing`.
- each var with its description.
- its harness `args` as written, one line per harness.
- every step and event handler, with `$BARN_RECIPE` and the inputs filled in where Barn fills them. Shell commands show as written.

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

It clones the repo into [`cookbooks_dir`](../config/index.md#top-level-keys) with your own `git`, which can ask for a password as usual. The name defaults to the repo's, without `.git`, and Barn refuses one that's taken.

It prints the cookbook's recipes and warns when it has no `recipes/` folder. It installs nothing the recipes need and turns none on. With `--json`, it prints `name`, `path` and `recipes`.

## `barn cookbook update`

Updates cookbooks.

```text
barn cookbook update [<name>...]
```

It runs `git pull --ff-only` in every cookbook, or in the ones named. It prints a line for each, and with `--json`, `cookbooks` lists each one's `name` and `status`:

| When | Line | With `--json` |
|---|---|---|
| It pulled new commits | `updated`, with the recipes that changed | `updated`, with `recipes` |
| There was nothing new | `up to date` | `unchanged` |
| It's a link, which is your own repo, or not a git repo | `skipped` | `skipped`, with a `reason` |
| git can't update it | An error with git's reason. The others still update | `failed`, with an `error` |

## `barn cookbook rm`

Deletes a cookbook.

```text
barn cookbook rm [-f] <name>
```

Without `-f`, it refuses a cookbook while something uses one of its recipes: your config's `recipes`, another recipe's `includes`, or a task *to do* or *in progress* that picked it with `--recipe`.

It deletes the folder with any edits in it, or only the link for a link. With `--json`, it prints `removed` and `path`, and `link` for a link.
