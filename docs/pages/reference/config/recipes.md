# Recipes

A recipe is a set of [handlers](handlers.md) that you can reuse across tasks and share with others. It lives in a folder with a `recipe.toml`.

Barn applies the recipes your config lists to the tasks they match. A recipe can also have inputs, which are values each user sets in their own config, such as an account.

## `[recipe."<name>"]`

Each recipe's inputs go in their own table in your config:

```toml
[recipe."barn-cookbook/worktree"]
dir = "~/src/worktrees"

[recipe."barn-cookbook/auto-switch"]
to = "claude-code:personal"
```

## `recipe.toml`

This file lives in the recipe's [folder](../files.md#your-recipes-folder) with any scripts the recipe runs.

| Key | Meaning |
|---|---|
| `description` | A short summary of what the recipe does |
| `match` | `TASK.md` keys the task must [match](#match) |
| `includes` | Recipes to apply first. A bare name such as `worktree` means a recipe next to this one, and `alice/worktree` means one from the `alice` cookbook |
| `[inputs]` | One line per input: `name = { description = "…", default = "…" }`. See [Inputs](#inputs) |
| `[vars]` | One line per [var](variables.md#vars) its handlers take: `name = { description = "…" }` |
| `[harness]` | A table per harness that takes only `args`, such as `[harness.claude-code]` |
| `[steps]` | Steps, written as in the config |
| `[events]` | Event handlers, written as in the config |

See [which recipes a task gets](../../explanation/steps-and-recipes.md#which-recipes-a-task-gets) and how they combine.

### `match`

```toml
[match]
repo = "*"                      # any value that isn't empty
type = ["coding", "research"]   # one of these values
team = "web"                    # this value
```

A task must match every key, and a key its `TASK.md` lacks never matches.

### Inputs

A recipe declares its inputs under `[inputs]` and uses each one as the [variable](variables.md#your-own-variables) `$BARN_INPUT_<NAME>`:

```toml
[inputs]
to = { description = "the account to move tasks to at a limit" }
window = { description = "the tmux window name", default = "barn" }

[steps]
on_limit = { switch_to = "$BARN_INPUT_TO" }
open = { shell = 'tmux new-window -n "$BARN_INPUT_WINDOW" "$BARN_ATTACH"' }
```

`to` has no `default`, so it's required. Barn refuses any command that uses the recipe until you [set it in your config](#recipename).

!!! note

    An input belongs to its recipe, so setting one doesn't set it for the recipes it includes. Barn also leaves a `$BARN_` name inside an input's value as written.
