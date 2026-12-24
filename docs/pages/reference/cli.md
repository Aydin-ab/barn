# CLI

Every command, with its options and what it prints. `barn --help` lists the commands, and `barn <command> --help` prints a command's options.

`barn` with no command is `barn status`.

## How commands behave

### Global options

These work on every command:

| Option | Does |
|---|---|
| `--json` | Prints one JSON object with `"api_version": 1` |
| `--config <file>` | Reads that file as [your config](files.md), instead of `BARN_CONFIG` or the default path |

Both go before or after the command. A command's options can also come before or after its arguments. `barn events --follow --json` and `barn watch --json` print one JSON event per line instead of one object.

### `account` in `--json`

On a task and an event, `account` is `harness:account`, such as `claude-code:work`, as `--account` and `barn switch` take it. A session in `barn show --json` has the two apart: `"harness": "claude-code"` and `"account": "work"`.

### Exit codes

Barn exits with one of four codes:

| Code | Meaning |
|---|---|
| 0 | Success |
| 1 | An error, as `barn: E### <message>` on stderr. [Errors](errors.md) explains each |
| 2 | Bad arguments |
| 130 | Escape or Ctrl-C in the [picker](#picking) |

### Task names

A `<task>` is a task's name or a unique start of one. `barn rm` takes only the exact name.

### Picking

When you leave out a required `<task>`, `barn switch`'s account or `barn recipe show`'s name, Barn lets you pick it with [fzf](https://github.com/junegunn/fzf). The list holds what [Tab](#barn-completion) would offer there.

- `barn switch` alone asks for the task, then the account. Each task shows its `barn show` beside the list.
- It needs `fzf` on your `PATH` and a terminal, and never opens with `--json`. Without them, a missing argument is a bad argument (exit 2). It still works when the output is captured, as in `cd "$(barn cd)"`.
- Barn asks even when there's one value. Escape or Ctrl-C prints nothing and exits 130.
- With nothing to pick, Barn says so on stderr, as in `No tasks in progress.`, and exits 1.

### Opening

A command that launches a session then opens it, with the `open` step. `--no-open` skips that, and so does `--json`.

### Harness args

`start`, `switch`, `reopen` and `new --start` pass anything after `--` to the harness, as in `barn start fix-login -- --model opus`. These come after your config's and recipes' `args`, as [Args](config/accounts.md#args) says.

Other commands refuse args after `--`. A flag Barn sets itself, such as Claude Code's `--resume`, is a bad argument.

### Bold and dim

On a terminal, the dashboard's titles are bold, and table headers are dim. Output is plain when it's piped or redirected, with `--json`, when [`NO_COLOR`](https://no-color.org) is set and not empty, or when `TERM` is `dumb`.

## Recipes and vars

These options work on `new`, `start`, `switch`, `reopen`, `finish` and `reset`. `--var` also works on `restore`:

| Option | Does |
|---|---|
| `--recipe <name>` (repeatable) | Picks a recipe, whatever its `when` says. Remembered from `new` and `start` until the task is done. On the other commands, for that command only. Barn refuses an unknown name |
| `--no-recipe <name>` (repeatable) | Drops a recipe and its includes, whether it comes from your list, an include or an earlier pick. Remembered the same way. A drop on a later command removes an earlier pick. In one command, `--recipe x --no-recipe x` keeps the pick |
| `--var KEY=VALUE` (repeatable) | Gives the value to each handler whose file declares `KEY` under [`[vars]`](config/values.md#vars), as `$BARN_VAR_KEY` and in a `vars` object in its JSON. `KEY` is lowercase letters, digits and `_`, and the last value wins for a repeated key. Barn warns about a key that nothing declares, and never logs a var or keeps it on disk ([Values](config/values.md#in-a-shell-command)) |

## Tasks

[`TASK.md`](files.md#taskmd) lists the keys of a task's file.

### `barn new`

Creates a task.

```text
barn new <name> ["<text>"] [--from LINK] [--type T] [--priority P] [--due YYYY-MM-DD] [--start [--account H:A] [--folder DIR] [--no-open]]
```

It runs the `intake` step, which makes `<name>/` in your tasks folder with a `TASK.md`. A name is lowercase letters, digits and dashes, starts with a letter or digit, is at most 64 characters, and isn't `todo`, `in-progress` or `done`. Put the text in quotes, as one argument. More words are a bad argument.

- `--from` keeps a link the task came from.
- `--type` is any text, such as `coding` (`other` by default).
- `--priority` is `low`, `medium` (the default) or `high`.
- `--due` is a date, `YYYY-MM-DD`.
- `--start` starts the task in the same command, and allows `start`'s `--account`, `--folder` and `--no-open`.

An `intake` handler writes `TASK.md` instead. It gets the text and flags as [values](config/values.md): `$BARN_TEXT`, `$BARN_LINK`, `$BARN_TYPE`, `$BARN_PRIORITY` and `$BARN_DUE`, each empty when not given.

When the first argument is two or more words rather than a name, as in `barn new "fix the typo in README"`, Barn's own intake names the task from its text. It takes up to six words, lowercase and joined by `-`, with accents removed, in at most 40 characters. It adds `-2`, `-3` when the name is taken, and says so: `Created fix-the-typo-in-readme-2 (fix-the-typo-in-readme is taken).` Barn refuses a single word that isn't a valid name.

Event: `task.created`.

### `barn list` (`barn ls`)

Lists tasks.

```text
barn list [--all] [--status todo|in-progress|done]
```

It shows the tasks *to do* and *in progress*. `--all` adds *done*, and `--status` shows one status. Tasks sort by status, priority, due date, then creation day. A task without `created` comes after the dated ones.

A task whose `depends_on` isn't done shows what it's waiting on. A name no task has shows as `<name> (missing)`. With `--json`, each task's `missing` lists those names, empty when there are none. `barn status --json` gives each `todo` entry the same `missing`.

### `barn show`

Shows one task.

```text
barn show <task>
```

It prints the task's `TASK.md`, then its status, account, folder, time since start and sessions. It also lists the recipes in effect, each with its reason: `default`, `when: <key>`, `picked`, `dropped` or `included by <name>`.

### `barn cd`

Prints a task's folder.

```text
barn cd <task>
```

Use it as `cd "$(barn cd fix-login)"`, or add [a small shell function](../install.md#change-folder-with-barn-cd) so `barn cd` changes the folder itself. On a terminal, control characters in the path show as `?`.

### `barn validate`

Checks tasks' `TASK.md` files.

```text
barn validate [<task> | --all | --status todo|in-progress|done]
```

With no argument, it checks the tasks *to do* and *in progress*. `--status` checks one status, and `--all` every task. A task name checks that task, whatever its status, and doesn't go with either option. `barn doctor` checks every `TASK.md`.

It exits 1 on any error. With no problems, it says what it checked: `All tasks in to do and in progress are valid.` or `<task> is valid.`

These are warnings:

- a `depends_on` that names the task itself (`depends_on names this task`) or makes a cycle through other tasks (`depends_on makes a cycle: a → b → a`).
- a key a typo away from one Barn reads: `unknown key prioirty (did you mean priority?)`. Any other key Barn doesn't read is yours and never flagged.

### `barn rm`

Deletes a task.

```text
barn rm <task> [-f]
```

It takes the exact name of a task *to do* or *done*. It refuses a task *in progress* or one whose `.barn.json` it can't read, and one that other tasks depend on unless you add `-f`.

Event: `task.removed`.

## Sessions

These commands move a task between statuses:

| Command | Status change | Event |
|---|---|---|
| [`barn start`](#barn-start) | *to do* → *in progress* | `task.started` |
| [`barn attach`](#barn-attach) | none | |
| [`barn switch`](#barn-switch) | stays *in progress* | `task.switched` |
| [`barn finish`](#barn-finish) | *in progress* → *done* | `task.finished` |
| [`barn reopen`](#barn-reopen) | *done* → *in progress* | `task.reopened` |
| [`barn restore`](#barn-restore) | stays *in progress* | `task.restored` |
| [`barn reset`](#barn-reset) | *in progress* → *to do* | `task.reset` |

### `barn start`

Starts a task.

```text
barn start <task> [--account H:A] [--folder DIR] [--no-open] [-- <args>]
```

It runs the steps `choose`, `launch`, `setup` and `prompt`, launches the session, then runs `open`. `choose` runs only without `--account`. `--folder` sets the session's folder, over `setup`.

### `barn attach`

Opens a task's session in this terminal.

```text
barn attach <task> [--session ID]
```

It opens the task's current session, in the task's folder. `--session` opens an earlier one instead, by its id or a unique start of it, as `barn show` lists them. It works on a task in any status, *done* included. A Claude Code session that stopped resumes here.

With `--json`, it prints `{"api_version": 1, "task": {…}, "attach": [ … ], "folder": "…"}` instead of attaching. `attach` is the command it would run, as a list of arguments, and `folder` is where. It refuses a task that was never started, a recorded session id that isn't valid for its harness, and a `--session` that matches none or several.

### `barn switch`

Moves a task to another account.

```text
barn switch <task> <account> [--no-open] [-- <args>]
```

It runs `launch` and `handoff`, stops the current session if the harness can, and launches on the account, written `harness:account`. The new session starts in the same folder. When that folder is gone, it runs `setup` first, as `reopen` does.

### `barn finish`

Marks a task *done*.

```text
barn finish <task> [--force] [--keep-session]
```

It runs the `finish` step, stops the current session where the harness can, then marks the task *done*. A `finish` handler that exits non-zero stops the finish, unless `--force`. `--keep-session` leaves the session running.

It prints `Finished <task>; session <id> stopped.`, or `Finished <task>. Session <id> on <H:A> is still running.` when the session was kept or couldn't be stopped. On a harness that can't stop sessions, Barn warns and the finish goes on.

Events: `task.finished`, then `task.ready` for each task *to do* that was waiting on it and now waits on nothing.

### `barn reopen`

Takes a *done* task back to *in progress*.

```text
barn reopen <task> [--fresh] [--no-open] [-- <args>]
```

It runs `launch`, then resumes the last session with the `handoff` prompt where the harness can. Otherwise, or with `--fresh`, it starts a new session. It runs `setup` again if the session's folder is gone.

### `barn restore`

Brings back sessions that stopped.

```text
barn restore [<task> ...] [--var KEY=VALUE]
```

For each task *in progress* whose session no longer runs, such as after a reboot, it runs `launch`, then resumes the session with the `handoff` prompt. Where the harness can't resume a session, it starts a new one. It runs `setup` first if the session's folder is gone. Task names limit it to those tasks. It doesn't open the sessions: `barn attach` opens one.

It prints `Restored <task> on <H:A> (session <id>).` for each, or `Nothing to restore.` A task you name whose session runs prints `<task>: its session is still running.` A task it can't restore prints its error, and Barn goes on with the others, then exits 1.

It works on the harnesses that can tell whether a session runs, as [Supported harnesses](harnesses.md) lists. Without names, it leaves out the tasks on the others.

With `--json`, it prints `restored` (the tasks), `running` (their names) and `failed` (each task with its error).

Event: `task.restored`.

### `barn reset`

Puts a task back in *to do*.

```text
barn reset <task> [--keep-session]
```

It stops the current session as `finish` does, unless `--keep-session`.

It prints `Reset <task>; session <id> stopped.`, `Reset <task>. Session <id> on <H:A> is still running.`, or `Reset <task>.` with no session.

## Overview and accounts

### `barn status` (`barn`)

Prints the dashboard.

```text
barn status
```

Each section is a title, then its table or a line such as `Nothing in progress.`:

| Section | Shows |
|---|---|
| *In progress* | Each task, its account, its folder and how long it has run, longest first, with `(stopped)` after a task whose session stopped |
| *To do* | Each task with its priority, due date and what it's waiting on, with `(missing)` after a name no task has |
| *Done* | The last few: `recent_done` in your config, 5 by default |
| Accounts | Each account, whether it's signed in, its [usage](#usage-columns), and `at limit` under `Limit` when it's at one |

With `--json`, each task in progress has `running`: whether its session still runs, or `null` when its harness can't tell.

On a terminal, each table fits the terminal's width. A table that's too wide is cut with `…`, first in the Folder column, from the start of the path (`…/barn/feature1`), then in Waiting on, from the end (`fix-the-login-…`). The other columns are never cut, and a table that still doesn't fit wraps. Piped output and `--json` are never cut.

### `barn accounts`

Shows each account's state and usage.

```text
barn accounts [--refresh]
```

It prints whether each account is installed and signed in, its harness's version, and its usage and limits. `--refresh` reads usage now instead of reusing the last read.

The last column, `Note`, shows `at limit`, or why an account can't run tasks: `not installed`, `not signed in` or `can't tell if signed in`. `--json` adds the check's full `detail`.

### Usage columns

The dashboard's Accounts table and `barn accounts` have one column per usage window the accounts report, such as `5-hour`, `Weekly` or `Spend limit`. The shortest window comes first, and one with no length, such as a spend limit, comes last.

| Cell | Means |
|---|---|
| A percent and a time | How much is used, and when the window resets |
| `-` | The account reports usage, but not that window |
| `unknown` | Its usage couldn't be read |

When no account reports a window, there's a single `Usage` column of `unknown`.

Percentages in text round down, so 99.6% reads `99%`, and only a window at its limit reads `100%`. `--json` keeps the exact number.

### `barn events`

Prints the event log.

```text
barn events [--tail N] [--since WHEN] [--until WHEN] [--kind K] [--task T] [--follow]
```

It prints [the event log](events.md), newest last.

- `--tail N` prints the last N events, 20 by default.
- `--since WHEN` prints the events from then on, and `--until WHEN` the ones before then. With either, there's no limit of 20 unless you give `--tail`. `--until` stops just before its moment, so `--since 2026-12-20 --until 2026-12-21` is all of December 20.
- `--kind K` prints the events of one kind.
- `--task T` prints one task's events. `T` is a task's exact name, a removed task's name, or a unique start of a task's name. A name that matches nothing prints nothing, or waits with `--follow`.
- `--follow` prints those events, then new ones as they come, one JSON object per line with `--json`. `--tail 0 --follow` prints only new ones. `--until` doesn't go with `--follow`.

`WHEN` is a [duration](config/index.md#durations), meaning that long ago (`30m`, `3d`, `2h40m`), or a time:

| Form | Means |
|---|---|
| `2026-12-20` | That day's midnight |
| `2026-12-20T14:30` or `2026-12-20T14:30:15` | That time. A space works instead of the `T` if you quote it |
| `2026-12-21T16:14:30.807341+01:00`, or with `Z` for UTC | A full timestamp, as `--json` prints in `at` |

With no zone, a time is local. A date starts with the year. A bare number is that many seconds ago.

For example:

```sh
barn events --since 2h
barn events --since 2026-12-20 --until 2026-12-21    # all of December 20
barn events --since 1h --follow
```

### `barn watch`

Watches accounts for usage limits.

```text
barn watch [--once] [--every DURATION]
```

It reads each account's usage once per `usage_every`, or every 2 minutes near a limit. It logs the events it finds, such as `harness.limit`, and runs their handlers. Then it runs `on_limit` for each task *in progress* on an account at its limit. It also raises `harness.reset` once a limit's reset time passes, and `task.stopped` when a task's session stops. It runs until you stop it.

- `--once` checks once and stops.
- `--json` prints one JSON event per line, like `barn events --follow`. With `--once`, it prints one JSON object, with the events under `events`.
- `--every` sets how often it checks whether a read is due, as a [duration](config/index.md#durations). The default is `[watch] every`, 60 seconds unless you set it.

Only one runs at a time. Barn refuses another, even with `--once`, and names the running one and its log. Barn also [starts one on its own](config/watch.md#watch), and that one stops after a pass that finds no task *in progress* that needs it.

## Setup

### `barn init`

Sets Barn up.

```text
barn init [--force]
```

It writes a starter config that begins with a `#:schema` line. When `claude` is on your `PATH`, the config has a `claude-code:default` account at `~/.claude`. It also writes the schemas `config.schema.json` and `recipe.schema.json` next to the config, and makes your tasks folder.

When a config exists, it keeps it, refreshes the two schema files, makes the tasks folder if it's missing, and says so. `--force` replaces the config.

`--json` gives `config`, `tasks_dir` and `wrote`, the paths of the files it wrote.

### `barn doctor`

Checks your setup.

```text
barn doctor
```

Each line starts with `ok` or `fail`, and it exits 1 on any `fail`. A warning goes to stderr as `barn: warning: …` and doesn't change the exit code. [What Barn checks](config/checks.md) lists the failures and warnings.

It checks:

- your config, your tasks folder and each account, installed and signed in.
- the handlers: each script must exist and be executable, and each bare command must be on your `PATH`.
- that a message's `file` exists, unless its path holds a value known only when a task runs.
- each recipe: its folder, `recipe.toml`, its scripts, its `when`, and no list on a step that answers.
- each listed recipe's inputs and accounts, with its includes.
- every `TASK.md`.

### `barn config`

Prints your config.

```text
barn config [--path] [--edit] [--schema]
```

It prints the config Barn uses, defaults included, as TOML you could paste back. Comments after it list every recipe, with its description and `when`. Paths show as Barn uses them, with `~` for your home folder.

- `--path` prints the config file's path.
- `--edit` opens it in `$EDITOR`.
- `--schema` prints the [JSON Schema](config/index.md#schemas) of `config.toml`, without reading your config. With `--json`, it's under `schema`.

### `barn recipe show`

Shows what a recipe would run.

```text
barn recipe show <name>
```

It runs nothing. The name may be a cookbook recipe, such as `alice/daily`. Barn refuses an unknown name or a recipe with a mistake. It prints:

- its description and folder, and its `when` (`always` if none).
- its includes, as a tree in the order they apply.
- each input with its value and source: `yours`, `default` or `missing`.
- each var with its description.
- its `[harness.<h>] args` as written, one line per harness. With `--json`, they're under `args`, `{}` when there are none.
- every step and event handler. Prompts, messages, `account` and `switch_to` show with `$BARN_RECIPE` and the inputs filled in, and a `$` in a filled value shows as `$$`. Shell commands show as written. A run's values, such as `$BARN_TASK`, stay as they are.

### `barn recipe schema`

Prints the recipe schema.

```text
barn recipe schema
```

It prints the JSON Schema of `recipe.toml`, as `barn config --schema` does for the config.

### `barn cookbook add`

Installs a cookbook.

```text
barn cookbook add <repo> [<name>]
```

It clones the repo into [`cookbooks_dir`](config/index.md#top-level-keys) with your own `git`, which can ask for a password as usual. The name defaults to the repo's, without `.git`. Barn refuses a name that's taken or isn't lowercase letters, digits and `-`.

It prints the cookbook's recipes and warns when it has no `recipes/` folder. It installs nothing the recipes need and turns none on. With `--json`, it prints `name`, `path` and `recipes`.

### `barn cookbook update`

Updates cookbooks.

```text
barn cookbook update [<name>...]
```

It runs `git pull --ff-only` in every cookbook, or in the ones named, and prints a line for each: `updated`, with the recipes that changed, `up to date` or `skipped`. It skips a link, since that's your own repo, and a folder that isn't a git repo.

A cookbook that git can't update is an error with git's reason, and the others still update. With `--json`, `cookbooks` lists each one's `name` and `status`: `updated` with its `recipes`, `unchanged`, `skipped` with a `reason`, or `failed` with an `error`.

### `barn cookbook rm`

Deletes a cookbook.

```text
barn cookbook rm [-f] <name>
```

Without `-f`, it refuses a cookbook while something uses one of its recipes: your config's `recipes`, another recipe's `includes`, or a task *to do* or *in progress* that picked it with `--recipe`. It also refuses one with changes, stashes or commits that no remote has, and a folder that isn't a git repo. For a link, it deletes only the link. With `--json`, it prints `removed` and `path`, and `link` for a link.

### `barn completion`

Prints a tab-completion script.

```text
barn completion fish|zsh
```

Put it [where your shell looks](../install.md#set-up-tab-completion). The script asks `barn` on every Tab, so it stays right when Barn or your config changes. With `--json`, the script is in `script` and the shell in `shell`.

Tab completes:

- commands and their options, each with its help line. Options show once the word starts with `-`, and one you gave isn't offered again unless it's repeatable.
- a `<task>`: the tasks in the statuses the command takes. `barn start` offers *to do*, `barn finish` *in progress* and `barn reopen` *done*. `barn attach` offers the ones *in progress*.
- accounts, installed recipes and cookbooks, event kinds, the `--var` keys the config and recipes declare, and the values of `--status` and `--priority`, also after `=`, as in `--status=`.
- the sessions of the task before it, for `--session`.
- folders for `--folder`, and files for `--config` and after `--` on `start`, `switch`, `reopen` and `new --start`.

It reads the same config the command would. When that config is broken, commands and options still complete. Tab only reads files: it runs no harness or handler, and changes nothing.
