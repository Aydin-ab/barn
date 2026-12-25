# Files and folders

Look here to find, back up or move Barn's files. Barn keeps everything in plain files and folders that you can read, with no database.

Each folder has a default path, which a config key or an XDG variable can change.

## What goes where

Everything you write for Barn sits in your config's folder, and your tasks in your home folder:

```text
~/.config/barn/
  config.toml           # your settings
  recipes/              # your own recipes, one folder each
    auto-switch/        # the recipe auto-switch
      recipe.toml
  scripts/              # scripts your config's handlers run. Barn doesn't read this folder
  cookbooks/            # other people's recipes, one folder per cookbook
    community/          # the cookbook community, a git clone
      README.md
      recipes/
        worktree/       # the recipe community/worktree
          recipe.toml
          setup.sh
~/barn-tasks/           # your tasks, one folder each
  fix-login/
    TASK.md
```

A script that only one recipe runs goes in that recipe's folder instead, so it travels with the recipe.

## Locations

| Location | Default path | With the XDG variable | What moves it |
|---|---|---|---|
| Your config | `~/.config/barn/config.toml` | `$XDG_CONFIG_HOME/barn/config.toml` | `--config`, else `BARN_CONFIG` |
| Your recipes folder | `~/.config/barn/recipes/`, next to your config | `$XDG_CONFIG_HOME/barn/recipes/` | The `recipes_dir` key, or moving your config |
| Your cookbooks folder | `~/.config/barn/cookbooks/`, next to your config | `$XDG_CONFIG_HOME/barn/cookbooks/` | The `cookbooks_dir` key, or moving your config |
| Your tasks folder | `~/barn-tasks/` | None | The `tasks_dir` key |
| The state folder | `~/.local/state/barn/` | `$XDG_STATE_HOME/barn/` | The `state_dir` key |
| The cache folder | `~/.cache/barn/` | `$XDG_CACHE_HOME/barn/` | The `cache_dir` key |

An XDG variable, when set, replaces the start of the default path. Anything in *What moves it* wins over both, and its keys go at the [top level](config/index.md#top-level-keys) of your config.

## Your config

`barn init` writes these:

| File | Holds |
|---|---|
| `config.toml` | Every [setting](config/index.md) |
| `config.schema.json` | The [JSON Schema](config/index.md#schemas) of `config.toml` |
| `recipe.schema.json` | The JSON Schema of `recipe.toml` |

With no file at the default path, Barn uses the defaults. A file you name with `--config` or `BARN_CONFIG` must exist.

## Your recipes folder

It holds one folder per recipe, named with lowercase letters, digits and `-`:

| Path | Holds |
|---|---|
| `<name>/recipe.toml` | The [recipe](config/recipes.md#recipetoml) |
| `<name>/` | Any scripts and prompt files it needs |

## Your cookbooks folder

It holds one folder per cookbook, named with lowercase letters, digits and `-`:

| Path | Holds |
|---|---|
| `<cookbook>/recipes/<recipe>/recipe.toml` | The recipe named `<cookbook>/<recipe>`, such as `alice/daily` |

Barn reads the folders in a cookbook's `recipes/` and ignores the rest, such as its `README.md`.

## Your tasks folder

It holds one folder per task, `<name>/`, whatever its status. Barn keeps the status in the task's `.barn.json`, and a folder without one is *to do*.

Barn leaves alone any folder there that holds other files but no `TASK.md` or `.barn.json`.

## A task folder

Each task's folder holds:

| Path | Holds |
|---|---|
| `TASK.md` | The task, as [Markdown with a YAML header](#taskmd) |
| `.barn.json` | Barn's record of the task: status, account, folder, sessions, times, and remembered `--recipe` and `--no-recipe` choices. `schema_version` 1 |

Anything else in the folder is yours, and Barn never reads it.

## `TASK.md`

Barn knows these keys in the YAML header:

| Key | Holds |
|---|---|
| `type` | Any text, such as `coding` |
| `created` | The day the task was made, `YYYY-MM-DD` |
| `priority` | `low`, `medium` (the default) or `high` |
| `source` | Where the task came from: text or a list |
| `due` | `YYYY-MM-DD` |
| `depends_on` | A list of task names that must be done first |
| `folder` | Where sessions start |
| `repo`, `branch`, `branches`, `worktree` | Kept as written, for recipes to match |

`barn new` writes `type`, `created`, `priority` and `source`. Any other key is yours, kept as written, and a recipe can [match](../recipes.md#choose-which-tasks-get-it) it.

## The state folder

Barn keeps its own records here:

| File | Holds |
|---|---|
| `events.jsonl` | The event log, [one JSON event per line](events.md) |
| `watch.json` | When `barn watch` last polled each account, and the events it already raised |
| `watch.lock` | The lock of the `barn watch` that runs, with its process id and its log |
| `watch.log` | The output of the `barn watch` that Barn started. Each new one starts it afresh |

## The cache folder

Barn keeps its working files here:

| Path | Holds |
|---|---|
| `accounts/<harness>-<account>.json` | The account's last usage read |
| `harness/<harness>/` | The harness's working files, such as the prompt and logs of a Codex or Grok Build launch |
