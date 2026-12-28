# Configuration files

Barn reads four kinds of file, each time you run a command, so a change applies from the next one:

| File                         | Holds                                                     |
| ---------------------------- | --------------------------------------------------------- |
| [`config.toml`](#configtoml) | Your settings: accounts, steps, events, recipes and views |
| [`recipe.toml`](#recipetoml) | One [recipe](../../concepts/recipes.md)                   |
| [`view.toml`](#viewtoml)     | One [view](../../concepts/views.md)                       |
| [`TASK.md`](#taskmd)         | One [task](../../concepts/tasks.md)                       |

Barn finds each one in [its own folder](../files.md). It [checks a file](../errors.md#format) before a command changes anything, and `barn doctor` checks them all.

## `config.toml`

`barn config` prints the config Barn uses, with its defaults:

```toml
tasks_dir = "~/barn-tasks"
default_account = "claude-code:work"
recipes = ["barn-cookbook/worktree"]

[accounts.claude-code]          # name = that account's config folder
work = "~/.claude"
personal = "~/.claude-personal"

[accounts.codex]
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

### Top-level keys

<!-- generated:config-keys -->

| Key               | Type          | Meaning                                                                                                                      |
| ----------------- | ------------- | ---------------------------------------------------------------------------------------------------------------------------- |
| `tasks_dir`       | path          | Your tasks folder, with one folder per task. Default: `"~/barn-tasks"`                                                       |
| `state_dir`       | path          | Where Barn keeps the event log and `watch.json`. `$XDG_STATE_HOME/barn` by default, else `~/.local/state/barn`               |
| `cache_dir`       | path          | Where Barn keeps the account caches and each harness's cache folder. `$XDG_CACHE_HOME/barn` by default, else `~/.cache/barn` |
| `default_account` | account       | The account `barn start` uses without `--account`, as `harness:account`                                                      |
| `recipes`         | list of names | The default recipes, in order. Default: `[]`                                                                                 |
| `recipes_dir`     | path          | Your recipes folder, with one folder per recipe. `recipes/` next to the config by default                                    |
| `cookbooks_dir`   | path          | Your cookbooks folder, with one folder per cookbook. `cookbooks/` next to the config by default                              |
| `default_view`    | name          | The view `barn status` shows, such as `"focus"` or `"alice/plan"`. Barn's own board when left out                            |
| `views_dir`       | path          | Your views folder, with one folder per view. `views/` next to the config by default                                          |

<!-- /generated:config-keys -->

### `[accounts.<harness>]`

Each line names an [account](../../concepts/accounts.md) and the folder it signs in with, such as `work = "~/.claude"`. The folder is the harness's own:

<!-- generated:accounts -->

| Harness       | The folder is           |
| ------------- | ----------------------- |
| `claude-code` | Its `CLAUDE_CONFIG_DIR` |
| `codex`       | Its `CODEX_HOME`        |
| `grok`        | Its `GROK_HOME`         |

<!-- /generated:accounts -->

### `[harness.<harness>]`

<!-- generated:harness-keys -->

| Key              | Type                 | Meaning                                                                                           |
| ---------------- | -------------------- | ------------------------------------------------------------------------------------------------- |
| `usage`          | `"probe"` or `"off"` | `"probe"` reads the account's usage and limits, and `"off"` doesn't. Default: `"probe"`           |
| `usage_interval` | duration             | How long a usage read is reused: `5m` or more, since each read runs the harness. Default: `"15m"` |
| `args`           | list of strings      | The harness's command-line arguments for every session Barn launches on it. Default: `[]`         |

<!-- /generated:harness-keys -->

### `[steps]`

Each key is a [step](../../concepts/steps.md#all-steps), set to a [handler](#handlers), or to `false` for Barn's default.

### `[events]`

Each key is an [event kind](../events.md#kinds), or `"*"` for every kind, set to a [handler](#handlers) or a list of them.

### `[recipe."<name>"]` and `[view."<name>"]`

Each table holds the [inputs](../../concepts/recipes.md#inputs) of one recipe or view, such as `[recipe."barn-cookbook/worktree"]`.

### `[watch]`

<!-- generated:watch-keys -->

| Key        | Type              | Meaning                                                                                               |
| ---------- | ----------------- | ----------------------------------------------------------------------------------------------------- |
| `interval` | duration          | How often `barn watch` polls. Default: `"60s"`                                                        |
| `auto`     | `true` or `false` | Whether Barn starts `barn watch` in the background while a task in progress needs it. Default: `true` |

<!-- /generated:watch-keys -->

### Handlers

A [handler](../../concepts/handlers.md) is a table in one of three forms: a shell command, a message or `switch_to`.

<!-- generated:handler-keys -->

| Key         | Handler       | Meaning                                                                                                                                                                                 |
| ----------- | ------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `shell`     | Shell command | The command, run by `/bin/sh -c` in the task's folder, with the event as JSON on stdin. Its values are environment variables, such as `"$BARN_TASK"`: keep the double quotes            |
| `skill`     | Message       | A skill or slash command to start with, such as `"/work-on-task"`                                                                                                                       |
| `text`      | Message       | Literal text, with values such as `$BARN_TASK` filled in                                                                                                                                |
| `file`      | Message       | A file whose contents are sent, with values such as `$BARN_TASK` filled in. A relative path starts from the config's folder                                                             |
| `session`   | Message       | `"new"` starts a session in the task's folder. `"task"` sends the message to the task's current session. Only on `write_task` and events                                                |
| `account`   | Message       | The account a new session runs on, as `harness:account`. The task's account by default, or `default_account` when there's no task. Only on `write_task` and events                      |
| `args`      | Message       | Command-line arguments for the harness, one string each, such as `["--model", "opus"]`. `$NAME` and `${NAME}` are filled in at launch, without a shell. Only on `write_task` and events |
| `switch_to` | `switch_to`   | Moves every task on the limited account to another account                                                                                                                              |

<!-- /generated:handler-keys -->

## `recipe.toml`

The file lives in the recipe's [folder](../files.md#your-recipes-folder). Its `[steps]`, `[events]` and handlers are written as in `config.toml`.

<!-- generated:recipe-keys -->

| Key           | Type          | Meaning                                                                             |
| ------------- | ------------- | ----------------------------------------------------------------------------------- |
| `description` | string        | One line, shown by `barn config` and `barn recipe show`                             |
| `match`       | table         | `TASK.md` keys that must all match for the recipe to apply to a task                |
| `includes`    | list of names | Recipes applied before this one, in order. A bare name is a recipe next to this one |
| `inputs`      | table         | Values each user gives the recipe, used as `$BARN_INPUT_<NAME>`                     |
| `harness`     | table         | Arguments for each harness's sessions, as args in a table per harness               |
| `steps`       | table         | Handlers that replace the steps' defaults, or `false` for Barn's own default        |
| `events`      | table         | Handlers by event kind, such as `"task.finished"`, and `"*"` for every kind         |

<!-- /generated:recipe-keys -->

Each input is `name = { description = "…", default = "…" }`, and one without a `default` is required.

## `view.toml`

The file lives in the view's [folder](../files.md#your-views-folder).

| Key           | Type     | Meaning                                                                                                |
| ------------- | -------- | ------------------------------------------------------------------------------------------------------ |
| `description` | string   | A short summary of what the view shows                                                                 |
| `shell`       | string   | The command that prints the dashboard, run by `/bin/sh` in the view's folder. Required                 |
| `interval`    | duration | How often `barn status --live` checks for changes. Default: `"30s"`                                    |
| `inputs`      | table    | The view's [inputs](../../concepts/views.md#inputs), declared as a [recipe](#recipetoml) declares them |

## `TASK.md`

`TASK.md` is Markdown with an optional YAML header. Barn reads one key from the header:

| Key        | Type | Meaning                                                        |
| ---------- | ---- | -------------------------------------------------------------- |
| `work_dir` | path | The folder sessions start in, unless `--work-dir` overrides it |

Every other key is yours, and a recipe can [match](../../concepts/recipes.md#match) it.

## Formats

### Paths

Barn fills in a `$VAR` or `${VAR}` in a path from your environment, and leaves it as written when it isn't set.

### Durations

| Form                                           | Examples                   |
| ---------------------------------------------- | -------------------------- |
| One unit: `d`, `h`, `m` or `s`                 | `20s`, `30m`, `1.5h`, `3d` |
| Several units, largest first, in whole numbers | `2h40m50s`, `1d6h`         |
| A bare number, which is seconds                | `90`                       |

### Editor schemas

An editor whose TOML support reads `#:schema` lines, such as Even Better TOML in VS Code, checks your config as you type. `barn init` writes this as your config's first line:

```toml
#:schema https://github.com/Aydin-ab/barn/releases/latest/download/config.schema.json
```

Start a `recipe.toml` with this line for the same checks:

```toml
#:schema https://github.com/Aydin-ab/barn/releases/latest/download/recipe.schema.json
```

## Next

- [Events](../events.md): every event kind a handler can react to.
