# Recipes

Use a recipe to reuse a set of handlers across tasks, or to share it. A recipe is a folder with a `recipe.toml`, and its inputs are the values each user sets for it, such as an account.

Barn applies the recipes your config lists to the tasks they match, with the inputs you set there.

## `[recipe."<name>"]`

Set a recipe's inputs in your config, one table per recipe, as strings:

```toml
[recipe."community/worktree"]
dir = "~/src/worktrees"

[recipe."community/auto-switch"]
to = "claude-code:personal"
```

## `recipe.toml`

It lives in `<recipes_dir>/<name>/`, or `<cookbooks_dir>/<cookbook>/recipes/<recipe>/` in a cookbook, with any scripts it runs. Its name takes lowercase letters, digits and `-`.

| Key | Meaning |
|---|---|
| `description` | One line, shown by `barn config` and `barn recipe show` |
| `match` | `TASK.md` keys the task must match. See [`match`](#match) |
| `includes` | Recipes to apply first, such as `["worktree"]`: a bare name is one next to this recipe, and `alice/worktree` is that cookbook's |
| `[inputs]` | One line per input: `name = { description = "…", default = "…" }`. See [Inputs](#inputs) |
| `[vars]` | One line per var its handlers take: `name = { description = "…" }`. See [`[vars]`](variables.md#vars) |
| `[harness]` | One table per harness, such as `[harness.claude-code]`, that takes only `args`, for the task's sessions on that harness |
| `[steps]` | Steps, written as in the config |
| `[events]` | Event handlers, written as in the config |

See [How Barn works](../../explanation.md#which-recipes-a-task-gets) for which recipes a task gets and how they combine.

### `match`

```toml
[match]
repo = "*"                      # any value that isn't empty
type = ["coding", "research"]   # one of these values
team = "web"                    # this value
```

A task must match every key, and a key its `TASK.md` lacks never matches.

### Inputs

- An input without a `default` is required: Barn refuses a command that uses the recipe until you set it.
- A recipe uses an input as `$BARN_INPUT_<NAME>`, in shell commands, prompts, messages, `args`, `account` and `switch_to`.
- Barn doesn't fill in a `$BARN_` name inside an input's value.
- An input belongs to its recipe, so setting one doesn't set it for the recipes it includes.
