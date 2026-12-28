# Configuration

Barn's settings live in [one file](../files.md#your-config) at `~/.config/barn/config.toml`. They cover your accounts, what runs at each step of a task and which recipes your tasks get.

Barn reads the file each time you run a command, so a change applies from the next one.

| Page                                  | Covers                                                                          |
| ------------------------------------- | ------------------------------------------------------------------------------- |
| [Accounts and harnesses](accounts.md) | `[accounts.<harness>]`, `[harness.<harness>]` and harness arguments             |
| [Steps and events](steps.md)          | `[steps]` and `[events]`                                                        |
| [Handlers](handlers.md)               | Shell handlers, and the messages, agents and switch_to that Barn builds on them |
| [Variables](variables.md)             | The `$BARN_` variables that handlers get                                        |
| [Recipes](recipes.md)                 | `[recipe."<name>"]` and `recipe.toml`                                           |
| [Views](views.md)                     | `[view."<name>"]` and `view.toml`                                               |
| [Watch](watch.md)                     | `[watch]`                                                                       |
| [Tasks](tasks.md)                     | The keys of a task's `TASK.md`                                                  |

## See and check your config

`barn config` prints the config Barn uses with its defaults included, and `--edit` opens the file:

```sh
barn config
barn config --edit
```

Barn [checks your config](../errors.md#format) automatically and tells you what to fix before a command changes anything. You can also check it yourself with `barn doctor`.

## Example

```toml
tasks_dir = "~/barn-tasks"
default_account = "claude-code:work"
recipes = ["barn-cookbook/worktree"]

[accounts.claude-code]          # name = that account's config folder
work = "~/.claude"
personal = "~/.claude-personal"

[accounts.codex]                # name = its CODEX_HOME
work = "~/.codex"

[harness.claude-code]
usage_interval = "10m"

[steps]
on_limit = { switch_to = "claude-code:personal" }
start_message = { skill = "/work-on-task", text = "$BARN_TASK_PATH" }
open_session = { shell = 'tmux new-window "$BARN_ATTACH"' }

[events]
"task.finished" = { shell = 'echo "$BARN_TASK" >> ~/barn-done.log' }

[recipe."barn-cookbook/worktree"]
dir = "~/src/worktrees"

[watch]
interval = "60s"
```

## Top-level keys

| Key               | Default                                            | Meaning                                                                                                              |
| ----------------- | -------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| `tasks_dir`       | `"~/barn-tasks"`                                   | Your tasks folder, one folder per task                                                                               |
| `state_dir`       | `$XDG_STATE_HOME/barn`, else `~/.local/state/barn` | [State folder](../files.md#the-state-folder) for the event log and `barn watch`                                      |
| `cache_dir`       | `$XDG_CACHE_HOME/barn`, else `~/.cache/barn`       | [Cache folder](../files.md#the-cache-folder) for each account's last usage read                                      |
| `default_account` | none, but `barn init` sets it                      | The `harness:account` that `barn start` uses without `--account`                                                     |
| `recipes`         | `[]`                                               | Recipes to [apply to matching tasks](../../recipes.md#choose-which-tasks-get-it) in order, such as `["repo-folder"]` |
| `recipes_dir`     | `recipes/` next to the config                      | Your recipes folder, one folder per recipe                                                                           |
| `cookbooks_dir`   | `cookbooks/` next to the config                    | Your cookbooks folder, one folder per cookbook                                                                       |
| `default_view`    | none, so Barn's own dashboard                      | The [view](views.md) `barn` shows, such as `"focus"`                                                                 |
| `views_dir`       | `views/` next to the config                        | Your views folder, one folder per view                                                                               |

## Variable expansion in paths

Barn fills in a `$VAR` or `${VAR}` in a path from your environment and leaves it as written when it isn't set.

## Durations

These take a duration:

- `usage_interval` and `[watch] interval`, in your config
- `interval`, in a `view.toml`
- `--interval`, on `barn status` and `barn watch`

| Form                                           | Examples                   |
| ---------------------------------------------- | -------------------------- |
| One unit: `d`, `h`, `m` or `s`                 | `20s`, `30m`, `1.5h`, `3d` |
| Several units, largest first, in whole numbers | `2h40m50s`, `1d6h`         |
| A bare number, which is seconds                | `90`                       |

## Schemas

Your editor can check your config as you type if its TOML support reads `#:schema` lines, like Even Better TOML in VS Code.

`barn init` writes this as your config's first line. It names the JSON Schema of the newest Barn release:

```toml
#:schema https://github.com/Aydin-ab/barn/releases/latest/download/config.schema.json
```

Start a `recipe.toml` with this line for the same checks:

```toml
#:schema https://github.com/Aydin-ab/barn/releases/latest/download/recipe.schema.json
```

