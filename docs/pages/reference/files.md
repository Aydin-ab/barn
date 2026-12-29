# Files and folders

Barn has no database and keeps everything in plain files and folders that you can read, back up or move.

A [config key](config/index.md#top-level-keys) changes each folder's default path.

## Layout

Everything you write for Barn sits in your config's folder, and your tasks sit in your home folder:

```text
~/.config/barn/
  config.toml           # your settings
  recipes/              # your own recipes, one folder each
    auto-switch/        # the recipe auto-switch
      recipe.toml
  views/                # your own dashboards, one folder each
    focus/              # the view focus
      view.toml
      focus.sh
  scripts/              # scripts your config's handlers run. Barn doesn't read this folder
  cookbooks/            # other people's recipes, one folder per cookbook
    barn-cookbook/      # the cookbook barn-cookbook, a git clone
      README.md
      recipes/
        worktree/       # the recipe barn-cookbook/worktree
          recipe.toml
          setup.sh
~/barn-tasks/           # your tasks, one folder each
  fix-login/
    TASK.md
```

A script that only one recipe runs goes in that recipe's folder instead, so it travels with the recipe.

`XDG_CONFIG_HOME`, `XDG_STATE_HOME` and `XDG_CACHE_HOME` replace `~/.config`, `~/.local/state` and `~/.cache` in the paths below when they're set.

## Config file

Your config is `~/.config/barn/config.toml` unless you name another file with `--config` or `BARN_CONFIG`. It holds every [setting](config/index.md), and its first line names the [JSON Schema](config/index.md#editor-schemas) your editor checks it by.

Barn uses the defaults when there's no file at the default path, but a file you name must exist.

## Recipes folder

Your recipes sit in `recipes/` next to your config unless you set `recipes_dir`:

| Path                 | Holds                                    |
| -------------------- | ---------------------------------------- |
| `<name>/recipe.toml` | The [recipe](config/index.md#recipetoml) |
| `<name>/`            | Any scripts and prompt files it needs    |

## Views folder

Your views sit in `views/` next to your config unless you set `views_dir`:

| Path               | Holds                                |
| ------------------ | ------------------------------------ |
| `<name>/view.toml` | The [view](config/index.md#viewtoml) |
| `<name>/`          | The script it runs                   |

## Cookbooks folder

Your cookbooks sit in `cookbooks/` next to your config unless you set `cookbooks_dir`:

| Path                                      | Holds                                                         |
| ----------------------------------------- | ------------------------------------------------------------- |
| `<cookbook>/recipes/<recipe>/recipe.toml` | The recipe named `<cookbook>/<recipe>`, such as `alice/daily` |
| `<cookbook>/views/<view>/view.toml`       | The view named `<cookbook>/<view>`, such as `alice/standup`   |

Barn reads the folders in a cookbook's `recipes/` and `views/` and ignores everything else, such as its `README.md`.

## Tasks folder

Your tasks sit in `~/barn-tasks/` unless you set `tasks_dir`. Each task has its own folder named after it.

Barn leaves alone any folder there that holds other files but no `TASK.md` or `.barn.json`.

## Task folder

| Path         | Holds                                                                                                  |
| ------------ | ------------------------------------------------------------------------------------------------------ |
| `TASK.md`    | The task, as [Markdown with a YAML header](../concepts/tasks.md)                                       |
| `.barn.json` | Barn's own record of the task, such as its status, account and sessions. A task without one is *to do* |

Anything else in the folder is yours, and Barn never reads it.

Barn doesn't read a `TASK.md` or `.barn.json` over 1 MiB, and `barn doctor` reports it. Such a `TASK.md` reads as empty. Such a `.barn.json` leaves the task *to do*, and Barn won't change the task until the file is fixed or removed.

## State folder

Barn keeps its own records in `~/.local/state/barn/` unless you set `state_dir`:

| File           | Holds                                                                           |
| -------------- | ------------------------------------------------------------------------------- |
| `events.jsonl` | The event log, [one JSON event per line](events.md)                             |
| `intakes/`     | The `.barn.json` of each new task whose `TASK.md` is still being written        |
| `watch.json`   | The time `barn watch` last polled each account and the events it already raised |
| `watch.lock`   | The lock that the running `barn watch` holds, with its process id and its log   |
| `watch.log`    | The output of the watcher Barn started, reset for each new one                  |

## Cache folder

Barn keeps its working files in `~/.cache/barn/` unless you set `cache_dir`:

| Path                                | Holds                                                                                                                                                        |
| ----------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `accounts/<harness>-<account>.json` | The account's last usage read                                                                                                                                |
| `harness/<harness>/`                | The harness's working files, such as the prompt and logs of a Codex or Grok Build launch, and the mod that sends a prompt into a running Claude Code session |
