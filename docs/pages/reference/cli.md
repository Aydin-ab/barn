# CLI

Look up a command here for its exact options and what it prints. Each action is a subcommand of `barn`, such as `barn start`.

`barn` with no command is `barn status`.

## How commands behave

### Global options

| Option | Does |
|---|---|
| `--json` | Prints one JSON object with `"api_version": 1` |
| `--config <file>` | Reads that file as [your config](files.md), instead of `BARN_CONFIG` or the default path |

Both go before or after the command. `barn events --follow --json` and `barn watch --json` print one JSON event per line instead of one object.

### Accounts in JSON output

On a task and an event, `account` is `harness:account`, such as `claude-code:work`, as `--account` and `barn switch` take it. A session in `barn show --json` has the two apart: `"harness": "claude-code"` and `"account": "work"`.

### Exit codes

| Code | Meaning |
|---|---|
| 0 | Success |
| 1 | An error, as `barn: E### <message>` on stderr. See [Errors](errors.md) |
| 2 | Bad arguments |
| 130 | Escape or Ctrl-C in the [picker](#picking-from-a-list) |

### Task names

A `<task>` is a task's name or a unique start of one. `barn rm` takes only the exact name.

### Picking from a list

When you leave out a required `<task>`, `barn switch`'s account or `barn recipe show`'s name, Barn lets you pick it with [fzf](https://github.com/junegunn/fzf). The list holds what [Tab](#barn-completion) would offer there.

- `barn switch` alone asks for the task, then the account. Each task shows its `barn show` beside the list.
- It needs `fzf` on your `PATH` and a terminal, and never opens with `--json`. It still works when the output is captured, as in `cd "$(barn cd)"`.
- With nothing to pick, Barn says so, as in `No tasks in progress.`

### Opening sessions

A command that launches a session then opens it, with the `open` step. `--no-open` skips that, and so does `--json`.

### Harness arguments

`start`, `switch`, `reopen` and `new --start` pass anything after `--` to the harness, as in `barn start fix-login -- --model opus`. These come after your config's and recipes' [`args`](config/accounts.md#harness-arguments).

Barn refuses a flag it sets itself, such as Claude Code's `--resume`.

### Output styling

On a terminal, the dashboard's titles are bold, and table headers are dim. Output is plain when it's piped or redirected, with `--json`, when [`NO_COLOR`](https://no-color.org) is set and not empty, or when `TERM` is `dumb`.

## Recipes and vars

These options work on `new`, `start`, `switch`, `reopen`, `finish` and `reset`. `--var` also works on `restore`:

| Option | Does |
|---|---|
| `--recipe <name>` (repeatable) | Picks a recipe, even one that doesn't match the task. `new` and `start` remember it until the task is done, and other commands use it once |
| `--no-recipe <name>` (repeatable) | Drops a recipe and its includes, wherever it comes from. It's remembered the same way, and a later drop removes an earlier pick |
| `--var KEY=VALUE` (repeatable) | Gives the value to each handler whose file declares `KEY` under [`[vars]`](config/variables.md#vars). The last value wins for a repeated key |

## Tasks

See [`TASK.md`](files.md#taskmd) for the keys of a task's file.

### `barn new`

Creates a task.

```text
barn new <name> ["<text>"] [--from LINK] [--type T] [--priority P] [--due YYYY-MM-DD] [--start [--account H:A] [--folder DIR] [--no-open]]
```

It runs the `intake` step, which makes `<name>/` in your tasks folder with a `TASK.md`. A name takes lowercase letters, digits and `-`. Put the text in quotes, as one argument.

- `--from` keeps a link the task came from.
- `--type` is any text, such as `coding` (`other` by default).
- `--priority` is `low`, `medium` (the default) or `high`.
- `--due` is a date, `YYYY-MM-DD`.
- `--start` starts the task in the same command, and allows `start`'s `--account`, `--folder` and `--no-open`.

An `intake` handler writes `TASK.md` instead, with the text and flags as [variables](config/variables.md), such as `$BARN_TEXT`.

When the first argument is several words, as in `barn new "fix the typo in README"`, Barn names the task from its first words, here `fix-the-typo-in-readme`, and adds `-2` when that name is taken.

Event: `task.created`.

### `barn list` (`barn ls`)

Lists tasks.

```text
barn list [--all] [--status todo|in-progress|done]
```

It shows the tasks *to do* and *in progress*. `--all` adds *done*, and `--status` shows one status. Tasks sort by status, priority, due date, then creation day.

A task whose `depends_on` isn't done shows what it's waiting on, and a name no task has shows as `<name> (missing)`. With `--json`, `missing` lists those names.

### `barn show`

Shows one task.

```text
barn show <task>
```

It prints the task's `TASK.md`, then its status, account, folder, time since start and sessions. It also lists the recipes in effect, each with its reason: `default`, `match: <key>`, `picked`, `dropped` or `included by <name>`.

### `barn cd`

Prints a task's folder.

```text
barn cd <task>
```

Use it as `cd "$(barn cd fix-login)"`, or add [a small shell function](../install.md#change-folder-with-barn-cd) so `barn cd` changes the folder itself.

### `barn validate`

Checks tasks' `TASK.md` files.

```text
barn validate [<task> | --all | --status todo|in-progress|done]
```

With no argument, it checks the tasks *to do* and *in progress*. `--status` checks one status, `--all` every task, and a task name that task.

It exits 1 on any error.

These are warnings:

- a `depends_on` that names the task itself (`depends_on names this task`) or makes a cycle through other tasks (`depends_on makes a cycle: a → b → a`).
- a key a typo away from one Barn reads: `unknown key prioirty (did you mean priority?)`. Any other key Barn doesn't read is yours and never flagged.

### `barn rm`

Deletes a task.

```text
barn rm <task> [-f]
```

It takes the exact name of a task *to do* or *done*, and refuses one that other tasks depend on unless you add `-f`.

Event: `task.removed`.

## Sessions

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

It runs the steps `choose`, `launch`, `setup` and `prompt`, launches the session, then runs `open`. `choose` runs only without `--account`. `--folder` sets the session's folder instead of `setup`.

### `barn attach`

Opens a task's session in this terminal.

```text
barn attach <task> [--session ID]
```

It opens the task's current session, in the task's folder. `--session` opens an earlier one instead, by the id `barn show` gives, or a unique start of it. It works on a task in any status, *done* included. A Claude Code session that stopped resumes here.

With `--json`, it prints `{"api_version": 1, "task": {…}, "attach": [ … ], "folder": "…"}` instead of attaching. `attach` is the command it would run, as a list of arguments, and `folder` is where. It refuses a task that was never started.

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

Events: `task.finished`, and `task.ready` for each task *to do* that now waits on nothing.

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

For each task *in progress* whose session no longer runs, such as after a reboot, it runs `launch`, then resumes the session with the `handoff` prompt. Where the harness can't resume a session, it starts a new one, and it runs `setup` first if the session's folder is gone.

Task names limit it to those tasks. It doesn't open the sessions: `barn attach` opens one.

It prints a line for each task, or `Nothing to restore.` A task it can't restore prints its error, and Barn goes on with the others, then exits 1.

It works on the harnesses that [can restore](harnesses.md). Without names, it leaves out the tasks on the others.

With `--json`, it prints `restored` (the tasks), `running` (their names) and `failed` (each task with its error).

Event: `task.restored`.

### `barn reset`

Puts a task back in *to do*.

```text
barn reset <task> [--keep-session]
```

It stops the current session as `finish` does, unless `--keep-session`.

It prints what happened to the session, as `finish` does.

## Overview and accounts

### `barn status` (`barn`)

Prints the dashboard.

```text
barn status
```

| Section | Shows |
|---|---|
| *In progress* | Each task, its account, its folder and how long it has run, longest first, with `(stopped)` after a task whose session stopped |
| *To do* | Each task with its priority, due date and what it's waiting on, with `(missing)` after a name no task has |
| *Done* | The last few: `recent_done` in your config, 5 by default |
| Accounts | Each account, whether it's signed in, its [usage](#usage-columns), and `at limit` under `Limit` when it's at one |

With `--json`, each task in progress has `running`: whether its session still runs, or `null` when its harness can't tell.

On a terminal, a table that's too wide is cut with `…` in its Folder and Waiting on columns. Piped output and `--json` are never cut.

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

Percentages round down, so only a window at its limit reads `100%`. `--json` keeps the exact number.

### `barn events`

Prints the event log.

```text
barn events [--tail N] [--since WHEN] [--until WHEN] [--kind K] [--task T] [--follow]
```

It prints [the event log](events.md), newest last.

- `--tail N` prints the last N events, 20 by default.
- `--since WHEN` prints the events from then on, and `--until WHEN` the ones before then. With either, there's no limit of 20 unless you give `--tail`.
- `--kind K` prints the events of one kind.
- `--task T` prints one task's events, a removed task's included.
- `--follow` prints those events, then new ones as they come, one JSON object per line with `--json`. `--tail 0 --follow` prints only new ones.

`WHEN` is a [duration](config/index.md#durations), meaning that long ago (`30m`, `3d`, `2h40m`), or a time:

| Form | Means |
|---|---|
| `2026-12-20` | That day's midnight |
| `2026-12-20T14:30` or `2026-12-20T14:30:15` | That time |
| `2026-12-21T16:14:30.807341+01:00`, or with `Z` for UTC | A full timestamp, as `--json` prints in `at` |

With no zone, a time is local.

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

It reads each account's usage once per [`usage_every`](config/accounts.md#usage-reads) until you stop it. It logs the events it finds, such as `harness.limit`, and runs their handlers.

Then it runs `on_limit` for each task *in progress* on an account at its limit. It also raises `harness.reset` once a limit's reset time passes, and `task.stopped` when a task's session stops.

- `--once` checks once and stops.
- `--json` prints one JSON event per line, like `barn events --follow`. With `--once`, it prints one JSON object, with the events under `events`.
- `--every` sets how often it checks whether a read is due, as a [duration](config/index.md#durations). The default is `[watch] every`, 60 seconds unless you set it.

Only one runs at a time: Barn refuses another, even with `--once`, and names the running one and its log. Barn also [starts one on its own](config/watch.md#watch) when a task needs it.

## Setup

### `barn init`

Sets Barn up.

```text
barn init [--force]
```

It writes a starter config. When `claude` is on your `PATH`, the config has a `claude-code:default` account at `~/.claude`. It also writes the schemas `config.schema.json` and `recipe.schema.json` next to the config, and makes your tasks folder.

When a config exists, it keeps it, refreshes the two schema files, makes the tasks folder if it's missing, and says so. `--force` replaces the config.

`--json` gives `config`, `tasks_dir` and `wrote`, the paths of the files it wrote.

### `barn doctor`

Checks your setup.

```text
barn doctor
```

Each line starts with `ok` or `fail`, and it exits 1 on any `fail`. A warning goes to stderr as `barn: warning: …` and doesn't change the exit code. See [Errors](errors.md#doctor-failures-and-warnings) for its failures and warnings.

It checks:

- your config, your tasks folder and each account, installed and signed in.
- the handlers: each script must exist and be executable, and each bare command must be on your `PATH`.
- each recipe: its folder, `recipe.toml`, its scripts, its `match`, and no list on a step that answers.
- each listed recipe's inputs and accounts, with its includes.
- every `TASK.md`.

### `barn config`

Prints your config.

```text
barn config [--path] [--edit] [--schema]
```

It prints the config Barn uses, defaults included, as TOML you could paste back. Comments after it list every recipe, with its description and `match`. Paths show as Barn uses them, with `~` for your home folder.

- `--path` prints the config file's path.
- `--edit` opens it in `$EDITOR`.
- `--schema` prints the [JSON Schema](config/index.md#schemas) of `config.toml`, without reading your config. With `--json`, it's under `schema`.

### `barn recipe show`

Shows what a recipe would run.

```text
barn recipe show <name>
```

It runs nothing. The name may be a cookbook recipe, such as `alice/daily`. It prints:

- its description and folder, and its `match` (`every task` if none).
- its includes, as a tree in the order they apply.
- each input with its value and source: `yours`, `default` or `missing`.
- each var with its description.
- its `[harness.<h>] args` as written, one line per harness.
- every step and event handler, with `$BARN_RECIPE` and the inputs filled in where Barn fills them. Shell commands show as written.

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

It clones the repo into [`cookbooks_dir`](config/index.md#top-level-keys) with your own `git`, which can ask for a password as usual. The name defaults to the repo's, without `.git`, and Barn refuses one that's taken.

It prints the cookbook's recipes and warns when it has no `recipes/` folder. It installs nothing the recipes need and turns none on. With `--json`, it prints `name`, `path` and `recipes`.

### `barn cookbook update`

Updates cookbooks.

```text
barn cookbook update [<name>...]
```

It runs `git pull --ff-only` in every cookbook, or in the ones named, and prints a line for each: `updated`, with the recipes that changed, `up to date` or `skipped`.

It skips a link, since that's your own repo, and a folder that isn't a git repo.

A cookbook that git can't update is an error with git's reason, and the others still update. With `--json`, `cookbooks` lists each one's `name` and `status`: `updated` with its `recipes`, `unchanged`, `skipped` with a `reason`, or `failed` with an `error`.

### `barn cookbook rm`

Deletes a cookbook.

```text
barn cookbook rm [-f] <name>
```

Without `-f`, it refuses a cookbook while something uses one of its recipes: your config's `recipes`, another recipe's `includes`, or a task *to do* or *in progress* that picked it with `--recipe`.

It deletes the folder with any edits in it, or only the link for a link. With `--json`, it prints `removed` and `path`, and `link` for a link.

### `barn completion`

Prints a tab-completion script.

```text
barn completion fish|zsh
```

Put it [where your shell looks](../install.md#set-up-tab-completion). The script asks `barn` on every Tab, so it stays right when Barn or your config changes. With `--json`, the script is in `script` and the shell in `shell`.

Tab completes:

- commands and their options, each with its help line.
- a `<task>`: the tasks in the statuses the command takes, such as *to do* for `barn start`.
- accounts, installed recipes and cookbooks, event kinds, the `--var` keys the config and recipes declare, and the values of `--status` and `--priority`.
- the sessions of the task before it, for `--session`.
- folders for `--folder`, and files for `--config` and after `--` on `start`, `switch`, `reopen` and `new --start`.

Tab only reads files: it runs no harness or handler, and changes nothing.
