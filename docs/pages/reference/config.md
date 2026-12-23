# Configuration

Barn's settings are in one TOML file, [your config](files.md#your-config), and every key is optional. `barn config` prints the effective values, `barn config --edit` opens the file, and `barn doctor` checks it.

A path starting with `~/` means your home folder, and a `$VAR` or `${VAR}` in a path is expanded. One that isn't set stays as written.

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

Barn has a JSON Schema for `config.toml` and one for `recipe.toml`. An editor that reads them [checks each file as you type](../install.md#check-your-config-as-you-type).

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
| `state_dir` | `$XDG_STATE_HOME/barn`, else `~/.local/state/barn` | [The state folder](files.md#the-state-folder), with the event log and `barn watch`'s files |
| `cache_dir` | `$XDG_CACHE_HOME/barn`, else `~/.cache/barn` | [The cache folder](files.md#the-cache-folder), with each account's last usage read |
| `default_account` | none, but `barn init` sets it | The account `barn start` uses without `--account`, as `harness:account`. A [prompt handler](#handlers) with no account or task to go by uses it too |
| `recent_done` | `5` | How many done tasks the dashboard shows |
| `recipes` | `[]` | The default recipes, in order, such as `["repo-folder"]`. Each applies to a task when it has no `when` or its `when` matches. A recipe not listed applies only when picked |
| `recipes_dir` | `recipes/` next to the config | Your recipes folder, one folder per recipe |
| `cookbooks_dir` | `cookbooks/` next to the config | Your cookbooks folder, one folder per cookbook |

## `[accounts.<harness>]`

One line per account: `<name> = "<folder>"`, the folder that account signs in with. The harness is `claude-code`, `codex`, `grok` or `fake`. Any other is `E005`.

The name becomes part of a cache file's name, so an empty name, `.`, `..`, or one with a `/`, a `\` or a NUL character is `E005`. Quote a name that has a `.` in it, as in `"team.a" = "~/.claude-team"`.

| Harness | The folder is | The harness's own default |
|---|---|---|
| `claude-code` | Its `CLAUDE_CONFIG_DIR` | `~/.claude` |
| `codex` | Its `CODEX_HOME` | `~/.codex` |
| `grok` | Its `GROK_HOME` | `~/.grok` |
| `fake` | A folder of the stand-in harness, for trying Barn and for tests | |

```toml
[accounts.codex]
work = "~/.codex"

[accounts.grok]
work = "~/.grok"
```

Barn runs every harness command with that variable set to the folder, so each account keeps its own sign-in. An empty folder shows as signed out. `barn doctor` reports a harness Barn doesn't know as `no harness named <h>`.

## `[harness.<harness>]`

| Key | Default | Meaning |
|---|---|---|
| `usage` | `"probe"` | `"probe"` or `"off"`. Any other value is `E005`. `"probe"` reads the account's usage and limits. `"off"` doesn't, and with it `barn watch` raises no `harness.limit`. Claude Code and Codex report usage. Grok Build's shows as `unknown` whatever this says. Codex's is read through `codex app-server`, with no model call |
| `usage_every` | `"15m"` | How long a [usage read](#usage-reads) is reused, and how often `barn watch` polls each account. A [duration](#durations). A bad one is `E005` |
| `args` | `[]` | A list of strings, the harness's command-line arguments for every session Barn launches on it: a task's, and a prompt handler's. They come first, before a recipe's `args`, then the command's own `-- <args>` or the prompt handler's `args`. See [Args](#args). `options` here is `E005`: it was renamed `args` |
| `dir` | `<cache>/harness/fake` | `fake` only: its sessions folder, a string. `BARN_FAKE_DIR` wins over it |

The harness is `claude-code`, `codex`, `grok` or `fake`. A table for any other is `E005`, and so is any other key.

### Usage reads

- The dashboard, `barn accounts` and `barn watch` share each account's read. It's reused for `usage_every`, even one that gave nothing. `barn watch` picks up a newer read at its next check.
- A read is reused for 2 minutes instead, or for `usage_every` if that's shorter, when a window would reach its limit within 30 minutes at its pace.
- The pace is the faster of its rise since the previous read and its average since the window started. A window with no length or no reset time has no average, so on its first read it counts from 90%.
- An account found not installed or not signed in is checked again each time.

## `[steps]`

`<step> = <handler>` replaces that step's default. `false` means Barn's own default. A handler is always a [table](#handlers), and `prompt` and `handoff` take a [message](#messages) instead.

### The nine steps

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

| Steps | Take | A list |
|---|---|---|
| `intake`, `choose`, `setup`, `on_limit` | One handler | `E005` |
| `prompt`, `handoff` | One message | `E005` |
| `queue`, `open`, `finish` | A handler, or a list of them, run in order | Yes |

After `finish`, Barn stops the session unless `--keep-session`.

There's no `options` step: `options` under `[steps]`, in the config or a recipe, is `E005`. Put a harness's arguments in `args` under `[harness.<h>]`.

## `[events]`

`"<kind>" = <handler>`, or a list `[<handler>, …]`, runs those handlers after a command's change, for every event of that kind. `"*"` gets every kind. One handler needs no list. [Events](events.md) lists the kinds. A `task.` or `barn.` kind that isn't one of them, such as `task.finsihed`, is `E005`. Any other prefix is open, and `barn doctor` warns when no harness raises the kind.

## `[recipe."<name>"]`

One table per recipe, setting its inputs as strings:

```toml
[recipe.repo-folder]
root = "~/src"

[recipe."alice/auto-switch"]
to = "claude-code:personal"
```

A cookbook recipe's name has a `/`, so quote it. A key the recipe doesn't declare under its `[inputs]` is `E005` when that recipe loads.

## `[watch]`

| Key | Default | Meaning |
|---|---|---|
| `every` | `"60s"` | How often `barn watch` checks whether an account's poll is due. A [duration](#durations). Each account is polled once per `usage_every`, or every 2 minutes near a limit |
| `auto` | `true` | Whether Barn starts `barn watch` in the background. It does when a command leaves a task in progress, any task in progress has an `on_limit`, from the config or its own recipes, and none is running. That one stops once no task with an `on_limit` is in progress. `false` never starts one. Any value but `true` or `false` is `E005` |

Any other key is `E005`. A running `barn watch` keeps the config it started with.

## Durations

`usage_every`, `[watch] every`, `barn watch --every`, and `barn events --since` and `--until` all take the same durations:

| Form | Examples |
|---|---|
| One unit, `d`, `h`, `m` or `s`, with a decimal if you like | `20s`, `30m`, `1.5h`, `3d` |
| Several units, largest first, each at most once, in whole numbers | `2h40m50s`, `1d6h` |
| Several units with the last one left out: it's the next smaller one | `3h40` is `3h40m`, `2h40m50` is `2h40m50s`, `1d6` is `1d6h` |
| A bare number, which is seconds | `90` |

A duration must be more than 0 and at most about 292 years, and a day is 24 hours. It holds only digits, a decimal point and units: no space, `_`, sign or exponent, so `"30 m"`, `"1_000"`, `"+5s"` and `"1e3"` are refused. Anything else is `E005` in the config, and a bad argument (exit 2) on the command line.

## Handlers

A handler is a table in one of three forms. A plain string isn't one: `"cmd"` is `E005`, which says to write `{ shell = "cmd" }`.

| Form | Runs |
|---|---|
| `{ shell = "cmd" }` | A shell command (`sh -c`), run as written in the task folder, with the event as JSON on stdin |
| `{ prompt = "…", session = "new", account = "H:A", args = ["--model", "haiku"] }` | The prompt, in a background session, with its [values](#values) filled in. Only `prompt` is required. See [Prompt handlers](#prompt-handlers) |
| `{ switch_to = "H:A" }` | Built in. `on_limit` only: moves the task to `H:A` |

A handler gets the run's [values](#values), such as the task's name.

### Answers

- A step that answers takes its shell handler's stdout, trimmed: `choose` a `harness:account`, `setup` a folder.
- `prompt` and `handoff` answer with their [message](#messages).
- An empty answer falls back to the default, or to [the layer before](../explanation.md#how-layers-combine).
- An `intake` handler writes `TASK.md` itself.
- `queue` and `finish` answer with the handler's exit status.

### Timeouts

600 seconds for a step handler, 60 seconds for an event handler. A step handler that fails or times out is `E009`. An event handler that fails is logged as `barn.handler_failed` and never fails the command.

### Prompt handlers

| Key | Meaning |
|---|---|
| `prompt` | The prompt. Required |
| `session` | [Which session](#a-prompt-handlers-session): `"new"` (the default), `"task"` or `"fork"` |
| `account` | The account a new session runs on. Without it, that's the task's current account. It's `default_account` for `on_limit`, whose task is on the account at its limit, and when there's no task or the task has no account |
| `args` | A list of strings, for that session only, after the harness's own `[harness.<h>] args`. `args` on any other form is a bad handler (`E005`) |

A prompt handler gives no answer or exit status, so `choose`, `setup`, `prompt`, `handoff`, `queue` and `finish` refuse it with `E005`. Events and the other steps take it.

### A prompt handler's session

| `session` | Where the prompt goes |
|---|---|
| `"new"` | A new background session in the task's folder. The default |
| `"task"` | The task's current session. One that has stopped continues. When it can't continue in place, it forks instead. That happens while it's running, or after `barn finish` has moved the task's folder |
| `"fork"` | A copy of the task's current session. The session itself is untouched |

- `"task"` and `"fork"` run in the session's folder, on the task's account, since the session lives there. `account` with either is `E005`.
- They need a task with a session. `intake`, `task.created`, `task.removed` and `harness.limit` never have one, so there they're `E005`. Elsewhere, a handler that finds none fails, as any handler does.
- Barn doesn't record the session they continue or start. The task's own session stays the one `barn attach` opens and `barn finish` stops.
- Claude Code and Codex do both. Grok Build does only `"task"`, and `"fork"` there fails with `E010`.
- With `"task"`, Claude Code keeps the arguments the session started with, so `args` don't apply. They do apply to a fork Barn starts instead.
- When the harness refuses to continue the session and Barn forks it, it warns `<task>: couldn't continue its session in place, so Barn forked it`. If the fork fails too, the handler fails with the fork's error. Grok Build can't fork, so there the handler fails with the first error.
- When continuing times out or gives no session id, Barn doesn't fork, since the prompt may already have gone through. The handler fails with that error.
- For a `task.finished` handler, write `"fork"`, since `barn finish` has moved the folder by then.

## Messages

`prompt` and `handoff` take a message, the prompt the session starts with, as a table with a skill, a text or both:

```toml
[steps]
prompt = { skill = "/work-on-task", text = "$BARN_TASK_PATH" }
handoff = { file = "~/prompts/handoff.md" }
```

| Key | What it adds |
|---|---|
| `skill` | A skill or slash command to start with, such as `"/work-on-task"`. It must start with `/`, and is fixed text: it takes only a recipe's own [values](#values), and any other name, such as `$BARN_TASK`, is `E005`. Put such a name in `text` |
| `text` | Literal text, with its [values](#values) filled in |
| `file` | The contents of the file at this path, as written: no name inside it is filled in. The path takes [values](#values), any other `$VAR`, and a `~/` at its start. A relative one starts from the config's folder, or the recipe's in a recipe. A file that's missing or can't be read fails the step (`E009`) |
| `shell` | The output of this command, trimmed. It runs as any [shell handler](#handlers) does, with the same variables |

Use at most one of `text`, `file` and `shell`. The message is the skill, a space, then the text. With no text, it's the skill alone. With no skill and an empty text, Barn falls back to its default prompt.

Any other key, two text sources, a prompt handler or `switch_to` here is `E005`, and so is `skill`, `text` or `file` on any other step or an event. `barn doctor` checks that a `file` exists, unless its path has a value known only when a task runs.

## Values

A value has the same name in a shell command and in every other field.

| Name | Value | When it's set |
|---|---|---|
| `BARN_TASK` | The task's name | Always, but empty for an event with no task |
| `BARN_TASK_PATH` | The task's folder | Always, but empty for an event with no task |
| `BARN_ACCOUNT` | The account, as `harness:account`. In `args`, the one the session launches on | Once the task or event has one |
| `BARN_SESSION` | The session's id. For `handoff`, the session being left | When there's one |
| `BARN_TEXT` | The text given to `barn new` | The `intake` step |
| `BARN_LINK` | The link given with `--from` | The `intake` step |
| `BARN_ATTACH` | The command that attaches to the session | The `open` step |
| `BARN_EVENT` | The event's kind, such as `task.finished`, or `step.<step>` for a step | Always |
| `BARN_STEP` | The step's name | In a step. Empty in an event handler |
| `BARN_VAR_<KEY>` | A `--var`: `--var ticket=AB-12` gives `BARN_VAR_TICKET` | When the command got it |
| `BARN_RECIPE` | The recipe's folder | In a recipe |
| `BARN_INPUT_<NAME>` | One of the recipe's `[inputs]` | In a recipe that declares it |

### In a shell command

The values are environment variables, which the shell reads. Barn runs the command as written. Quote them, as in `tmux new-window "$BARN_ATTACH"`: the value then arrives as one word, and the shell never reads it as code.

As in any script, don't hand one to `eval` or write it into another shell's code, such as `sh -c "…$BARN_TEXT…"`.

A var can carry a secret, so a handler gets only the vars its command names, and the programs it starts inherit them. A script can read every var from the JSON on stdin. No other process Barn starts, such as a session, gets these variables. `barn doctor` warns about a `$BARN_` name in a command that nothing sets.

### In every other field

Barn fills in `$BARN_NAME` and `${BARN_NAME}` itself, once, with no shell:

| Field | Barn's values it takes | Any other `$NAME` |
|---|---|---|
| A prompt handler's `prompt`, a message's `text` | All, when it runs | Stays as written, so a prompt can show shell code |
| A message's `file` path | All, when it runs | Filled from Barn's environment, or as written if unset |
| `args`, in the config, a recipe or a prompt handler | `BARN_TASK`, `BARN_TASK_PATH` and `BARN_ACCOUNT`, and in a recipe `BARN_RECIPE` and `BARN_INPUT_<NAME>`, at launch. The others stay as written, `BARN_VAR_<KEY>` included, since [args](#args) show in the process list | Filled from Barn's environment, or as written if unset |
| A message's `skill` | `BARN_RECIPE` and `BARN_INPUT_<NAME>`, when the recipe loads. Any other is `E005` | `E005` |
| `account`, `switch_to` | `BARN_RECIPE` and `BARN_INPUT_<NAME>`, when the recipe loads. Any other is `E005` | Stays as written |

- A name with no value, such as `$BARN_TEXT` outside `intake` or a `--var` that wasn't given, is empty, as in a shell.
- A `$BARN_` name that isn't in the table, such as `$BARN_TSK`, is `E005` when the config or recipe loads. So are a recipe's own names outside a recipe, and `$BARN_ON`, the old name of `$BARN_ACCOUNT`, in every field, shell commands included.
- `$$` is a literal `$`: `$$BARN_TASK` sends the text `$BARN_TASK`.
- A filled value is never expanded again, so a `$BARN_TASK` in a task's text, a `--var` or an input is sent as written. `barn doctor` warns about an input that holds one.
- Braces are plain text, so JSON passes as written. Only the placeholders that these names replaced, such as `{task}`, `{path}` and `{var.<key>}`, are `E005` in every field, shell commands included, with the name to write. Outside a shell command, `${var.<key>}` and `${input.<name>}` are refused too: write `$$$BARN_VAR_<KEY>` for a literal `$` before the value. `${task}` and the others with no dot are treated as any other `${NAME}`: a prompt or a `text` sends them as written. To send one as text, put it in a message's `file`.

## Args

A session's arguments come from three places, in this order:

1. the config's `[harness.<h>] args`, for the harness the session launches on.
2. for a task's own sessions (`start`, `switch`, `reopen`), each recipe in effect's `[harness.<h>] args`, in the order recipes apply: defaults, then picks, with includes before the recipe that includes them.
3. the command's `-- <args>` for a task's session, or the handler's `args` for a prompt handler's session.

At launch, Barn fills in each `$NAME` and `${NAME}` in a config or recipe item, as [Values](#values) says. Nothing else is read: there's no shell, so no `~`, quotes, splitting, globbing or `$(…)`, and each item stays exactly one argument. The command's own `-- <args>` were already read by your shell and pass as they are.

```toml
[harness.claude-code]
args = ["--model", "opus", "--add-dir", "$HOME/notes"]
```

Barn sets some flags itself, so `args` can't: one of these, alone or as `--flag=value`, is `E005` in the config or a recipe, and a bad argument (exit 2) after `--`. An item `--` ends the flags, so nothing after it is checked.

| Harness | Flags Barn sets |
|---|---|
| `claude-code` | `--bg`, `-n`/`--name`, `-p`/`--print`, `--output-format`, `--input-format`, `-r`/`--resume`, `-c`/`--continue`, `--session-id`, `--fork-session` |
| `codex` | `--json`, `--skip-git-repo-check` |
| `grok` | `--prompt-file`, `--output-format`, `-s`/`--session-id`, `--cwd`, `-r`/`--resume` |
| `fake` | none |

A prompt handler's `args` are checked for its `account`'s harness, else `default_account`'s. They're checked again when it runs, for the harness it runs on, and a flag Barn sets there fails the handler. With `session = "task"` or `"fork"`, that's the only check.

Args show in the process list to every user on the machine, so don't put a secret in them, nor in an input they use.

## `recipe.toml`

A recipe is a folder `<recipes_dir>/<name>/`, its name lowercase letters, digits and `-`, holding a `recipe.toml` and any scripts. A cookbook recipe is `<cookbooks_dir>/<cookbook>/<recipe>/`. `recipe.toml` has seven keys, all optional:

| Key | Meaning |
|---|---|
| `description` | One line, shown by `barn config` and `barn recipe show` |
| `when` | A table of `TASK.md` keys, all of which must match: `"*"` means present and not empty, a string means equal, a list of strings means equal to any. A missing key never matches |
| `includes` | Recipe names applied before this one, such as `["worktree"]`. A bare name resolves in this recipe's own place, a prefixed one in that cookbook |
| `[inputs]` | `name = { description = "…", default = "…" }`, the name lowercase letters, digits and `_`. `description` is required. An input without a default is required |
| `[harness.<h>]` | `args` only, a list of strings, for the task's own sessions on that harness while the recipe is in effect, after the config's. A recipe can't know the task's harness, so its args are keyed by harness. Any other key is `E005` |
| `[steps]` | The config's handler and message forms, plus `false` and, on a step that acts, a list |
| `[events]` | A handler, or a list of them, per kind, as in the config |

[How Barn works](../explanation.md#which-recipes-a-task-gets) covers which recipes a task gets and how they combine.

### Inputs

- An input's value is fixed text, a string. A name such as `$BARN_TASK` in it isn't filled in.
- A value starting with `~/` means the home folder.
- A recipe's shell commands, prompts, messages, `args`, `account` and `switch_to` use an input as `$BARN_INPUT_<NAME>`. Using one the recipe doesn't declare is `E005` when the recipe loads.
- A required input with no value in a recipe in effect is `E005`.
- An input belongs to its recipe. Setting one for a recipe doesn't set it for the recipes it includes.

## What Barn checks

### When it loads

A mistake that is certain to break is `E005`, with what to write, before the command changes anything. A recipe is checked when a command uses it, with its inputs filled in. These are `E005`, besides wrong types, unknown keys and bad handlers:

- an account that isn't under `[accounts]`, in `default_account`, a prompt handler's `account` or `switch_to`. In a recipe, it's an error only when the recipe is in effect for the command, so one whose `when` doesn't match blocks nothing.
- a flag in `args` that Barn sets itself (see [Args](#args)).
- a key under `[recipe."<name>"]` that the recipe doesn't declare.
- a `task.` or `barn.` event kind that Barn doesn't raise.

A name close to a known one gets a suggestion: `unknown step "opne" (did you mean "open"?)`. [Errors](errors.md#config-and-recipe-problems-e005) has every message.

### In `barn doctor`

Every mistake above is a failure. So are:

- a config file that group or others can write.
- a handler whose script exists but isn't executable.
- an account that isn't under `[accounts]` in a listed recipe or one it includes, whatever its `when`.
- a required input with no value in a listed recipe or one it includes.

A likely mistake is a warning, for the config and every installed recipe unless it says otherwise:


- two accounts that share one sign-in folder, since they're one login.
- `on_limit`, or a handler on `harness.limit`, when no account's harness reads usage, in the config or a listed recipe and its includes.
- a flag such as `--api-key`, `--token` or `--password` with a value, or a value such as `sk-…`, in `args`. A value that looks like a path, with a `/` in it or a `~` or `.` at its start, isn't taken for a token.
- a recipe's `when` key that no `TASK.md` has and that is a typo away from one Barn reads, such as `repoo`.
- a message's `skill` that some Claude Code accounts have and others don't, for each account without it. Barn looks in the account's folder, for `skills/<folder>/SKILL.md` with that folder or `name`, and `commands/<name>.md`. When no account has it, doctor says nothing, since it may come with Claude Code, a plugin or the project.
- an account that isn't under `[accounts]`, in an installed recipe that isn't listed.
- a `[recipe."<name>"]` table for a recipe that isn't installed.
- `usage_every` under 1 minute, unless `usage = "off"`, or `[watch] every` under 10 seconds.
- a task in progress with an `on_limit`, from the config or its recipes, and no `barn watch` running.
- an event kind outside `task.` and `barn.` that no harness raises.
- a `config.schema.json` or `recipe.schema.json` next to the config that isn't the one this Barn writes. `barn init` refreshes it.
- a cookbook folder with a bad name, which is skipped.
- an input value or default that holds a `$BARN_` name, which isn't filled in.
- a `$BARN_` name in a shell command that nothing sets.
- a state or cache folder that others can read.

## Fixed values

| Value | Setting |
|---|---|
| Step handler timeout | 600 s |
| Event handler timeout | 60 s |
| `--json` version | `api_version` 1 |
| Event and sidecar files | `schema_version` 1 |

A wrong type for a key, an unknown step or harness, or an unknown top-level key gives `E005` with the key and the config's path, so a typo such as `taks_dir` shows.
