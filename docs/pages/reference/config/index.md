# Configuration

Barn's settings live in one TOML file, [your config](../files.md#your-config). Every key is optional.

You can print the config Barn uses, defaults included:

```sh
barn config
```

Add `--edit` to open the file instead. `barn doctor` checks it.

A path that starts with `~/` starts in your home folder. A `$VAR` or `${VAR}` in a path is filled in from your environment, or stays as written if it isn't set.

Barn refuses a mistake in the config before a command changes anything. It shows error `E005` with what to write. [What Barn checks](checks.md) lists every check.

Each part of the config has its own page:

| Page | Covers |
|---|---|
| [Accounts and harnesses](accounts.md) | `[accounts.<harness>]`, `[harness.<harness>]` and args |
| [Steps and events](steps.md) | `[steps]` and `[events]` |
| [Handlers](handlers.md) | The ways to write a handler, prompt handlers and messages |
| [Values](values.md) | The `$BARN_` names that handlers get |
| [Recipes](recipes.md) | `[recipe."<name>"]` and `recipe.toml` |
| [Watch](watch.md) | `[watch]` |
| [What Barn checks](checks.md) | Errors when the config loads, and `barn doctor` |

## Example

A config that uses most sections:

```toml
tasks_dir = "~/barn-tasks"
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

- An editor finds the schema from a `#:schema` line at the top of the file. Its path is relative to that file. Barn reads the line as a comment. `barn init` starts a new config with `#:schema ./config.schema.json`.
- `barn init` replaces both schema files, so an edit to them is lost. `barn doctor` warns when one doesn't match your Barn.
- The schemas refuse the same keys and types as Barn. An editor can't catch the rest, so run `barn doctor` to find an unknown `$BARN_` name, an account missing from `[accounts]`, an input the recipe doesn't declare or a flag in `args` that Barn sets itself.

## Top-level keys

| Key | Default | Meaning |
|---|---|---|
| `tasks_dir` | `"~/barn-tasks"` | Your tasks folder, with one folder per task |
| `state_dir` | `$XDG_STATE_HOME/barn`, else `~/.local/state/barn` | [The state folder](../files.md#the-state-folder), with the event log and `barn watch`'s files |
| `cache_dir` | `$XDG_CACHE_HOME/barn`, else `~/.cache/barn` | [The cache folder](../files.md#the-cache-folder), with each account's last usage read |
| `default_account` | none, but `barn init` sets it | The account `barn start` uses when you don't pass `--account`, written `harness:account`. A [prompt handler](handlers.md#prompt-handlers) with no account to go by uses it too |
| `recent_done` | `5` | How many *done* tasks the dashboard shows |
| `recipes` | `[]` | The recipes every task can get, in order, such as `["repo-folder"]`. Each one applies when it has no `when` or its `when` matches the task. A recipe you don't list applies only when you pick it |
| `recipes_dir` | `recipes/` next to the config | Your recipes folder, one folder per recipe |
| `cookbooks_dir` | `cookbooks/` next to the config | Your cookbooks folder, one folder per cookbook |

## Durations

Every setting and flag that takes a length of time reads it the same way: `usage_every`, `[watch] every`, `barn watch --every`, and `barn events --since` and `--until`.

| Form | Examples |
|---|---|
| One unit, `d`, `h`, `m` or `s`, with a decimal if you like | `20s`, `30m`, `1.5h`, `3d` |
| Several units, largest first, each at most once, in whole numbers | `2h40m50s`, `1d6h` |
| Several units with the last one left out: it's the next smaller one | `3h40` is `3h40m`, `2h40m50` is `2h40m50s`, `1d6` is `1d6h` |
| A bare number, which is seconds | `90` |

A duration is more than 0, and a day is 24 hours. A duration holds only digits, a decimal point and units. Barn refuses a space, `_`, a sign or an exponent, as in `"30 m"`, `"1_000"`, `"+5s"` or `"1e3"`. On the command line, a bad duration is a bad argument (exit 2).

## Fixed values

These can't be changed:

| Value | Setting |
|---|---|
| Step handler timeout | 600 s |
| Event handler timeout | 60 s |
| `--json` version | `api_version` 1 |
| Event and sidecar files | `schema_version` 1 |
