# Recipes

Use a recipe to reuse a set of handlers across tasks, or to share it. A recipe is a folder with a `recipe.toml`. Its inputs are the values each user sets for it, such as an account.

Barn applies the recipes your config lists to the tasks they match, with the inputs you set there.

## `[recipe."<name>"]`

Set a recipe's inputs in your config, in one table per recipe:

```toml
[recipe."barn-cookbook/worktree"]
dir = "~/src/worktrees"

[recipe."barn-cookbook/auto-switch"]
to = "claude-code:personal"
```

## `recipe.toml`

It lives in the recipe's [folder](../files.md#your-recipes-folder), with any scripts it runs.

| Key | Meaning |
|---|---|
| `description` | One line, shown by `barn config` and `barn recipe show` |
| `match` | `TASK.md` keys the task must match. See [`match`](#match) |
| `includes` | Recipes to apply first. A bare name such as `worktree` is one next to this recipe, and `alice/worktree` is from that cookbook |
| `[inputs]` | One line per input: `name = { description = "…", default = "…" }`. See [Inputs](#inputs) |
| `[vars]` | One line per var its handlers take: `name = { description = "…" }`. See [`[vars]`](variables.md#vars) |
| `[harness]` | A table per harness that takes only `args`, such as `[harness.claude-code]` |
| `[steps]` | Steps, written as in the config |
| `[events]` | Event handlers, written as in the config |

See [How Barn works](../../explanation/steps-and-recipes.md#which-recipes-a-task-gets) for which recipes a task gets and how they combine.

### `match`

```toml
[match]
repo = "*"                      # any value that isn't empty
type = ["coding", "research"]   # one of these values
team = "web"                    # this value
```

A task must match every key, and a key its `TASK.md` lacks never matches.

### Inputs

A recipe declares its inputs under `[inputs]`, and uses each one as [`$BARN_INPUT_<NAME>`](variables.md#your-own-variables):

```toml
[inputs]
to = { description = "the account to move tasks to at a limit" }
window = { description = "the tmux window name", default = "barn" }
```

An input without a `default`, like `to`, is required. Until you [set it in your config](#recipename), Barn refuses any command that uses the recipe.

!!! note

    An input belongs to its recipe, so setting one doesn't set it for the recipes it includes. Barn also leaves a `$BARN_` name inside an input's value as written.
