# Recipes

The inputs you set for a recipe in your config, and the recipe's own `recipe.toml`.

## `[recipe."<name>"]`

Set a recipe's inputs in your config, one table per recipe, as strings:

```toml
[recipe."community/worktree"]
dir = "~/src/worktrees"

[recipe."community/auto-switch"]
to = "claude-code:personal"
```

## `recipe.toml`

A recipe is a folder with a `recipe.toml` and any scripts: `<recipes_dir>/<name>/`, or `<cookbooks_dir>/<cookbook>/recipes/<recipe>/` in a cookbook. Its name takes lowercase letters, digits and `-`.

| Key | Meaning |
|---|---|
| `description` | One line, shown by `barn config` and `barn recipe show` |
| `when` | `TASK.md` keys the task must match, as [`when`](#when) says |
| `includes` | Recipes to apply first, such as `["worktree"]`: a bare name is one next to this recipe, and `alice/worktree` is that cookbook's |
| `[inputs]` | One line per input: `name = { description = "…", default = "…" }`, as [Inputs](#inputs) says |
| `[vars]` | One line per var its handlers take: `name = { description = "…" }`, as [`[vars]`](values.md#vars) says |
| `[harness.<h>]` | Only `args`: arguments for the task's sessions on that harness, after your config's |
| `[steps]` | Steps, written as in the config |
| `[events]` | Event handlers, written as in the config |

[How Barn works](../../explanation.md#which-recipes-a-task-gets) covers which recipes a task gets and how they combine.

### `when`

- The task must match every key.
- `"*"` matches any value that isn't empty, a string matches that value, and a list matches any of its values.
- A missing key never matches.

### Inputs

- A name takes lowercase letters, digits and `_`, and `description` is required.
- An input without a `default` is required: Barn refuses a command when a recipe that applies to it has one with no value.
- A recipe uses an input as `$BARN_INPUT_<NAME>`, in shell commands, prompts, messages, `args`, `account` and `switch_to`.
- An input's value is fixed text, so a name such as `$BARN_TASK` in it isn't filled in.
- An input belongs to its recipe, so setting one doesn't set it for the recipes it includes.
