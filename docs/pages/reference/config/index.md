# Configuration

Barn's settings are in one TOML file, [your config](../files.md#your-config), and every key is optional. `barn config` prints the effective values, `barn config --edit` opens the file, and `barn doctor` checks it.

A path starting with `~/` means your home folder, and a `$VAR` or `${VAR}` in a path is expanded. One that isn't set stays as written.

Each part of the config has its own page:

| Page | Covers |
|---|---|
| [Accounts and harnesses](accounts.md) | `[accounts.<harness>]`, `[harness.<harness>]` and args |
| [Steps and events](steps.md) | `[steps]` and `[events]` |
| [Handlers](handlers.md) | The handler forms, prompt handlers and messages |
| [Values](values.md) | The `$BARN_` names that handlers get |
| [Recipes](recipes.md) | `[recipe."<name>"]` and `recipe.toml` |
| [Watch](watch.md) | `[watch]` |
| [What Barn checks](checks.md) | Errors when the config loads, and `barn doctor` |

## Example

```toml
tasks_dir = "~/Tasks"
default_account = "claude-code:work"
recipes = ["repo-folder"]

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
open = [{ shell = '~/.config/barn/notify.sh "$BARN_TASK"' }, { shell = 'tmux new-window "$BARN_ATTACH"' }]

[events]
"task.finished" = { shell = '~/.config/barn/log-done.sh "$BARN_TASK"' }

[recipe.repo-folder]
root = "~/src"

[watch]
every = "60s"
```

## Schemas

Barn has a JSON Schema for `config.toml` and one for `recipe.toml`. An editor that reads them [checks each file as you type](../../install.md#check-your-config-as-you-type).

| Schema | Written by | Printed by |
|---|---|---|
| `config.schema.json` | `barn init`, next to the config | `barn config --schema` |
| `recipe.schema.json` | `barn init`, next to the config | `barn recipe schema` |

- An editor finds the schema from a `#:schema` line at the top of the file, with a path relative to that file. To Barn it's a comment. `barn init` starts a new config with `#:schema ./config.schema.json`.
- `barn init` replaces both files, so an edit to them is lost. `barn doctor` warns when one isn't the one your Barn writes.
- The schemas refuse the keys and types that Barn refuses. Only `barn doctor` finds an unknown `$BARN_` name, an account that isn't under `[accounts]`, an input the recipe doesn't declare or a flag in `args` that Barn sets itself.

## Top-level keys

| Key | Default | Meaning |
|---|---|---|
| `tasks_dir` | `"~/Tasks"` | Your tasks folder, with `todo/`, `in-progress/` and `done/` |
| `state_dir` | `$XDG_STATE_HOME/barn`, else `~/.local/state/barn` | [The state folder](../files.md#the-state-folder), with the event log and `barn watch`'s files |
| `cache_dir` | `$XDG_CACHE_HOME/barn`, else `~/.cache/barn` | [The cache folder](../files.md#the-cache-folder), with each account's last usage read |
| `default_account` | none, but `barn init` sets it | The account `barn start` uses without `--account`, as `harness:account`. A [prompt handler](handlers.md) with no account or task to go by uses it too |
| `recent_done` | `5` | How many *done* tasks the dashboard shows |
| `recipes` | `[]` | The default recipes, in order, such as `["repo-folder"]`. Each applies to a task when it has no `when` or its `when` matches. A recipe not listed applies only when picked |
| `recipes_dir` | `recipes/` next to the config | Your recipes folder, one folder per recipe |
| `cookbooks_dir` | `cookbooks/` next to the config | Your cookbooks folder, one folder per cookbook |

## Durations

`usage_every`, `[watch] every`, `barn watch --every`, and `barn events --since` and `--until` all take the same durations:

| Form | Examples |
|---|---|
| One unit, `d`, `h`, `m` or `s`, with a decimal if you like | `20s`, `30m`, `1.5h`, `3d` |
| Several units, largest first, each at most once, in whole numbers | `2h40m50s`, `1d6h` |
| Several units with the last one left out: it's the next smaller one | `3h40` is `3h40m`, `2h40m50` is `2h40m50s`, `1d6` is `1d6h` |
| A bare number, which is seconds | `90` |

A duration must be more than 0 and at most about 292 years, and a day is 24 hours. It holds only digits, a decimal point and units: no space, `_`, sign or exponent, so `"30 m"`, `"1_000"`, `"+5s"` and `"1e3"` are refused. Anything else is `E005` in the config, and a bad argument (exit 2) on the command line.

## Fixed values

| Value | Setting |
|---|---|
| Step handler timeout | 600 s |
| Event handler timeout | 60 s |
| `--json` version | `api_version` 1 |
| Event and sidecar files | `schema_version` 1 |
