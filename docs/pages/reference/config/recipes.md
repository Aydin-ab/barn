# Recipes

The inputs you set for a recipe in your config, and the recipe's own `recipe.toml`.

## `[recipe."<name>"]`

One table per recipe, setting its inputs as strings:

```toml
[recipe.repo-folder]
root = "~/src"

[recipe."alice/auto-switch"]
to = "claude-code:personal"
```

A cookbook recipe's name has a `/`, so quote it. A key the recipe doesn't declare under its `[inputs]` is `E005` when that recipe loads.

## `recipe.toml`

A recipe is a folder `<recipes_dir>/<name>/`, its name lowercase letters, digits and `-`, holding a `recipe.toml` and any scripts. A cookbook recipe is `<cookbooks_dir>/<cookbook>/<recipe>/`. `recipe.toml` has seven keys, all optional:

| Key | Meaning |
|---|---|
| `description` | One line, shown by `barn config` and `barn recipe show` |
| `when` | A table of `TASK.md` keys, all of which must match: `"*"` means present and not empty, a string means equal, a list of strings means equal to any. A missing key never matches |
| `includes` | Recipe names applied before this one, such as `["worktree"]`. A bare name resolves in this recipe's own place, a prefixed one in that cookbook |
| `[inputs]` | `name = { description = "…", default = "…" }`, the name lowercase letters, digits and `_`. `description` is required. An input without a default is required |
| `[harness.<h>]` | `args` only, a list of strings, for the task's own sessions on that harness while the recipe is in effect, after the config's. A recipe can't know the task's harness, so its args are keyed by harness. Any other key is `E005` |
| `[steps]` | The config's handler and message forms, plus `false` and, on a step that acts, a list |
| `[events]` | A handler, or a list of them, per kind, as in the config |

[How Barn works](../../explanation.md#which-recipes-a-task-gets) covers which recipes a task gets and how they combine.

### Inputs

- An input's value is fixed text, a string. A name such as `$BARN_TASK` in it isn't filled in.
- A value starting with `~/` means the home folder.
- A recipe's shell commands, prompts, messages, `args`, `account` and `switch_to` use an input as `$BARN_INPUT_<NAME>`. Using one the recipe doesn't declare is `E005` when the recipe loads.
- A required input with no value in a recipe in effect is `E005`.
- An input belongs to its recipe. Setting one for a recipe doesn't set it for the recipes it includes.
