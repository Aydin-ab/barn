# Files and folders

Look here to find, back up or move Barn's files. Barn keeps everything in plain files and folders that you can read, with no database.

Each folder has a default path, which a [config key](config/index.md#top-level-keys) can change.

## What goes where

Everything you write for Barn sits in your config's folder. Your tasks sit in your home folder:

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

When set, `XDG_CONFIG_HOME`, `XDG_STATE_HOME` and `XDG_CACHE_HOME` replace `~/.config`, `~/.local/state` and `~/.cache` in the paths below.

## Your config

It's `~/.config/barn/config.toml`, unless you name another file with `--config` or `BARN_CONFIG`. `barn init` writes it with two schemas:

| File | Holds |
|---|---|
| `config.toml` | Every [setting](config/index.md) |
| `config.schema.json` | The [JSON Schema](config/index.md#schemas) of `config.toml` |
| `recipe.schema.json` | The JSON Schema of `recipe.toml` |

With no file at the default path, Barn uses the defaults. A file you name with `--config` or `BARN_CONFIG` must exist.

## Your recipes folder

It's `recipes/` next to your config, unless you set `recipes_dir`. It holds one folder per recipe, named with lowercase letters, digits and `-`:

| Path | Holds |
|---|---|
| `<name>/recipe.toml` | The [recipe](config/recipes.md#recipetoml) |
| `<name>/` | Any scripts and prompt files it needs |

## Your cookbooks folder

It's `cookbooks/` next to your config, unless you set `cookbooks_dir`. It holds one folder per cookbook, named with lowercase letters, digits and `-`:

| Path | Holds |
|---|---|
| `<cookbook>/recipes/<recipe>/recipe.toml` | The recipe named `<cookbook>/<recipe>`, such as `alice/daily` |

Barn reads the folders in a cookbook's `recipes/` and ignores the rest, such as its `README.md`.

## Your tasks folder

It's `~/barn-tasks/`, unless you set `tasks_dir`. It holds one folder per task, named after the task. Barn keeps each task's status in its `.barn.json`, and a folder without one is *to do*.

Barn leaves alone any folder there that holds other files but no `TASK.md` or `.barn.json`.

## A task folder

Each task's folder holds:

| Path | Holds |
|---|---|
| `TASK.md` | The task, as [Markdown with a YAML header](#taskmd) |
| `.barn.json` | Barn's own record of the task, such as its status, account and sessions |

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
| `repo`, `branch`, `branches`, `worktree` | For recipes to read and match |

`barn new` writes `type`, `created`, `priority` and `source`. You can add any other key, and a recipe can [match](../recipes.md#choose-which-tasks-get-it) it.

## The state folder

It's `~/.local/state/barn/`, unless you set `state_dir`. Barn keeps its own records here:

| File | Holds |
|---|---|
| `events.jsonl` | The event log, [one JSON event per line](events.md) |
| `watch.json` | When `barn watch` last polled each account, and the events it already raised |
| `watch.lock` | The lock of the `barn watch` that runs, with its process id and its log |
| `watch.log` | The output of the watcher Barn started, reset for each new one |

## The cache folder

It's `~/.cache/barn/`, unless you set `cache_dir`. Barn keeps its working files here:

| Path | Holds |
|---|---|
| `accounts/<harness>-<account>.json` | The account's last usage read |
| `harness/<harness>/` | The harness's working files, such as the prompt and logs of a Codex or Grok Build launch |
