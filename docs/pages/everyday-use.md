# Everyday use

How to use Barn day to day, task by task. Every command is in the [command reference](reference/cli.md), and `barn <command> --help` lists a command's options.

Every command exits 0 on success, 1 on an error (`barn: E### <message>` on stderr, explained in [Errors](reference/errors.md)) and 2 on bad arguments. Where a command takes a `<task>`, a unique start of its name is enough, so `barn start fix` finds `fix-login`. `barn rm` is the exception and takes the exact name.

## Capture

```sh
barn new fix-login "Fix the login redirect loop" --priority high
```

This creates `todo/fix-login/` in [your tasks folder](install.md#where-barn-keeps-things), with a `TASK.md` written from your text and flags, and an empty `refs/`. `--from <link>` keeps a link the task came from, such as an issue. `--type`, `--priority` and `--due YYYY-MM-DD` fill those fields.

Put the text in quotes, as one argument. Leave the name out and Barn names the task from its text, up to six words: `barn new "write the release notes"` creates `write-the-release-notes`. Add `--start` to start it at once.

- `barn list` (or `barn ls`) lists what's to do and in progress, by status, priority, due date, then creation. `--all` adds done, `--status todo` shows one status. A task whose `depends_on` isn't done yet shows what it's waiting on, and a name no task has shows as `<name> (missing)`.
- `barn show <task>` prints the task's `TASK.md`, with its status, account, folder, sessions and the recipes in effect.
- `barn cd <task>` prints its folder, for `cd "$(barn cd fix-login)"`.
- `barn validate` checks each `TASK.md` in to do and in progress, as `barn list` lists them. `--all` adds done, `--status done` checks one folder, and `barn validate <task>` checks one task.
- `barn rm <task>` deletes a task that isn't in progress. It refuses one that other tasks depend on, unless `-f`.

## Start

```sh
barn start fix-login --account claude-code:work
```

The task moves to in progress and starts as the harness's own background session on that account, then Barn opens the session in this terminal.

- Without `--account`, Barn uses `default_account` from your config.
- `--folder <folder>` starts the session in another folder, such as the repo the task is about.
- `--no-open` starts it without opening it.
- Anything after `--` goes to the harness as extra args: `barn start fix-login -- --model opus`.

An account is written `harness:name`, such as `claude-code:work`, `codex:work` or `grok:work`.

## The dashboard

```sh
barn
```

The dashboard has four parts:

- **In progress**: each task, its account, its folder and how long it has run, longest first.
- **To do**: each task with its priority, due date and what it's waiting on, marking a name no task has as `(missing)`.
- **Done**: the last few (`recent_done` in your config, 5 by default).
- **Accounts**: each account, whether it's signed in, its usage with when it resets, and `at limit` when it's at one. Usage has a column for each window the accounts report, such as `5-hour`, `Weekly` or Codex's `Spend limit`, and an account without that window shows `-`.

`barn status` is the same. `barn accounts` shows the accounts alone, with the same usage columns, each harness's version and a `Note` column: `at limit`, or why the account can't run tasks, such as `not installed`. `--refresh` reads usage again instead of using the cached read.

## Attach

```sh
barn attach fix-login
```

This opens the task's current session in this terminal, with the harness's own resume command. Leave it the harness's way. The session keeps running.

## Switch accounts

```sh
barn switch fix-login claude-code:personal
```

Barn stops the current session where the harness can, then starts a new one on the other account, in the same folder, with the prompt "Do the task in TASK.md at `<path>`. Continue where the last session stopped." The task stays in progress. You can switch across harnesses too, as in `barn switch fix-login codex:work`.

!!! note
    A second Claude Code account must trust your tasks folder first, or Claude Code refuses the switch with `E014`. See [Folder trust](install.md#folder-trust-for-claude-code).

## Finish

```sh
barn finish fix-login
```

The task moves to done, and Barn stops its session where the harness can. `--keep-session` leaves the session running. Barn says which happened:

```text
Finished fix-login; session 46457969 stopped.
Finished fix-login. Session 46457969 on claude-code:work is still running.
```

If you set a `finish` step (such as a check that the branch is pushed) and it fails, the finish stops there. `--force` finishes anyway.

## Reopen

```sh
barn reopen fix-login
```

The task moves back from done to in progress. Barn resumes the last session with the handoff prompt where the harness can, or starts a new one. `--fresh` always starts a new one.

## Reset

```sh
barn reset fix-login
```

The task moves from in progress back to to do, and Barn stops its session as `barn finish` does, unless `--keep-session`.

## Limits and `barn watch`

Barn reads each account's usage and limits, and the dashboard shows them. Claude Code and Codex report them, but Grok Build's usage shows as `unknown`. `usage = "off"` under `[harness.<harness>]` turns the read off, and `usage_every` (15 minutes by default) sets how long a read is reused. A read is reused for only 2 minutes when a window would reach its limit within 30 minutes at its pace. The dashboard, `barn accounts` and `barn watch` share it.

To move tasks off an account when it hits a limit, set the `on_limit` step:

```toml
[steps]
on_limit = { switch_to = "claude-code:personal" }
```

Each task in progress on the limited account runs its own `on_limit`, from your config or any [recipe](recipes.md) it gets. A task with none stays where it is.

Something to do once per limit, such as a notification, belongs in an [`[events]` handler](#events-and-handlers) on `harness.limit`.

Barn starts `barn watch` on its own while a task in progress has an `on_limit`. It runs in the background, with its output in `watch.log` in the state folder. `[watch] auto = false` turns that off.

The one Barn starts stops once no task in progress has an `on_limit`, even if other tasks are still in progress. You can still run `barn watch` yourself, one at a time. One you start yourself runs until you stop it.

A running `barn watch` keeps the config it started with. A change to your config waits for the next one.

`barn watch` reads each account's usage every 15 minutes (`usage_every`), or every 2 minutes near a limit. It reuses a read the dashboard or `barn accounts` just made. It checks whether a read is due every 60 seconds (`[watch] every`, or `--every 5m`). On a limit, it logs a `harness.limit` event, then runs the `on_limit` of each task on the account. Without one, a limit is only logged. `barn watch --once` polls once and stops.

## Events and handlers

Every change, such as a task started, switched or finished, or a limit hit, is logged to `events.jsonl` in the state folder.

```sh
barn events --tail 50                           # the last 50 (20 by default), newest last
barn events --since 2h                          # all of the last two hours; or 30m, 3d
barn events --since 2026-12-20 --until 2026-12-21T09:00
barn events --kind task.finished --task fix-login
barn events --follow                            # keep printing new events as they come
barn events --tail 0 --follow                   # only the new ones
```

To act on an event, add a handler under `[events]`, keyed by its kind, or `"*"` for all:

```toml
[events]
"task.finished" = { shell = '~/.config/barn/log-done.sh "$BARN_TASK"' }
```

A handler is a table: `{ shell = "…" }` runs a shell command, and `{ prompt = "…" }` a prompt, as a background session:

```toml
[events]
"task.finished" = { prompt = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", account = "claude-code:work" }
```

A shell handler gets the event as JSON on stdin, and the run's values as `BARN_` variables, such as `BARN_TASK` (see [Steps](#steps)). Handlers run after the command's change is made. A failing one is logged as `barn.handler_failed`, with a warning, and never fails the command. [Events](reference/events.md) lists every kind.

## Steps

Each opinionated part of a command is a *step* with a plain default, and a handler under `[steps]` replaces it:

| Step | When | Default |
|---|---|---|
| `intake` | `barn new` | Writes `TASK.md` from the command's text and flags |
| `queue` | `barn start`, before anything changes | Start now. A handler that exits non-zero refuses the start |
| `choose` | `barn start` without `--account` | `default_account` |
| `setup` | `barn start` | `--folder`, else the task's `folder` key, else the task folder |
| `prompt` | `barn start` | "Do the task in TASK.md at `<path>`." |
| `open` | After a launch, unless `--no-open` or `--json` | Runs the harness's attach command in this terminal |
| `handoff` | `switch`, `reopen` | The prompt, plus "Continue where the last session stopped." |
| `on_limit` | A `harness.limit` in `barn watch`, once for each task in progress on the limited account | Nothing |
| `finish` | `barn finish` | Nothing. A handler that exits non-zero stops the finish unless `--force` |

`choose` and `setup` take their shell handler's output, trimmed, and `prompt` and `handoff` a [message](#your-own-prompt). An empty answer falls back to the default. A prompt handler gives no answer, so these steps refuse one with `E005`, and so do `queue` and `finish`, which answer with the handler's exit status. A wrap-up prompt goes on the `task.finished` event instead. For example, to open every session in a new tmux window:

```toml
[steps]
open = { shell = 'tmux new-window "$BARN_ATTACH"' }
```

Every value has one name, such as `BARN_TASK`, `BARN_TASK_PATH`, `BARN_SESSION`, or `BARN_VAR_TICKET` for `--var ticket=…`. [Values](reference/config.md#values) lists them all. A shell handler runs as written and gets them as variables: quote them, as in `"$BARN_TASK"`, and the shell never reads a value as code. In a prompt, Barn fills in `$BARN_TASK` itself. Any other `$NAME` stays as written, and `$$` is a literal `$`. To bundle handlers and share them, write a [recipe](recipes.md).

### Your own prompt

`prompt` and `handoff` set what the session is told, as a table: a `skill` to start with, and the text after it, from `text`, a `file` or a `shell` command's output:

```toml
[steps]
prompt = { skill = "/work-on-task", text = "$BARN_TASK_PATH" }
handoff = { file = "~/prompts/handoff.md" }
```

Here `barn start` sends `/work-on-task`, a space, then the task's folder, and a switch sends the file's contents. `skill` alone works too, and so does a text source alone, but only one of the three. `text` and the `file` path take [values](reference/config.md#values), such as `$BARN_TASK`. What's inside the file is sent as written. With no skill and an empty text, Barn uses its own prompt. [Messages](reference/config.md#messages) has the details.

## Harness args

To give a harness extra arguments on every session Barn launches on it, list them as `args`:

```toml
[harness.claude-code]
args = ["--model", "opus"]
```

A recipe can add its own under `[harness.<h>]` for the task's sessions, a prompt handler takes `args` for its session, and `barn start fix-login -- --model haiku` adds some for one launch. They come in that order, after the config's. At launch, `$NAME` or `${NAME}` in an item is filled in: `$BARN_TASK`, `$BARN_TASK_PATH` and `$BARN_ACCOUNT` from the launch, `$BARN_RECIPE` and `$BARN_INPUT_<NAME>` in a recipe, any other name from Barn's environment, such as `$HOME`. An unset name and Barn's other values, `$BARN_VAR_<KEY>` included, stay as written. There's no shell, so each item stays one argument. Args show in the process list to other users on the machine, so keep secrets out of them. [Args](reference/config.md#args) has the details.

## Agent use through `--json`

Any agent, script or tool can drive Barn. How it reaches Barn, from a terminal, a phone or a scheduled job, is your own setup. Barn needs nothing for it.

- Every command takes `--json`, before or after the command name, and prints one JSON object with `"api_version": 1`, errors included: `{"api_version": 1, "error": {"code": "E001", "message": "…"}}`. `barn events --follow` is the one exception: it prints one JSON event per line.
- `barn start`, `barn switch` and `barn reopen` with `--json` skip the `open` step, so they open nothing.
- `barn attach --json` prints the attach command as an argument list instead of attaching.

```sh
barn status --json | jq '.in_progress[].name'
barn new "triage the flaky test" --start --no-open --json
```
