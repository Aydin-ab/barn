# Errors

Look up an error here when a command fails and its message isn't enough. Each error has a code, such as `E005`, and a message that says what went wrong.

Run `barn doctor` to check your whole setup before a command trips on it.

## How errors show

- An error prints `barn: E### <message>` on stderr and exits 1. With `--json`, stdout also gets `{"api_version": 1, "error": {"code": "E###", "message": "…"}}`.
- Bad arguments print the command's usage and `barn <command>: error: …` on stderr, and exit 2.
- A warning prints `barn: warning: …` on stderr, and the command still succeeds. Barn warns, for example, when a handler fails after the change, a usage read fails, a harness can't stop a session during `finish`, or a `--var` reaches no handler.

## Codes

| Code | Message | Cause | Fix |
|---|---|---|---|
| `E000` | `unexpected error: <problem>` | A bug in Barn | Report it with the problem text |
| `E001` | `no task named <name>` | No name or prefix matches | `barn list --all` |
| `E002` | `<name> matches several tasks: …` | A prefix matches more than one task | Type more of the name |
| `E003` | `a task named <name> exists` | `barn new` with a name in use | Pick another name |
| `E004` | `<name> is <status>; this needs <status>` | The task's status is wrong for the command, such as `barn rm` on a task *in progress* | Use the command for that status |
| `E005` | `config: <problem> (in <path>)` | A bad config value, handler or recipe. See [Config and recipe problems](#config-and-recipe-problems-e005) | `barn config --edit`, then `barn doctor` |
| `E006` | `no harness named <h>` | A harness Barn doesn't know | Fix the name |
| `E007` | `no account <h>:<a> in config` | An account the config doesn't list | Add it under `[accounts.<h>]` |
| `E008` | `<h>:<a>: <problem>` | The harness isn't installed, or the account isn't signed in | Install it, or sign in with that config folder |
| `E009` | `step <step> failed: <reason>` | A step's handler failed or timed out, a prompt handler needs a session its task doesn't have, a message's `file` can't be read, or the start folder doesn't exist. A `launch` handler's stderr is the reason | Fix the handler, then `barn doctor` |
| `E010` | `<h> can't <capability>` | The harness can't do what the command needs, such as fork a session. `finish`, `reset`, `switch` and `reopen` show it as a warning and go on | Use another harness |
| `E011` | `<name>: <problem>` | A bad or missing `TASK.md`, a bad task name, or a sidecar Barn can't read | Fix the file, then `barn validate` |
| `E012` | `other tasks depend on <name>; use -f` | `barn rm` on a task others depend on | Finish or remove those first, or `-f` |
| `E013` | `<name> has no session` | `barn attach` on a task never started, a recorded session id that isn't valid for its harness, or a `--session` that matches none or several of the task's sessions | `barn start`, fix the id, or give more of it |
| `E014` | `launch on <h>:<a> failed: <reason>` | The harness refused or crashed. When Claude Code doesn't trust the folder, the reason says so | Read the reason. See [Folder trust](../install.md#trust-your-tasks-folder-in-claude-code) |
| `E015` | `event log: <problem>` | `events.jsonl` can't be written | Check the state folder's space and permissions |
| `E016` | `barn watch is already running (process <pid>, log <path>)` | `barn watch` while another one runs | Read its log, or stop that process first |
| `E017` | `tasks folder: <problem>` | Barn couldn't move tasks out of the `todo/`, `in-progress/` and `done/` folders of its earlier layout. Two may share a name, even in different case, a `.barn.json` may be unreadable, or a move failed | Rename, fix or remove what the message names, then run the command again |
| `E018` | `cookbook <name>: <problem>` | `barn cookbook` couldn't add, update or remove a cookbook: its name is bad, taken or unknown, git failed, or it's in use | Do what the message says: give another name, fix what git reports, or add `-f` to `rm` |

!!! note

    `E015` comes after the command's change is on disk, so the change stands and only its event is missing.

## Config and recipe problems (`E005`)

Every config or recipe problem is `E005`. The message ends with the file at fault: your config, or the recipe's `recipe.toml`. The command changes nothing, and `barn doctor` reports the same problems.

When a name is close to one Barn knows, the message suggests it, as in `unknown step "opne" (did you mean "open"?); the steps are …`.

| Message | Fix |
|---|---|
| `no such file` | Create the file, or point `--config` or `BARN_CONFIG` at it |
| `bad TOML: <problem>` | Fix the line named |
| `unknown step "<step>"; the steps are …` | Use one of the steps it lists |
| `unknown key "<key>"; the config has …` | Remove or rename the key |
| `unknown key "<key>" in [harness.<h>]; it has …`, and the same for `[watch]` | Remove or rename the key |
| `default_account: no account "<h>:<a>" under [accounts]; the accounts are …`, and the same for `steps.<step>.account`, `steps.on_limit.switch_to` and `events."<kind>".account` | Use an account the message lists, or add it under `[accounts.<h>]`. In a recipe, `(input "<input>")` names the input the account comes from: set it under `[recipe."<name>"]` in your config |
| `harness.<h>.args: <flag> is set by Barn; remove it`, and the same for a prompt handler's `args`, such as `steps.open.args` | Remove the flag. See [Supported harnesses](harnesses.md) for the flags Barn sets |
| `unknown event kind "<kind>" in [events]; Barn's kinds are …` | Use a kind the message lists. Only `task.` and `barn.` kinds are checked here |
| `unknown harness "<h>" in [harness.<h>]; the harnesses are …`, `unknown harness "<h>" in [accounts.<h>]; the harnesses are …` | Use one of the names the message lists |
| `accounts.<h>: "<name>" isn't an account name (not empty, . or .., and no /, \ or NUL)` | Rename the account |
| `harness.<h>.usage = <value>: write "probe" or "off"` | Write `"probe"` or `"off"` |
| `watch.auto = <value>: write true or false` | Write `true` or `false`, with no quotes |
| `not a duration: <value> (write 20s, 30m, 2h, 3d, 2h40m50s, or a number of seconds)`, after `harness.<h>.usage_every: ` for that key | Write a [duration](config/index.md#durations) |
| `harness.<h>.usage_every = <value> is under 5m, and each read runs the harness; write 5m or more` | Write `5m` or more, or set `usage = "off"` |
| `harness.<h>.args must be a list of strings, such as ["--model", "opus"]` | Write each argument as its own string |
| `bad handler <handler>: write a table with shell, prompt or switch_to` | Fix the handler. Only a prompt handler takes `account`, `args` and `session`, and `args` must be a list of strings |
| `a prompt handler's session is <value>: write "new", "task" or "fork"` | Write one of the three, or leave `session` out for a new session |
| `a prompt handler with session = "task" takes no account: it runs on the task's account`, and the same for `"fork"` | Remove `account`, or write `session = "new"` |
| `steps.intake can't take session = "task": there's no task session there; write session = "new"`, and the same for `"fork"`, and for `events."<kind>"` on `task.created`, `task.removed` and `harness.limit` | Leave `session` out, or move the handler to a step or an event whose task has a session |
| `bad handler "<string>": write { shell = "<string>" }` | A handler is a table, not a string: write the one shown |
| `bad handler <handler>: skill, text and file work only on the prompt and handoff steps` | Use `shell` or `prompt` there |
| `skill must start with /, such as "/work-on-task"` | Write the skill with its `/` |
| `skill takes no $<NAME>: put it in text` | A skill is fixed text: move the name to `text`. In a recipe, it may hold `$BARN_RECIPE` and `$BARN_INPUT_<NAME>` |
| `account takes no $BARN_<NAME>: only a recipe's $BARN_RECIPE and $BARN_INPUT_<NAME>`, and the same for `switch_to` | Write the account itself, or in a recipe, an input that holds it |
| `bad message <message>: write a table with a skill, a text source (text, file or shell), or both` | Fix the `prompt` or `handoff` [message](config/handlers.md#messages): no other key, and one text source |
| `unknown $BARN_<NAME>; the names are …` | Fix the name. `$BARN_RECIPE` and `$BARN_INPUT_<NAME>` work only in a recipe. For a literal `$`, write `$$` |
| `steps.<step> can't take a prompt handler: …` | On `prompt` and `handoff`, write the prompt as `{ text = "…" }`. Elsewhere, use a shell handler, or put a wrap-up prompt on the `task.finished` event |
| `steps.<step> can't take switch_to: it works only on on_limit`, `events."<kind>" can't take switch_to: it works only on on_limit` | On `prompt` and `handoff`, write a message. Elsewhere, move the handler to `on_limit` |
| `recipes must be a list of recipe names, such as ["worktree"]` | Write a list of names |
| `recipes: '<name>' isn't a recipe name (lowercase letters, digits and -)` | Rename the recipe folder and the entry |
| `recipes_dir must be a folder path`, `cookbooks_dir must be a folder path` | Give a folder path |
| `unknown recipe "<name>" in <from>: no folder <dir>` | Create the recipe, or fix the name. For an include, `<from>` names the chain |
| `recipe <name> has no recipe.toml` | Add `recipe.toml` |
| `recipe <name>: unknown key "<key>"; a recipe has description, match, includes, inputs, vars, harness, steps and events` | Remove or rename the key |
| `recipe <name>: harness.<h>.<key>: a recipe's [harness.<h>] takes only args` | Move the setting to `[harness.<h>]` in your config |
| `recipe <name>: match.<key> = <value>: write "*", a string or a list of strings` | Fix the `match` value |
| `recipe <name>: steps.<step> = true: write false for Barn's built-in, or a handler` | Write `false` or a handler |
| `recipe <name>: steps.<step> takes one handler, not a list: …` | Give one handler. Only `launch`, `open` and `finish` take lists |
| `includes must be a list of recipe names, such as ["worktree"]` | Write a list of names |
| `includes: "<name>" isn't a recipe name (lowercase letters, digits and -)` | Fix the name |
| `recipe includes make a cycle: a includes b includes a` | Remove one include in the chain |
| `inputs: "<name>" isn't an input name (lowercase letters, digits and _)` | Rename the input |
| `inputs.<name> must be { description = "…" }, with an optional default` | Give a description |
| `recipe <name> uses $BARN_INPUT_<X>, which it doesn't declare under [inputs]` | Declare it, or fix the name |
| `vars: "<name>" isn't a var name (lowercase letters, digits and _)` | Rename the var |
| `vars.<name> must be { description = "…" }` | Give it a description and nothing else |
| `recipe <name> uses $BARN_VAR_<KEY>, which it doesn't declare under [vars]`, and `the config uses $BARN_VAR_<KEY>, which it doesn't declare under [vars]` | Declare it under `[vars]`, or fix the name |
| `<name> needs input "<input>" (<description>): add  <input> = "…"  under [recipe."<name>"] in your config` | Set the value in your config |
| `recipe.<name> must be a table of input = "value"` | Write each value as a string |
| `[recipe."<name>"] sets "<input>", which <name> doesn't declare in [inputs]; its inputs are …` | Fix or remove the key in your config |

## Doctor failures and warnings

A missing required input, or an account missing from `[accounts]`, is an error only in a recipe the command uses. `barn doctor` fails on either one in every listed recipe and its includes.

These are `fail` lines too:

- `<path> isn't executable (chmod +x)`, for a handler's script
- `<path> doesn't exist` or `<path> is a folder`, for a message's `file`
- `<path> is mode <mode>; its handlers run as you (chmod go-w)`, for a config that other users can write

It also prints these warnings, which don't change its exit code:

- `cookbook <path> isn't a cookbook name (lowercase letters, digits and -), so it's skipped`
- `cookbook <path> has no recipes folder, so Barn finds no recipes in it`
- `[recipe."<name>"] in your config is for "<name>", which isn't a recipe`
- `[recipe."<name>"] in your config sets <input> = "<value>": $BARN_<NAME> isn't filled in, since an input is fixed text`
- `<name>'s default for <input> holds $BARN_<NAME>, which isn't filled in, since an input is fixed text`
- `<step or event> uses $BARN_<NAME>, which Barn doesn't set; the names are …`, for a shell command
- `<h>:<a> and <h>:<b> share the sign-in folder <path>, so they're one login; give each its own folder`
- `steps.on_limit never runs: no account's harness reads usage, so nothing raises harness.limit`, and the same for `events."harness.limit"`
- `events."<kind>" never runs: no harness raises "<kind>"`, for a kind outside `task.` and `barn.`
- `harness.<h>.args gives <flag> a value: args show in the process list, so keep secrets out of them`, for a flag such as `--api-key`, `--token` or `--password`, and `harness.<h>.args[<n>] looks like a secret: …`, for a value such as `sk-…`
- `watch.every = <value> is under 10s, and each poll asks every account; write 10s or more`
- `a task in progress has an on_limit, but no barn watch is running, so a limit goes unseen; run barn watch`, and `a task in progress has a <kind> handler, but no barn watch is running, so it never fires; run barn watch`, for a handler on `harness.limit`, `harness.reset` or `task.stopped`
- `steps.<step> starts with /<skill>, which <h>:<a> doesn't have; <h>:<b> does`
- `recipe <name>: steps.<step>.account: no account "<h>:<a>" under [accounts]; …`, and the same for `switch_to` and an event, for an installed recipe that isn't listed
- `schema file <path> isn't the one this Barn writes, so an editor may check by old rules; run barn init`
- `recipe <name> match.<key>: no TASK.md has "<key>" (did you mean "<known key>"?)`
- `<state or cache> folder <path> is mode <mode>, readable by others (chmod 700)`

## Bad arguments (exit 2)

A bad argument ends with one of these:

- `argument --var: invalid value: '…' (want KEY=VALUE, KEY of a-z, 0-9 and _)`
- `argument --tail: must be 0 or more`, on `barn events`
- `argument --since: invalid value: '…' (want how long ago, such as 30m, 3d or 2h40m, or a time, such as 2026-12-20, 2026-12-20T14:30 or 2026-12-20T14:30:15+01:00)`, and the same for `--until`, on `barn events`
- `argument --since: <number> looks like an epoch time: give a date or timestamp, such as 2026-12-21T23:00:00Z, or a duration with a unit`, and the same for `--until`, for a bare number of 1000000000 or more
- `argument --every: not a duration: "…" (write 20s, 30m, 2h, 3d, 2h40m50s, or a number of seconds)`, on `barn watch`
- `argument --until: not allowed with argument --follow`, on `barn events`
- `argument --status: not allowed with argument task`, and the same for `--all`, on `barn validate`
- `quote the text, as in barn new fix-login "Fix the login redirect"`, for a text in more than one argument, on `barn new`
- `argument --account: not allowed without argument --start`, and the same for `--folder` and `--no-open`, on `barn new`
- `takes no args after --`, for a command that doesn't launch
- `args after --: <flag> is set by Barn; remove it`, on `barn start`, `barn switch`, `barn reopen` and `barn new --start`. See [Supported harnesses](harnesses.md) for the flags
