# Configuration

Barn's settings live in one TOML file, [your config](../files.md#your-config), and every key is optional. Each part of it has its own page:

| Page | Covers |
|---|---|
| [Accounts and harnesses](accounts.md) | `[accounts.<harness>]`, `[harness.<harness>]` and args |
| [Steps and events](steps.md) | `[steps]` and `[events]` |
| [Handlers](handlers.md) | The ways to write a handler, prompt handlers and messages |
| [Values](values.md) | The `$BARN_` names that handlers get, and `[vars]` |
| [Recipes](recipes.md) | `[recipe."<name>"]` and `recipe.toml` |
| [Watch](watch.md) | `[watch]` |
| [What Barn checks](checks.md) | Errors when the config loads, and `barn doctor` |

## See and check your config

`barn config` prints the config Barn uses, defaults included, and `--edit` opens the file:

```sh
barn config
barn config --edit
```

Before a command changes anything, Barn refuses a mistake in the config with error `E005` and what to write. `barn doctor` checks it too, and [What Barn checks](checks.md) lists every check.

## Example

A config that uses most sections:

```toml
tasks_dir = "~/barn-tasks"
default_account = "claude-code:work"
recipes = ["community/worktree"]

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

[recipe."community/worktree"]
dir = "~/src/worktrees"

[watch]
every = "60s"
```

## Top-level keys

| Key | Default | Meaning |
|---|---|---|
| `tasks_dir` | `"~/barn-tasks"` | Your tasks folder, with one folder per task |
| `state_dir` | `$XDG_STATE_HOME/barn`, else `~/.local/state/barn` | [The state folder](../files.md#the-state-folder), with the event log and `barn watch`'s files |
| `cache_dir` | `$XDG_CACHE_HOME/barn`, else `~/.cache/barn` | [The cache folder](../files.md#the-cache-folder), with each account's last usage read |
| `default_account` | none, but `barn init` sets it | The account `barn start` uses without `--account`, written `harness:account`, and the one a [prompt handler](handlers.md#prompt-handlers) uses when it has no other |
| `recent_done` | `5` | How many *done* tasks the dashboard shows |
| `recipes` | `[]` | The recipes every task can get, in order, such as `["repo-folder"]`: each applies when it has no `when` or its `when` matches the task. A recipe you don't list applies only when you pick it |
| `recipes_dir` | `recipes/` next to the config | Your recipes folder, one folder per recipe |
| `cookbooks_dir` | `cookbooks/` next to the config | Your cookbooks folder, one folder per cookbook |

## Paths

A path that starts with `~/` starts in your home folder. A `$VAR` or `${VAR}` in a path is filled in from your environment, or stays as written when it isn't set.

## Durations

Every setting and flag that takes a length of time reads it the same way: `usage_every`, `[watch] every`, `barn watch --every`, and `barn events --since` and `--until`.

| Form | Examples |
|---|---|
| One unit, `d`, `h`, `m` or `s`, with a decimal if you like | `20s`, `30m`, `1.5h`, `3d` |
| Several units, largest first, each at most once, in whole numbers | `2h40m50s`, `1d6h` |
| Several units with the last one left out: it's the next smaller one | `3h40` is `3h40m`, `2h40m50` is `2h40m50s`, `1d6` is `1d6h` |
| A bare number, which is seconds | `90` |

A duration is more than 0, and a day is 24 hours. It holds only digits, a decimal point and units, so Barn refuses a space, `_`, a sign or an exponent, as in `"30 m"`, `"1_000"`, `"+5s"` or `"1e3"`. On the command line, a bad duration is a bad argument (exit 2).

## Schemas

`barn init` writes `config.schema.json` and `recipe.schema.json` next to your config, so an editor can check each file and complete its keys. A file points to its schema with a `#:schema` line at the top, which Barn reads as a comment:

```toml
#:schema ./config.schema.json
```

A new config from `barn init` starts with this line, and a recipe takes `#:schema ../../recipe.schema.json`. The schemas check keys and types only, so `barn doctor` still checks the rest.

## Fixed values

These can't be changed:

| Value | Setting |
|---|---|
| Step handler timeout | 600 s |
| Event handler timeout | 60 s |
| `--json` version | `api_version` 1 |
| Event and sidecar files | `schema_version` 1 |
