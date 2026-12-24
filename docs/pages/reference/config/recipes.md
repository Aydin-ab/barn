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

Quote a cookbook recipe's name, since it has a `/`. Barn refuses a key the recipe doesn't declare under `[inputs]`.

## `recipe.toml`

A recipe is a folder, `<recipes_dir>/<name>/`, with a `recipe.toml` and any scripts, named with lowercase letters, digits and `-`. A cookbook's recipe is `<cookbooks_dir>/<cookbook>/recipes/<recipe>/`. `recipe.toml` has eight keys, all optional:

| Key | Meaning |
|---|---|
| `description` | One line, shown by `barn config` and `barn recipe show` |
| `when` | `TASK.md` keys the task must all match. `"*"` matches any value that isn't empty, a string matches that value, and a list matches any of its values. A missing key never matches |
| `includes` | Recipes to apply before this one, such as `["worktree"]`. A bare name is a recipe next to this one, and a name such as `alice/worktree` is that cookbook's |
| `[inputs]` | One line per input: `name = { description = "…", default = "…" }`, with a name of lowercase letters, digits and `_`. `description` is required, and an input without a `default` must be set by each user |
| `[vars]` | One line per var its handlers take: `name = { description = "…" }`. Its handlers get only these, as [`[vars]`](values.md#vars) says |
| `[harness.<h>]` | Only `args`: arguments for the task's own sessions on that harness, after your config's. They're set per harness, since a recipe can't know which one a task runs on |
| `[steps]` | Steps, written as in the config |
| `[events]` | Event handlers, written as in the config |

[How Barn works](../../explanation.md#which-recipes-a-task-gets) covers which recipes a task gets and how they combine.

### Inputs

An input is how a recipe asks each user for a value:

- An input's value is fixed text, so a name such as `$BARN_TASK` in it isn't filled in.
- A value that starts with `~/` starts in your home folder.
- A recipe uses an input as `$BARN_INPUT_<NAME>`, in shell commands, prompts, messages, `args`, `account` and `switch_to`. Barn refuses one the recipe doesn't declare.
- Barn refuses a command when a recipe that applies to it has a required input with no value.
- An input belongs to its recipe, so setting one doesn't set it for the recipes it includes.
