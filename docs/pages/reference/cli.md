# CLI

`barn --help` lists the commands, each with a one-line summary, and `barn <command> --help` prints a command's options. For `start`, `switch`, `reopen` and `new` it also shows `[-- <args>]`, the args passed to the harness.

`barn` with no command is `barn status`.

## How commands behave

### Global options

| Option | Does |
|---|---|
| `--json` | Prints one JSON object with `"api_version": 1` |
| `--config <file>` | Reads that file as [your config](files.md) (else `BARN_CONFIG`, then the default path) |

Both go before or after the command, and options may come before or after a command's arguments. `barn events --follow --json` and `barn watch --json` print one JSON event per line instead.

### `account` in `--json`

On a task and an event, `account` is `harness:account`, such as `claude-code:work`, the form that `--account` and `barn switch` take. A session, in `sessions` of `barn show --json`, has the two apart: `"harness": "claude-code"` and `"account": "work"`.

### Exit codes

| Code | Meaning |
|---|---|
| 0 | Success |
| 1 | An error, as `barn: E### <message>` on stderr. [Errors](errors.md) explains each |
| 2 | Bad arguments |
| 130 | Escape or Ctrl-C in the [picker](#picking) |

### Task names

A `<task>` is a task's name or a unique start of one, except for `barn rm`, which takes the exact name.

### Picking

When you leave out a required `<task>`, `barn switch`'s account or `barn recipe show`'s name, Barn opens [fzf](https://github.com/junegunn/fzf) over the values that [Tab](#barn-completion) offers there and uses the one you choose, as if you typed it.

- `barn switch` alone asks for the task, then the account. A task shows its `barn show` beside the list.
- It needs `fzf` on your `PATH` and a terminal on stdin and stderr, and never opens with `--json`. Otherwise a missing argument is a bad argument, exit 2. stdout may be captured, as in `cd "$(barn cd)"`.
- Barn asks even when there's one value. Escape or Ctrl-C prints nothing and exits 130.
- With nothing to pick, Barn says so on stderr, as in `No tasks in progress.`, and exits 1.

### Opening

Commands that launch a session open it afterwards (the `open` step), unless `--no-open`. `--json` skips it too, so the output stays one JSON object.

### Harness args

`start`, `switch`, `reopen` and `new --start` pass anything after `--` to the harness, as in `barn start fix-login -- --model opus`, after the config's and the recipes' `[harness.<h>] args` (see [Args](config/accounts.md#args)).

Other commands refuse args after `--`, and a flag Barn sets itself, such as Claude Code's `--resume`, is a bad argument.

### Bold and dim

On a terminal, the dashboard's titles are bold, and the header rows of its tables, `barn list` and `barn accounts` are dim. Output is plain text when it's piped or redirected, with `--json`, when [`NO_COLOR`](https://no-color.org) is set and not empty, or when `TERM` is `dumb`.

## Recipes and vars

These options work on `new`, `start`, `switch`, `reopen`, `finish` and `reset`:

| Option | Does |
|---|---|
| `--recipe <name>` (repeatable) | Picks a recipe, whatever its `when` says. Remembered from `new` and `start` until the task is done. On the other commands, for that command only. An unknown name is `E005` |
| `--no-recipe <name>` (repeatable) | Drops a recipe wherever it comes from, a default, an include or a remembered pick, with its own includes. Remembered the same way. A drop on a later command removes an earlier pick. Within one command, `--recipe x --no-recipe x` keeps the pick |
| `--var KEY=VALUE` (repeatable) | Gives the command's handlers the value: `$BARN_VAR_KEY` in a shell command, a prompt or a message ([Values](config/values.md)), and a `vars` object in the JSON. The last value wins for a repeated key. Never remembered or written to a file. `KEY` is lowercase letters, digits and `_` |

## Tasks

[`TASK.md`](files.md#taskmd) lists the keys of a task's file.

### `barn new`

```text
barn new <name> ["<text>"] [--from LINK] [--type T] [--priority P] [--due YYYY-MM-DD] [--start [--account H:A] [--folder DIR] [--no-open]]
```

Runs the `intake` step, which creates `<name>/` in your tasks folder, with a `TASK.md`. A name is lowercase letters, digits and dashes, starts with a letter or digit, is at most 64 characters, and isn't `todo`, `in-progress` or `done`. The text is one argument, in quotes. More words are a bad argument, never joined.

- `--from` keeps a link the task came from.
- `--type` is any text, such as `coding` (`other` by default).
- `--priority` is `low`, `medium` (the default) or `high`.
- `--start` starts the task in the same command and allows `start`'s `--account`, `--folder` and `--no-open`.

When the first argument isn't a valid name but holds two or more words, as in `barn new "fix the typo in README"`, the built-in intake names the task from its text: up to six lowercase words joined by `-`, at most 40 characters, with accents removed (`é` becomes `e`). It adds `-2`, `-3` when the name is taken, and says so: `Created fix-the-typo-in-readme-2 (fix-the-typo-in-readme is taken).`. A single word that isn't a valid name is `E011`.

Event: `task.created`.

### `barn list` (`barn ls`)

```text
barn list [--all] [--status todo|in-progress|done]
```

Lists *to do* and *in progress*. `--all` adds *done*, and `--status` shows one status. Sorted by status, priority, due date, then creation. A task without `created` comes after the dated ones.

A task whose `depends_on` isn't done shows what it's waiting on, and a name no task has shows as `<name> (missing)`. With `--json`, each task's `missing` lists those names, empty when there are none. `barn status --json` gives each `todo` entry the same `missing`.

### `barn show`

```text
barn show <task>
```

Prints the task's `TASK.md`, plus its status, account, folder, time since start, sessions, and the recipes in effect, each with its reason: `default`, `when: <key>`, `picked`, `dropped` or `included by <name>`.

### `barn cd`

```text
barn cd <task>
```

Prints the task's folder, for `cd "$(barn cd fix-login)"`. On a terminal, control characters show as `?`. Piped, it prints the raw path. With [a small shell function](../install.md#change-folder-with-barn-cd), it changes the folder itself.

### `barn validate`

```text
barn validate [<task> | --all | --status todo|in-progress|done]
```

Checks each `TASK.md` in *to do* and *in progress*, as `barn list` lists them. `--status` checks one folder and `--all` every one. A task name checks that task, in any folder, and takes neither option. `barn doctor` checks every `TASK.md`.

Exits 1 on any error. With no problems it says what it checked: `All tasks in to do and in progress are valid.`, or `<task> is valid.`

These are warnings:

- a `depends_on` that names the task itself (`depends_on names this task`) or makes a cycle through other tasks (`depends_on makes a cycle: a → b → a`).
- a key a typo away from one Barn reads: `unknown key prioirty (did you mean priority?)`. Any other key Barn doesn't read is yours and never flagged.

### `barn rm`

```text
barn rm <task> [-f]
```

Deletes a task from *to do* or *done*. It takes the exact name, and refuses a task *in progress* (`E004`) or one whose `.barn.json` it can't read (`E011`). It refuses one that others depend on (`E012`) unless `-f`.

Event: `task.removed`.

## Sessions

| Command | Status change | Event |
|---|---|---|
| [`barn start`](#barn-start) | *to do* → *in progress* | `task.started` |
| [`barn attach`](#barn-attach) | none | |
| [`barn switch`](#barn-switch) | stays *in progress* | `task.switched` |
| [`barn finish`](#barn-finish) | *in progress* → *done* | `task.finished` |
| [`barn reopen`](#barn-reopen) | *done* → *in progress* | `task.reopened` |
| [`barn reset`](#barn-reset) | *in progress* → *to do* | `task.reset` |

### `barn start`

```text
barn start <task> [--account H:A] [--folder DIR] [--no-open] [-- <args>]
```

Runs the steps `queue`, `choose` (without `--account`), `setup` and `prompt`, launches the session, then runs `open`. `--folder` sets the session's folder, over the `setup` step.

### `barn attach`

```text
barn attach <task>
```

Runs the current session's attach command in this terminal. With `--json` it prints `{"api_version": 1, "task": {…}, "attach": [ … ]}`, where `attach` is the argument list it would run, and doesn't attach. A task that was never started is `E013`, as is a session id in `.barn.json` that isn't one of the harness's.

### `barn switch`

```text
barn switch <task> <account> [--no-open] [-- <args>]
```

Runs `handoff`, stops the current session if the harness can, and launches on the account, written `harness:account`, in the same folder. When that folder is gone, it runs `setup` first, as `reopen` does.

### `barn finish`

```text
barn finish <task> [--force] [--keep-session]
```

Runs the `finish` step (a non-zero exit stops the finish unless `--force`), stops the current session where the harness can unless `--keep-session`, then marks the task *done*.

Prints `Finished <task>; session <id> stopped.`, or `Finished <task>. Session <id> on <H:A> is still running.` when the session was kept or couldn't be stopped. A harness that can't stop sessions gives a `barn: warning: E010 …` and the finish goes on.

### `barn reopen`

```text
barn reopen <task> [--fresh] [--no-open] [-- <args>]
```

Resumes the last session with the handoff prompt where the harness can. Else, or with `--fresh`, it starts a new one. Runs `setup` again if the stored folder is gone.

### `barn reset`

```text
barn reset <task> [--keep-session]
```

Stops the current session as `finish` does, unless `--keep-session`, and puts the task back in *to do*.

Prints `Reset <task>; session <id> stopped.`, `Reset <task>. Session <id> on <H:A> is still running.`, or `Reset <task>.` with no session.

## Overview and accounts

### `barn status` (`barn`)

```text
barn status
```

Prints the dashboard. Each section is a title, then its table, or a line such as `Nothing in progress.`, indented two spaces:

| Section | Shows |
|---|---|
| *In progress* | Each task, its account, its folder and how long it has run, longest first |
| *To do* | Each task with its priority, due date and what it's waiting on, with `(missing)` after a name no task has |
| *Done* | The last few: `recent_done` in your config, 5 by default |
| Accounts | Each account, whether it's signed in, its [usage](#usage-columns), and `at limit` under `Limit` when it's at one |

On a terminal, each table fits the terminal's width, indent included: `COLUMNS` when it's a positive number, else the terminal's own size, else 80.

- A table that's too wide has its cells cut with `…`: first the Folder column, from the start of the path (`…/barn/feature1`), then Waiting on, from the end (`fix-the-login-…`).
- Widths are terminal columns, so a wide character such as 日 counts two. No cell gets shorter than 8 columns or its header.
- Task and the other columns, and the headers, are never cut. A table that still doesn't fit wraps.
- Piped or redirected output and `--json` are never cut.

### `barn accounts`

```text
barn accounts [--refresh]
```

Prints each account: installed, signed in, the harness's version, usage and limits. `--refresh` reads usage now instead of using the cache.

The last column, `Note`, shows `at limit`, or why an account can't run tasks: `not installed`, `not signed in` or `can't tell if signed in`. `--json` has the probe's full `detail`.

### Usage columns

The Accounts table of the dashboard and `barn accounts` have one column per window that the listed accounts report, its first letter a capital (`5-hour`, `Weekly`, `Spend limit`). The shortest window comes first, and one with no length, such as a spend limit, last.

| Cell | Means |
|---|---|
| A percent and a time | How much is used, and when the window resets |
| `-` | The account reports usage, but not that window |
| `unknown` | Its usage couldn't be read |

When no account reports a window, there's a single `Usage` column of `unknown`.

Usage percentages in text (the dashboard, `barn accounts`, `barn events` and `barn watch`) round down, so 99.6% reads `99%` and only a window at its limit reads `100%`. `--json` keeps the exact number.

### `barn events`

```text
barn events [--tail N] [--since WHEN] [--until WHEN] [--kind K] [--task T] [--follow]
```

Prints [the event log](events.md), newest last.

- `--tail N` prints the last N: 20 by default, and 0 or more.
- `--since WHEN` prints the events from then on, and `--until WHEN` the ones before then. With either, there's no limit of 20 unless you give `--tail`. `--since` includes its moment, and `--until` stops just before it, so `--since 2026-12-20 --until 2026-12-21` is all of December 20.
- `--kind K` prints the events of one kind.
- `--task T` looks for a current task's exact name, then an exact name in the log, such as a removed task's, then a unique prefix of a current task (`E002` when several match). A name that matches none shows nothing. `--follow` looks once, at the start, and waits for a name that matches none.
- `--follow` prints those events, then new ones as they come, one JSON object per line with `--json`. `--tail 0 --follow` prints only new ones. `--until` doesn't go with `--follow`.

`WHEN` is a [duration](config/index.md#durations), meaning that long ago (`30m`, `3d`, `2h40m`), or a time:

| Form | Means |
|---|---|
| `2026-12-20` | That day's midnight |
| `2026-12-20T14:30` or `2026-12-20T14:30:15` | That time. A space works instead of the `T` if you quote it |
| `2026-12-21T16:14:30.807341+01:00`, or with `Z` for UTC | A full timestamp, as `--json` prints in `at` |

With no zone, a time is local. Dates with the month or the day first, such as `12-20-2026`, aren't taken, and a bare number is seconds ago. One of 1000000000 or more looks like an epoch time, such as `date +%s` prints, and is a bad argument (exit 2): give a timestamp, or a duration with a unit.

```sh
barn events --since 2h
barn events --since 2026-12-20 --until 2026-12-21    # all of December 20
barn events --since 1h --follow
```

### `barn watch`

```text
barn watch [--once] [--every DURATION]
```

Polls each account's harness for events such as `harness.limit` once per `usage_every`, or every 2 minutes near a limit, logs them and runs their handlers, then the `on_limit` of each task *in progress* on a limited account. It runs until you stop it.

- `--once` polls once and stops.
- `--json` prints one JSON event per line, like `barn events --follow`. With `--once`, it prints one JSON object, with the events under `events`.
- `--every` sets how often it checks whether a poll is due: a [duration](config/index.md#durations), `[watch] every` by default, or 60 s.

Only one runs at a time: another, with `--once` too, is `E016`, which names the process that runs and its log. Barn also [starts it on its own](config/watch.md#watch), and that one stops after a pass that finds no task *in progress* with an `on_limit`.

## Setup

### `barn init`

```text
barn init [--force]
```

Writes a starter config, with a `claude-code:default` account at `~/.claude` when `claude` is on your `PATH`, and starts it with a `#:schema` line. Writes the JSON Schemas `config.schema.json` and `recipe.schema.json` next to it, and makes your tasks folder.

When a config exists, it keeps it: it refreshes the two schema files, makes the tasks folder if it's missing, and says so. `--force` overwrites an existing config.

`--json` gives `config`, `tasks_dir` and `wrote`, the paths of the files it wrote.

### `barn doctor`

```text
barn doctor
```

Each line starts with `ok` or `fail`, and it exits 1 on any `fail`. A warning goes to stderr as `barn: warning: …` and doesn't change the exit code. [What Barn checks](config/checks.md) lists the failures and warnings.

It checks:

- your config, your tasks folder and each account (installed and signed in).
- the handlers: a path must exist and be executable, and a bare command be on `PATH`, after expanding `$VAR` and a recipe's `BARN_RECIPE` and `BARN_INPUT_<NAME>`, which must be in double quotes when the value holds a space or a `*`, `?` or `[`. Shell builtins, assignments and compound commands aren't checked.
- that a message's `file` exists, unless its path has a value known only when a task runs.
- each recipe: its folder, `recipe.toml`, its scripts, its `when`, and no list on a step that answers.
- each listed recipe's inputs and accounts, with its includes.
- every `TASK.md`.

### `barn config`

```text
barn config [--path] [--edit] [--schema]
```

Prints the effective config, as valid TOML you could paste back, followed by every recipe and cookbook recipe with its description and `when`, as comments. Each path is as Barn uses it, after `~` and `$VAR` expansion, shown with `~` for your home folder.

- `--path` prints the config file's path.
- `--edit` opens it in `$EDITOR`.
- `--schema` prints the [JSON Schema](config/index.md#schemas) of `config.toml`, without reading your config. With `--json` it's under `schema`.

### `barn recipe show`

```text
barn recipe show <name>
```

Prints a recipe as it would run, and runs nothing. The name may be a cookbook recipe, such as `alice/daily`. An unknown name or a bad recipe is `E005`. It prints:

- its description and folder, and its `when` (`always` if none).
- its includes, as a tree in the order they apply.
- each input with its value and source (`yours`, `default` or `missing`).
- its `[harness.<h>] args` as written, one line per harness (`--json`: `args`, `{}` when there are none).
- every step and event handler: prompts, messages, `account` and `switch_to` with `$BARN_RECIPE` and the inputs filled in (a `$` in one shows as `$$`), and shell commands as written. A run's values, such as `$BARN_TASK`, stay as they are.

### `barn recipe schema`

```text
barn recipe schema
```

Prints the JSON Schema of `recipe.toml`, as `barn config --schema` does for the config.

### `barn completion`

```text
barn completion fish|zsh
```

Prints the shell's tab completion script, to [put where your shell looks](../install.md#set-up-tab-completion). The script asks `barn` itself on every Tab, so it stays right when Barn or your config changes. With `--json`, the script is in `script` and the shell in `shell`.

Tab completes:

- commands and their options, each with its help line. Options show once the word starts with `-`, and one you gave isn't offered again unless it's repeatable.
- a `<task>`: the tasks in the statuses that the command takes, so `barn start` offers *to do*, `barn finish` *in progress* and `barn reopen` *done*. `barn attach` offers the ones *in progress*.
- accounts, installed recipes, event kinds and the values of `--status` and `--priority`, also after `=`, as in `--status=`.
- folders for `--folder`, and files for `--config`, and after `--` on the commands that take harness args: `start`, `switch`, `reopen` and `new --start`.

It reads the config that the command would: the `--config` earlier on the line, with `~` and exported `$VAR`s expanded, then `BARN_CONFIG`, then the default. When that config is broken, commands and options still complete. It only reads files: it runs no harness or handler, and changes nothing.
