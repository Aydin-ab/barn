# Commands

Every `barn` command, its options and what it changes. `barn --help` lists the commands, each with a one-line summary, and `barn <command> --help` prints a command's options. For `start`, `switch`, `reopen` and `new` it also shows `[-- <args>]`, the args passed to the harness.

## How commands behave

- **Global options.** `--json` prints one JSON object with `"api_version": 1`. `--config <file>` reads that file as [your config](../install.md#where-barn-keeps-things) (else `BARN_CONFIG`, then the default path). Both go before or after the command, and options may come before or after a command's arguments.
- **`account` in `--json`.** On a task and an event, `account` is `harness:account`, such as `claude-code:work`, the form that `--account` and `barn switch` take. A session, in `sessions` of `barn show --json`, has the two apart: `"harness": "claude-code"` and `"account": "work"`.
- **Exit codes.** 0 on success, 1 on an error (`barn: E### <message>` on stderr, explained in [Errors](errors.md)), 2 on bad arguments.
- **Tasks by prefix.** A `<task>` is a task's name or a unique start of one, except for `barn rm`, which takes the exact name.
- **Picking.** When you leave out a required `<task>`, `barn switch`'s account or `barn recipe show`'s name, Barn opens [fzf](https://github.com/junegunn/fzf) over the values that [Tab](#barn-completion) offers there and uses the one you choose, as if you typed it. `barn switch` alone asks for the task, then the account. A task shows its `barn show` beside the list. It needs `fzf` on your `PATH` and a terminal on stdin and stderr, and never opens with `--json`. Otherwise a missing argument is a bad argument, exit 2. stdout may be captured, as in `cd "$(barn cd)"`. Barn asks even when there's one value. Escape or Ctrl-C prints nothing and exits 130. With nothing to pick, Barn says so on stderr, as in `No tasks in progress.`, and exits 1.
- **Opening.** Commands that launch a session open it afterwards (the `open` step), unless `--no-open`. `--json` skips it too, so the output stays one JSON object.
- **Harness args.** `start`, `switch`, `reopen` and `new --start` pass anything after `--` to the harness, as in `barn start fix-login -- --model opus`, after the config's and the recipes' `[harness.<h>] args` (see [Args](config.md#args)). Other commands refuse args after `--`, and a flag Barn sets itself, such as Claude Code's `--resume`, is a bad argument. Args show in the process list to other users on the machine, so don't pass a secret this way.
- **Bold and dim.** On a terminal, the dashboard's titles are bold, and the header rows of its tables, `barn list` and `barn accounts` are dim. Output is plain text when it's piped or redirected, with `--json`, when [`NO_COLOR`](https://no-color.org) is set and not empty, or when `TERM` is `dumb`.
- `barn` with no command is `barn status`.

## Recipes and vars

These options work on `new`, `start`, `switch`, `reopen`, `finish` and `reset`:

| Option | Does |
|---|---|
| `--recipe <name>` (repeatable) | Picks a recipe, whatever its `when` says. Remembered from `new` and `start` until the task is done. On the other commands, for that command only. An unknown name is `E005` |
| `--no-recipe <name>` (repeatable) | Drops a recipe wherever it comes from, a default, an include or a remembered pick, with its own includes. Remembered the same way. A drop on a later command removes an earlier pick. Within one command, `--recipe x --no-recipe x` keeps the pick |
| `--var KEY=VALUE` (repeatable) | Gives the command's handlers the value: `$BARN_VAR_KEY` in a shell command, a prompt or a message ([Values](config.md#values)), and a `vars` object in the JSON. The last value wins for a repeated key. Never remembered or written to a file. `KEY` is lowercase letters, digits and `_` |

## Tasks

### `TASK.md`

Each task's `TASK.md` is Markdown with a YAML header. Every key is optional, and an empty `type:` or `created:` counts as not given. `barn new` writes `type`, `created`, `priority` and `source`.

| Key | Holds |
|---|---|
| `type` | Any text, such as `coding`. A number or a list is an error (`type <value> isn't text`) |
| `created` | The day the task was made, `YYYY-MM-DD`. A task without it sorts after the dated ones, and `--json` gives `null` |
| `priority` | `low`, `medium` (the default) or `high` |
| `source` | Where the task came from: text or a list |
| `due` | `YYYY-MM-DD` |
| `depends_on` | A list of task names that must be done first |
| `folder` | Where sessions start |
| `repo`, `branch`, `branches`, `worktree` | Kept as written, for recipes' `when` |

Any other key is yours, kept as written.

### `barn new`

```text
barn new <name> ["<text>"] [--from LINK] [--type T] [--priority P] [--due YYYY-MM-DD] [--start [--account H:A] [--folder DIR] [--no-open]]
```

Runs the `intake` step, which creates `todo/<name>/` with a `TASK.md` and `refs/`. The text is one argument, in quotes. More words are a bad argument, never joined. `--type` is any text, such as `coding` (`other` by default). `--priority` is `low`, `medium` (the default) or `high`. When the first argument isn't a valid name but holds two or more words, as in `barn new "fix the typo in README"`, the built-in intake names the task from its text: up to six lowercase words joined by `-`, at most 40 characters, with `-2`, `-3` added when taken, and then it says so: `Created fix-the-typo-in-readme-2 (fix-the-typo-in-readme is taken).`. A single word that isn't a valid name is `E011`. `--start` starts the task in the same command and allows `start`'s `--account`, `--folder` and `--no-open`. Event: `task.created`.

### `barn list` (`barn ls`)

```text
barn list [--all] [--status todo|in-progress|done]
```

Lists to do and in progress. `--all` adds done. Sorted by status, priority, due date, then creation. A task without `created` comes after the dated ones. A task whose `depends_on` isn't done shows what it's waiting on, and a name no task has shows as `<name> (missing)`. With `--json`, each task's `missing` lists those names, empty when there are none. `barn status --json` gives each `todo` entry the same `missing`.

### `barn show`

```text
barn show <task>
```

The task's `TASK.md`, plus its status, account, folder, time since start, sessions, and the recipes in effect, each with its reason: `default`, `when: <key>`, `picked`, `dropped` or `included by <name>`.

### `barn cd`

```text
barn cd <task>
```

Prints the task's folder, for `cd "$(barn cd fix-login)"`. On a terminal, control characters show as `?`. Piped, it prints the raw path. To have `barn cd` change the folder itself, [add a small function to your shell](../install.md#change-folder-with-barn-cd).

### `barn validate`

```text
barn validate [<task> | --all | --status todo|in-progress|done]
```

Checks each `TASK.md` in to do and in progress, as `barn list` lists them. `--status` checks one folder and `--all` every one. A task name checks that task, in any folder, and takes neither option. Exits 1 on any error. With no problems it says what it checked: `All tasks in to do and in progress are valid.`, or `<task> is valid.` `barn doctor` checks every `TASK.md`. A `depends_on` that names the task itself (`depends_on names this task`) or makes a cycle through other tasks (`depends_on makes a cycle: a → b → a`) is a warning. Keys Barn doesn't read are yours and never flagged, except one a typo away from a key Barn reads: `unknown key prioirty (did you mean priority?)` is a warning.

### `barn rm`

```text
barn rm <task> [-f]
```

Deletes a task from to do or done. It takes the exact name, refuses a task in progress (`E004`), and refuses one that others depend on (`E012`) unless `-f`. Event: `task.removed`.

## Sessions

| Command | Status change | Event |
|---|---|---|
| `barn start <task> [--account H:A] [--folder DIR] [--no-open] [-- <args>]` | to do → in progress | `task.started` |
| `barn attach <task>` | none | |
| `barn switch <task> <account> [--no-open] [-- <args>]` | stays in progress | `task.switched` |
| `barn finish <task> [--force] [--keep-session]` | in progress → done | `task.finished` |
| `barn reopen <task> [--fresh] [--no-open] [-- <args>]` | done → in progress | `task.reopened` |
| `barn reset <task> [--keep-session]` | in progress → to do | `task.reset` |

### `barn start`

Runs the steps `queue`, `choose` (without `--account`), `setup` and `prompt`, launches the session, then runs `open`. `--folder` sets the session's folder, over the `setup` step.

### `barn attach`

Runs the current session's attach command in this terminal. With `--json` it prints `{"api_version": 1, "task": {…}, "attach": [ … ]}`, where `attach` is the argument list it would run, and doesn't attach. A task that was never started is `E013`, as is a session id in `.barn.json` that isn't one of the harness's.

### `barn switch`

Runs `handoff`, stops the current session if the harness can, and launches on the account, written `harness:account`, in the same folder.

### `barn finish`

Runs the `finish` step (a non-zero exit stops the finish unless `--force`), stops the current session where the harness can unless `--keep-session`, then moves the task. Prints `Finished <task>; session <id> stopped.`, or `Finished <task>. Session <id> on <H:A> is still running.` when the session was kept or couldn't be stopped. A harness that can't stop sessions gives a `barn: warning: E010 …` and the finish goes on.

### `barn reopen`

Resumes the last session with the handoff prompt where the harness can. Else, or with `--fresh`, it starts a new one. Runs `setup` again if the stored folder is gone.

### `barn reset`

Stops the current session as `finish` does, unless `--keep-session`, and moves the task back to to do. Prints `Reset <task>; session <id> stopped.`, `Reset <task>. Session <id> on <H:A> is still running.`, or `Reset <task>.` with no session.

## Overview and accounts

| Command | Does |
|---|---|
| `barn`, `barn status` | The dashboard: In progress, To do, Done and Accounts |
| `barn accounts [--refresh]` | Each account: installed, signed in, usage and limits. `--refresh` reads usage now instead of using the cache. The last column, `Note`, shows `at limit`, or why an account can't run tasks: `not installed`, `not signed in` or `can't tell if signed in`. `--json` has the probe's full `detail`. The dashboard's Accounts table keeps `Limit`, which only ever shows `at limit` |
| `barn events [--tail N] [--since WHEN] [--until WHEN] [--kind K] [--task T] [--follow]` | The event log, newest last. [Picking events](#picking-events) has `--tail`, `--since`, `--until` and `--follow`. `--task` looks for a current task's exact name, then an exact name in the log, such as a removed task's, then a unique prefix of a current task (`E002` when several match). A name that matches none shows nothing. `--follow` looks once, at the start, and waits for a name that matches none. |
| `barn watch [--once] [--every DURATION]` | Polls each account's harness for events such as `harness.limit` once per `usage_every`, or every 2 minutes near a limit, logs them and runs their handlers. `--every` sets how often it checks whether a poll is due: a [duration](config.md#durations), `[watch] every` by default, or 60 s. It runs until you stop it. Only one runs at a time: another, with `--once` too, is `E016`, which names the process that runs and its log. Barn also [starts it on its own](config.md#watch), and that one stops after a pass that finds no task in progress with an `on_limit` |

The dashboard prints each section as a title, then its table, or a line such as `Nothing in progress.`, indented two spaces.

On a terminal, each table of the dashboard fits the terminal's width, indent included: `COLUMNS` when it's a positive number, else the terminal's own size, else 80. A table that's too wide has its cells cut with `…`: first the Folder column, from the start of the path (`…/barn/feature1`), then Waiting on, from the end (`fix-the-login-…`). Widths are terminal columns, so a wide character such as 日 counts two. No cell gets shorter than 8 columns or its header. Task and the other columns, and the headers, are never cut. A table that still doesn't fit wraps. Piped or redirected output and `--json` are never cut.

The usage columns of the dashboard's Accounts table and of `barn accounts` follow the windows the listed accounts report: one column per window name, its first letter a capital (`5-hour`, `Weekly`, `Spend limit`), shortest window first and a window with no length, such as a spend limit, last. A cell has the percent used and when the window resets, `-` when the account reports usage but not that window, or `unknown` when its usage couldn't be read. When no account reports a window, there's a single `Usage` column of `unknown`.

Usage percentages in text (the dashboard, `barn accounts`, `barn events` and `barn watch`) round down, so 99.6% reads `99%` and only a window at its limit reads `100%`. `--json` keeps the exact number.

### Picking events

- `--tail N` prints the last N: 20 by default, and 0 or more.
- `--since WHEN` prints the events from then on, and `--until WHEN` the ones before then. With either, there's no limit of 20 unless you give `--tail`.
- `WHEN` is a [duration](config.md#durations), meaning that long ago (`30m`, `3d`, `2h40m`), or a time:
    - `2026-12-20`, that day's midnight.
    - `2026-12-20T14:30` or `2026-12-20T14:30:15`, with a space instead of the `T` if you quote it.
    - a full timestamp, as `--json` prints in `at`: `2026-12-21T16:14:30.807341+01:00`, or with `Z` for UTC. With no zone, a time is local.
- `--since` includes its moment, and `--until` stops just before it, so `--since 2026-12-20 --until 2026-12-21` is all of December 20.
- Dates with the month or the day first, such as `12-20-2026`, aren't taken, and a bare number is seconds ago. One of 1000000000 or more looks like an epoch time, such as `date +%s` prints, and is a bad argument (exit 2): give a timestamp, or a duration with a unit.
- `--follow` prints those events, then new ones as they come, one JSON object per line with `--json`. `--tail 0 --follow` prints only new ones. `--until` doesn't go with `--follow`.

```sh
barn events --since 2h
barn events --since 2026-12-20 --until 2026-12-21    # all of December 20
barn events --since 1h --follow
```

## Setup

### `barn init`

```text
barn init [--force]
```

Writes a starter config (with a `claude-code:default` account when `claude` is on your `PATH`) and makes your tasks folder's `todo/`, `in-progress/` and `done/`. `--force` overwrites an existing config. It also writes the JSON Schemas `config.schema.json` and `recipe.schema.json` next to the config, and starts the config with a `#:schema` line, so an editor can [check it as you type](config.md#checking-as-you-type). When a config exists, without `--force`, it keeps it: it refreshes the two schema files, makes any missing status folder, and says so. `--json` gives `config`, `tasks_dir` and `wrote`, the paths of the files it wrote.

### `barn doctor`

Checks your config, your tasks folder and each account (installed and signed in). It checks the handlers: a path must exist and be executable, and a bare command be on `PATH`, after expanding `$VAR` and a recipe's `BARN_RECIPE` and `BARN_INPUT_<NAME>`, which must be in double quotes when the value holds a space or a `*`, `?` or `[`. Shell builtins, assignments and compound commands aren't checked. It checks that a message's `file` exists, unless its path has a value known only when a task runs. It also checks each recipe (its folder, `recipe.toml`, its scripts, its `when`, and no list on a step that answers), each listed recipe's inputs and accounts, with its includes, and every `TASK.md`. Each line starts with `ok` or `fail`, and it exits 1 on any `fail`.

It fails when the config file can be written by group or others, since they could then run commands as you. It warns when the state or cache folder is readable by others, and about a badly named cookbook, an input value or default holding a `$BARN_` name, which isn't filled in, or a `$BARN_` name in a shell command that nothing sets. It also warns about likely mistakes in the config and the recipes:

- accounts that share one sign-in folder.
- `on_limit` or a `harness.limit` handler when no account's harness reads usage.
- a value in `args` that looks like a secret.
- a recipe's `when` key that looks like a typo.
- a `skill` that some Claude Code accounts have and others don't.
- an undefined account in a recipe that isn't listed.
- a `[recipe."<name>"]` table for a recipe that isn't installed.
- `usage_every` under 1 minute, or `[watch] every` under 10 seconds.
- a task in progress with an `on_limit`, from the config or its recipes, and no `barn watch` running.
- an event kind that no harness raises.
- a schema file next to the config that isn't the one this Barn writes. `barn init` refreshes it.

A warning goes to stderr as `barn: warning: …` and doesn't change the exit code. [What Barn checks](config.md#what-barn-checks) has the details.

### `barn config`

```text
barn config [--path] [--edit] [--schema]
```

Prints the effective config, as valid TOML you could paste back, with each path as Barn uses it, after `~` and `$VAR` expansion, shown with `~` for your home folder, followed by every recipe and cookbook recipe with its description and `when`, as comments. `--path` prints the config file's path. `--edit` opens it in `$EDITOR`. `--schema` prints the JSON Schema of `config.toml`, for [editors](config.md#checking-as-you-type), without reading your config. With `--json` it's under `schema`.

### `barn recipe show`

```text
barn recipe show <name>
```

Prints a recipe as it would run: its description and folder, its `when` (`always` if none), its includes as a tree in the order they apply, each input with its value and source (`yours`, `default` or `missing`), its `[harness.<h>] args` as written, one line per harness (`--json`: `args`, `{}` when there are none), and every step and event handler: prompts, messages, `account` and `switch_to` with `$BARN_RECIPE` and the inputs filled in (a `$` in one shows as `$$`), and shell commands as written. A run's values, such as `$BARN_TASK`, stay as they are. It runs nothing. The name may be a cookbook recipe, such as `alice/daily`. An unknown name or a bad recipe is `E005`.

### `barn recipe schema`

```text
barn recipe schema
```

Prints the JSON Schema of `recipe.toml`, as `barn config --schema` does for the config.

### `barn completion`

```text
barn completion fish|zsh
```

Prints the shell's tab completion script. [Install](../install.md#tab-completion) says where to put it. The script asks `barn` itself on every Tab, so it stays right when Barn or your config changes. With `--json`, the script is in `script` and the shell in `shell`.

Tab completes:

- commands and their options, each with its help line. Options show once the word starts with `-`, and one you gave isn't offered again unless it's repeatable.
- a `<task>`: the tasks in the statuses that the command takes, so `barn start` offers to do, `barn finish` in progress and `barn reopen` done. `barn attach` offers the ones in progress.
- accounts, installed recipes, event kinds and the values of `--status` and `--priority`, also after `=`, as in `--status=`.
- folders for `--folder`, and files for `--config`, and after `--` on the commands that take harness args: `start`, `switch`, `reopen` and `new --start`.

It reads the config that the command would: the `--config` earlier on the line, with `~` and exported `$VAR`s expanded, then `BARN_CONFIG`, then the default. When that config is broken, commands and options still complete. It only reads files: it runs no harness or handler, and changes nothing.

## Examples

Capture, start, then move to another account when the first is near its limit:

```sh
barn new fix-login "Login fails after token refresh" --priority high
barn start fix-login
barn switch fix-login claude-code:personal
```

Fast-track a small fix with a `quick` recipe:

```sh
barn new "fix the typo in README" --recipe quick --start
```

Give one command's handlers a value, never written to a file:

```sh
barn start fix-login --recipe guard --var confirm=staging
```

Pipe the board to another tool:

```sh
barn status --json | jq '.in_progress[].name'
```
