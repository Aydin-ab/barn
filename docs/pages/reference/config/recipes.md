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

| Key           | Meaning                                                                                                                                          |
| ------------- | ------------------------------------------------------------------------------------------------------------------------------------------------ |
| `description` | A short summary of what the recipe does                                                                                                          |
| `match`       | `TASK.md` keys the task must [match](#match)                                                                                                     |
| `includes`    | Recipes to apply first. A bare name such as `worktree` means a recipe next to this one, and `alice/worktree` means one from the `alice` cookbook |
| `[inputs]`    | One line per input: `name = { description = "…", default = "…" }`. See [Inputs](#inputs)                                                         |
| `[harness]`   | A table per harness that takes only `args`, such as `[harness.claude-code]`                                                                      |
| `[steps]`     | Steps, written as in the config                                                                                                                  |
| `[events]`    | Event handlers, written as in the config                                                                                                         |

### `match`

```toml
[match]
repo = "*"                      # any value that isn't empty
type = ["coding", "research"]   # one of these values
team = "web"                    # this value
```

A task must match every key, and a key its `TASK.md` lacks never matches.

### Inputs

A recipe declares its inputs under `[inputs]` and uses each one as the [variable](variables.md) `$BARN_INPUT_<NAME>`:

```toml
[inputs]
to = { description = "the account to move tasks to at a limit" }
window = { description = "the tmux window name", default = "barn" }

[steps]
on_limit = { switch_to = "$BARN_INPUT_TO" }
open_session = { shell = 'tmux new-window -n "$BARN_INPUT_WINDOW" "$BARN_ATTACH"' }
```

`to` has no `default`, so it's required. Barn refuses any command that uses the recipe until you [set it in your config](#recipename).

!!! note

    An input belongs to its recipe, so setting one doesn't set it for the recipes it includes. Barn also leaves a `$BARN_` name inside an input's value as written.

## Which recipes a task gets

The `recipes` list in your config holds the defaults. A default with a [`match`](#match) applies only to the tasks it matches, and one without applies to every task.

A `match` doesn't apply to `write_task`, because `barn new` has no `TASK.md` to match yet.

`--recipe` picks a recipe for one task even if it doesn't match, and `--no-recipe` drops one.

A pick on `barn new` or `barn start` lasts until the task is done. A pick on any other command, such as [`barn switch`](../cli/sessions.md#barn-switch), holds for that command only.

`barn show` lists the recipes a task gets and [why it gets each one](../cli/tasks.md#barn-show).

## How layers combine

A task's layers come in this order: your config, then the defaults that apply in their list order, then the recipes you picked.

| Kind                                                                                                                 | What happens                                                                                                          |
| -------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------- |
| A step that answers: `write_task`, `choose_account`, `setup_folder`, `start_message`, `continue_message`, `on_limit` | The last layer that sets it wins. An empty answer falls back to the layer before it, and so on down to Barn's default |
| A step that acts: `check_launch`, `open_session`, `check_finish`                                                     | Every layer's handlers run in order                                                                                   |
| An event                                                                                                             | Every layer's handlers run                                                                                            |

Setting a step to `false` drops every earlier layer's handlers and brings back Barn's default. The default for `open_session` opens the session in this terminal.

## How includes apply

A recipe's [includes](#recipetoml) apply before it, and theirs before them, so a recipe can override anything it includes. Each recipe applies once, at its first place in that order.

An included recipe keeps its own `match`, so `barn-cookbook/worktree` still skips a task with no repo when another recipe includes it.

Picking a recipe bypasses only that recipe's own `match`. A recipe brings its includes only when it applies.
