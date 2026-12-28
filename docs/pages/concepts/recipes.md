# Recipes

A recipe is a set of [handlers](handlers.md) that you reuse across tasks and share with others. It's a folder with a `recipe.toml` and any scripts it runs. Its keys are in [Configuration files](../reference/config/index.md#recipetoml).

Barn applies the recipes your config lists to the tasks they match. A single task can also take one with `--recipe`.

## Inputs

An input is a value each user of a recipe sets, such as an account. The recipe declares it under `[inputs]` and uses it as the [variable](../reference/variables.md) `$BARN_INPUT_<NAME>`:

```toml
[inputs]
to = { description = "the account to move tasks to at a limit" }
window = { description = "the tmux window name", default = "barn" }

[steps]
on_limit = { switch_to = "$BARN_INPUT_TO" }
open_session = { shell = 'tmux new-window -n "$BARN_INPUT_WINDOW" "$BARN_ATTACH"' }
```

Each user sets the values in their config, in the recipe's own table:

```toml
[recipe."barn-cookbook/auto-switch"]
to = "claude-code:personal"
```

`to` has no `default`, so it's required. Barn refuses any command that uses the recipe until you set it.

!!! note

    An input belongs to its recipe, so setting one doesn't set it for the recipes it includes. Barn also leaves a `$BARN_` name inside an input's value as written.

## Match

`match` names the `TASK.md` keys a task must have for a default recipe to apply:

```toml
[match]
repo = "*"                      # any value that isn't empty
type = ["coding", "research"]   # one of these values
team = "web"                    # this value
```

A task must match every key, and a key its `TASK.md` lacks never matches.

## Which recipes a task gets

The `recipes` list in your config holds the defaults. A default with a `match` applies only to the tasks it matches, and one without applies to every task.

A `match` doesn't apply to `write_task`, because `barn new` has no `TASK.md` to match yet.

`--recipe` picks a recipe for one task even if it doesn't match, and `--no-recipe` drops one. A pick on `barn new` or `barn start` lasts until the task is done. A pick on any other command, such as `barn switch`, holds for that command only.

`barn show` lists the recipes a task gets and why it gets each one.

## How layers combine

A task's layers come in this order: your config, then the defaults that apply in their list order, then the recipes you picked.

| Kind                                                                                                                 | What happens                                                                                                          |
| -------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------- |
| A step that answers: `write_task`, `choose_account`, `setup_folder`, `start_message`, `continue_message`, `on_limit` | The last layer that sets it wins. An empty answer falls back to the layer before it, and so on down to Barn's default |
| A step that acts: `check_launch`, `open_session`, `check_finish`                                                     | Every layer's handlers run in order                                                                                   |
| An event                                                                                                             | Every layer's handlers run                                                                                            |

Setting a step to `false` drops every earlier layer's handlers and brings back Barn's default.

## How includes apply

A recipe's `includes` apply before it, and theirs before them, so a recipe can override anything it includes. Each recipe applies once, at its first place in that order.

A bare name such as `worktree` means a recipe next to this one, in the same cookbook or recipes folder. A full name such as `alice/worktree` means a recipe from that [cookbook](cookbooks.md).

An included recipe keeps its own `match`, so `barn-cookbook/worktree` still skips a task with no repo when another recipe includes it.

Picking a recipe skips only its own `match`. A recipe brings its includes only when it applies.

## Next

- [Cookbooks](cookbooks.md): git repositories that share recipes and views.
