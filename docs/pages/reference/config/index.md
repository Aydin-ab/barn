# Configuration

Configure Barn to fit how you work: your accounts, what runs at each step of a task, and the recipes your tasks get. Barn's settings live in one file, [`~/.config/barn/config.toml`](../files.md#your-config).

Barn reads it each time you run a command, so a change applies from the next one.

Set `BARN_CONFIG` to use another path.

| Page | Covers |
|---|---|
| [Accounts and harnesses](accounts.md) | `[accounts.<harness>]`, `[harness.<harness>]` and harness arguments |
| [Steps and events](steps.md) | `[steps]` and `[events]` |
| [Handlers](handlers.md) | The ways to write a handler, prompt handlers and messages |
| [Variables](variables.md) | The `$BARN_` variables that handlers get, and `[vars]` |
| [Recipes](recipes.md) | `[recipe."<name>"]` and `recipe.toml` |
| [Watch](watch.md) | `[watch]` |
| [Tasks](tasks.md) | The keys of a task's `TASK.md` |

## See and check your config

`barn config` prints the config Barn uses, defaults included, and `--edit` opens the file:

```sh
barn config
barn config --edit
```

Barn [checks your config](../errors.md#how-errors-show) automatically and tells you what to fix before a command changes anything. You can also check it yourself with `barn doctor`.

## Example

A config that uses most sections:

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
usage_every = "10m"

[steps]
on_limit = { switch_to = "claude-code:personal" }
prompt = { skill = "/work-on-task", text = "$BARN_TASK_PATH" }
open = { shell = 'tmux new-window "$BARN_ATTACH"' }

[events]
"task.finished" = { shell = 'echo "$BARN_TASK" >> ~/barn-done.log' }

[recipe."barn-cookbook/worktree"]
dir = "~/src/worktrees"

[watch]
every = "60s"
```

## Top-level keys

| Key | Default | Meaning |
|---|---|---|
| `tasks_dir` | `"~/barn-tasks"` | Your tasks folder, one folder per task |
| `state_dir` | `$XDG_STATE_HOME/barn`, else `~/.local/state/barn` | [State folder](../files.md#the-state-folder) for the event log and `barn watch` |
| `cache_dir` | `$XDG_CACHE_HOME/barn`, else `~/.cache/barn` | [Cache folder](../files.md#the-cache-folder) for each account's last usage read |
| `default_account` | none, but `barn init` sets it | The `harness:account` that `barn start` uses without `--account` |
| `recent_done` | `5` | How many *done* tasks the dashboard shows |
| `recipes` | `[]` | Recipes that [apply to matching tasks](../../recipes.md#choose-which-tasks-get-it), in order, such as `["repo-folder"]` |
| `recipes_dir` | `recipes/` next to the config | Your recipes folder, one folder per recipe |
| `cookbooks_dir` | `cookbooks/` next to the config | Your cookbooks folder, one folder per cookbook |

## Variable expansion in paths

A `$VAR` or `${VAR}` in a path is filled in from your environment, or stays as written when it isn't set.

## Durations

These take a duration: `usage_every`, `[watch] every`, `barn watch --every`, and `barn events --since` and `--until`.

| Form | Examples |
|---|---|
| One unit, `d`, `h`, `m` or `s`, with a decimal if you like | `20s`, `30m`, `1.5h`, `3d` |
| Several units, largest first, in whole numbers | `2h40m50s`, `1d6h` |
| Several units with the last one left out: it's the next smaller one | `3h40` is `3h40m`, `2h40m50` is `2h40m50s`, `1d6` is `1d6h` |
| A bare number, which is seconds | `90` |

## Schemas

`barn init` also writes JSON Schemas for `config.toml` and `recipe.toml` next to your config, if you want your editor to check them as you type.

## Fixed timeouts

Barn sets fixed timeouts for [handlers](handlers.md):

- Step handlers: 600 seconds
- Event handlers: 60 seconds
