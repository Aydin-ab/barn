# Errors

## How errors show

- An error prints `barn: E### <message>` on stderr and exits 1. With `--json`, stdout also gets `{"api_version": 1, "error": {"code": "E###", "message": "…"}}`.
- Bad arguments print the command's usage and `barn <command>: error: …` on stderr, and exit 2.
- A warning prints `barn: warning: …` on stderr and exits 0: an unknown `TASK.md` key, a handler that failed after the change, a failed usage read, a `barn watch` that can't start in the background, a harness that can't stop or resume a session during `finish`, `reset`, `switch` or `reopen`, a prompt handler's session that Barn forked because it couldn't continue in place, and the like.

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
| `E009` | `step <step> failed: <reason>` | A step's handler exited non-zero or timed out, a prompt handler needs a session its task doesn't have (`session = "task" needs a task with a session, and <name> has none`), a message's `file` can't be read (`can't read <path>: …`), or the start folder doesn't exist. A `queue` handler's stderr is the reason | Fix the handler, then `barn doctor` |
| `E010` | `<h> can't <capability>` | The harness lacks something the command needs outright, such as usage, or that a prompt handler's `session` needs, as in `grok can't fork a task's session`. `finish`, `reset`, `switch` and `reopen` print it as a warning and go on | Use another harness |
| `E011` | `<name>: <problem>` | A bad or missing `TASK.md`, a bad task name, or a sidecar Barn can't read | Fix the file, then `barn validate` |
| `E012` | `other tasks depend on <name>; use -f` | `barn rm` on a task others depend on | Finish or remove those first, or `-f` |
| `E013` | `<name> has no session` | `barn attach` on a task never started, or whose session id in `.barn.json` isn't one of the harness's (`<name> has no session: "<id>" in .barn.json isn't a <h> session id`) | `barn start`, or fix the id |
| `E014` | `launch on <h>:<a> failed: <reason>` | The harness refused or crashed. When Claude Code doesn't trust the folder, the reason says to run `claude` once there or in a parent, such as [your tasks folder](files.md) | Read the reason. See [Folder trust](../install.md#trust-your-tasks-folder-in-claude-code) |
| `E015` | `event log: <problem>` | `events.jsonl` can't be written | Check the state folder's space and permissions |
| `E016` | `barn watch is already running (process <pid>, log <path>)` | `barn watch` while another runs. One started by hand has no log, and the message says so | Read its log, or stop that process first |
| `E017` | `tasks folder: <problem>` | A command found tasks in the `todo/`, `in-progress/` and `done/` folders of Barn's earlier layout, and couldn't move them into the tasks folder: two hold the same name, or names that differ only in case, a `.barn.json` can't be read, or a move fails | Rename, fix or remove what the message names, then run the command again |

`E015` comes after the command's change is on disk, so the change stands and only its event is missing.

## Config and recipe problems (`E005`)

Every config or recipe problem is `E005`, with the path of the file at fault: the config, or the recipe's own `recipe.toml`. A pick that fails changes nothing. `barn doctor` reports the same problems.

When a name Barn doesn't know is close to one it does, the message adds the closest right after it, as in `unknown step "opne" (did you mean "open"?); the steps are …`. That covers config and recipe keys, recipes, inputs, event kinds, accounts, harnesses and steps.

| Message | Fix |
|---|---|
| `no such file` | Create the file, or point `--config` or `BARN_CONFIG` at it |
| `bad TOML: <problem>` | Fix the line named |
| `unknown step "<step>"; the steps are …` | Use one of the nine steps |
| `unknown key "<key>"; the config has …` | Remove or rename the key |
| `unknown key "<key>" in [harness.<h>]; it has …`, and the same for `[watch]` | Remove or rename the key |
| `harness.fake.dir must be a folder path` | Write the folder as a string |
| `default_account: no account "<h>:<a>" under [accounts]; the accounts are …`, and the same for `steps.<step>.account`, `steps.on_limit.switch_to` and `events."<kind>".account` | Use an account the message lists, or add it under `[accounts.<h>]`. In a recipe, `(input "<input>")` after the key means the account is made from that input, or from each one named: set it under `[recipe."<name>"]` in your config |
| `harness.<h>.args: <flag> is set by Barn; remove it`, and the same for a prompt handler's `args`, such as `steps.open.args` | Remove the flag. [Args](config/accounts.md#args) lists the ones Barn sets |
| `unknown event kind "<kind>" in [events]; Barn's kinds are …` | Use a kind the message lists. Only `task.` and `barn.` kinds are checked here |
| `unknown harness "<h>" in [harness.<h>]; the harnesses are …`, `unknown harness "<h>" in [accounts.<h>]; the harnesses are …` | Use one of the names the message lists |
| `accounts.<h>: "<name>" isn't an account name (not empty, . or .., and no /, \ or NUL)` | Rename the account. Its name becomes part of a file name |
| `harness.<h>.usage = <value>: write "probe" or "off"` | Write `"probe"` or `"off"` |
| `watch.auto = <value>: write true or false` | Write `true` or `false`, with no quotes |
| `default_on was renamed: write default_account` | Rename the key |
| `a prompt handler's on was renamed: write account` | Rename the key, in the config or a recipe |
| `$BARN_ON was renamed: write $BARN_ACCOUNT` | Write `$BARN_ACCOUNT`, in a shell command, a prompt or `args`. A script file that a handler runs isn't checked: change it there too |
| `not a duration: <value> (write 20s, 30m, 2h, 3d, 2h40m50s, or a number of seconds)`, after `harness.<h>.usage_every: ` for that key | Write a [duration](config/index.md#durations) |
| `harness.<h>.options was renamed: write args` | Rename the key `args`, in the config or a recipe |
| `harness.<h>.args must be a list of strings, such as ["--model", "opus"]` | Write each argument as its own string |
| `steps.options was removed: put the arguments in args under [harness.<h>]` | Move the arguments to `args` under `[harness.<h>]`, or to a prompt handler's `args` |
| `bad handler <handler>: write a table with shell, prompt or switch_to` | Fix the handler. Only a prompt handler takes `account`, `args` and `session`, and `args` must be a list of strings |
| `a prompt handler's session is <value>: write "new", "task" or "fork"` | Write one of the three, or leave `session` out for a new session |
| `a prompt handler with session = "task" takes no account: it runs on the task's account`, and the same for `"fork"` | Remove `account`, or write `session = "new"` |
| `steps.intake can't take session = "task": there's no task session there; write session = "new"`, and the same for `"fork"`, and for `events."<kind>"` on `task.created`, `task.removed` and `harness.limit` | Leave `session` out, or move the handler to a step or an event whose task has a session |
| `bad handler "<string>": write { shell = "<string>" }` | A handler is a table, not a string: write the one shown |
| `bad handler <handler>: skill, text and file work only on the prompt and handoff steps` | Use `shell` or `prompt` there |
| `skill must start with /, such as "/work-on-task"` | Write the skill with its `/` |
| `skill takes no $<NAME>: put it in text` | A skill is fixed text: move the name to `text`. In a recipe, it may hold `$BARN_RECIPE` and `$BARN_INPUT_<NAME>` |
| `account takes no $BARN_<NAME>: only a recipe's $BARN_RECIPE and $BARN_INPUT_<NAME>`, and the same for `switch_to` | Write the account itself, or in a recipe, an input that holds it |
| `bad message <message>: write a table with skill, one of text, file and shell, or both` | Fix the `prompt` or `handoff` [message](config/handlers.md#messages): no other key, and one text source |
| `{<name>} was renamed: write $BARN_<NAME>`, `${<name>} was renamed: write $BARN_<NAME>; put $$ before it for a literal $` | Write the name shown, in double quotes in a shell command. Outside a recipe, `, which works only in a recipe` follows a recipe's own name. For `${var.price}` meaning a dollar sign and the value, write `$$$BARN_VAR_PRICE`. [Values](config/values.md) lists them |
| `unknown $BARN_<NAME>; the names are …` | Fix the name. `$BARN_RECIPE` and `$BARN_INPUT_<NAME>` work only in a recipe. For a literal `$`, write `$$` |
| `steps.<step> can't take a prompt handler: …` | On `prompt` and `handoff`, write the prompt as `{ text = "…" }`. Elsewhere use a shell handler: `choose` and `setup` answer with its output, `queue` and `finish` with its exit status. A wrap-up prompt goes on the `task.finished` event |
| `steps.<step> can't take switch_to: it works only on on_limit`, `events."<kind>" can't take switch_to: it works only on on_limit` | On `prompt` and `handoff`, where the message ends with `; write { text = "…" }`, write a message. Elsewhere, move the `switch_to` handler to `on_limit`, the only place it runs |
| `recipes must be a list of recipe names, such as ["worktree"]` | Write a list of names |
| `recipes: '<name>' isn't a recipe name (lowercase letters, digits and -)` | Rename the recipe folder and the entry |
| `recipes_dir must be a folder path`, `cookbooks_dir must be a folder path` | Give a folder path |
| `unknown recipe "<name>" in <from>: no folder <dir>` | Create the recipe, or fix the name. For an include, `<from>` names the chain |
| `recipe <name> has no recipe.toml` | Add `recipe.toml` |
| `recipe <name>: unknown key "<key>"; a recipe has description, when, includes, inputs, harness, steps and events` | Remove or rename the key |
| `recipe <name>: harness.<h>.<key>: a recipe's [harness.<h>] takes only args` | Move the setting to `[harness.<h>]` in your config. A recipe sets only `args` |
| `recipe <name>: when.<key> = <value>: write "*", a string or a list of strings` | Fix the `when` value |
| `recipe <name>: steps.<step> = true: write false for Barn's built-in, or a handler` | Write `false` or a handler |
| `recipe <name>: steps.<step> takes one handler, not a list: …` | Give one handler. Only `queue`, `open` and `finish` take lists |
| `includes must be a list of recipe names, such as ["worktree"]` | Write a list of names |
| `includes: "<name>" isn't a recipe name (lowercase letters, digits and -)` | Fix the name |
| `recipe includes make a cycle: a includes b includes a` | Remove one include in the chain |
| `inputs: "<name>" isn't an input name (lowercase letters, digits and _)` | Rename the input |
| `inputs.<name> must be { description = "…" }, with an optional default` | Give a description |
| `recipe <name> uses $BARN_INPUT_<X>, which it doesn't declare under [inputs]` | Declare it, or fix the name |
| `<name> needs input "<input>" (<description>): add  <input> = "…"  under [recipe."<name>"] in your config` | Set the value in your config |
| `recipe.<name> must be a table of input = "value"` | Write each value as a string |
| `[recipe."<name>"] sets "<input>", which <name> doesn't declare in [inputs]; its inputs are …` | Fix or remove the key in your config |

A missing required input, or an account that isn't under `[accounts]`, is an error only for a recipe in effect for the command: a default that applies, a pick or an include. `barn doctor` fails both for every listed recipe and its includes, and prints these warnings, which exit 0:

- `cookbook <path> isn't a cookbook name (lowercase letters, digits and -), so it's skipped`
- `[recipe."<name>"] in your config is for "<name>", which isn't a recipe`
- `[recipe."<name>"] in your config sets <input> = "<value>": $BARN_<NAME> isn't filled in, since an input is fixed text`
- `<name>'s default for <input> holds $BARN_<NAME>, which isn't filled in, since an input is fixed text`
- `<step or event> uses $BARN_<NAME>, which Barn doesn't set; the names are …`, for a shell command
- `<h>:<a> and <h>:<b> share the sign-in folder <path>, so they're one login; give each its own folder`
- `steps.on_limit never runs: no account's harness reads usage, so nothing raises harness.limit`, and the same for `events."harness.limit"`
- `events."<kind>" never runs: no harness raises "<kind>"`, for a kind outside `task.` and `barn.`
- `harness.<h>.args gives <flag> a value: args show in the process list, so keep secrets out of them`, for a flag such as `--api-key`, `--token` or `--password`, and `harness.<h>.args[<n>] looks like a secret: …`, for a value such as `sk-…`, and the same for a prompt handler's `args`. Neither shows the value
- `harness.<h>.usage_every = <value> is under 1m, and each read runs the harness; write 1m or more`
- `watch.every = <value> is under 10s, and each poll asks every account; write 10s or more`
- `a task in progress has an on_limit, but no barn watch is running, so a limit goes unseen; run barn watch`
- `steps.<step> starts with /<skill>, which <h>:<a> doesn't have; <h>:<b> does`
- `recipe <name>: steps.<step>.account: no account "<h>:<a>" under [accounts]; …`, and the same for `switch_to` and an event, for an installed recipe that isn't listed
- `schema file <path> isn't the one this Barn writes, so an editor may check by old rules; run barn init`
- `recipe <name> when.<key>: no TASK.md has "<key>" (did you mean "<known key>"?)`

A warning about a recipe starts with `recipe <name>`. A handler's script that exists but can't run is a `fail` line, not a warning: `<path> isn't executable (chmod +x)`.

## Bad arguments (exit 2)

- `argument --var: invalid value: '…' (want KEY=VALUE, KEY of a-z, 0-9 and _)`
- `argument --tail: must be 0 or more`, on `barn events`
- `argument --since: invalid value: '…' (want how long ago, such as 30m, 3d or 2h40m, or a time, such as 2026-12-20, 2026-12-20T14:30 or 2026-12-20T14:30:15+01:00)`, and the same for `--until`, on `barn events`
- `argument --since: <number> looks like an epoch time: give a date or timestamp, such as 2026-12-21T23:00:00Z, or a duration with a unit`, and the same for `--until`, for a bare number of 1000000000 or more
- `argument --every: not a duration: "…" (write 20s, 30m, 2h, 3d, 2h40m50s, or a number of seconds)`, on `barn watch`
- `argument --until: not allowed with argument --follow`, on `barn events`
- `argument --status: not allowed with argument task`, and the same for `--all`, on `barn validate`
- `quote the text, as in barn new fix-login "Fix the login redirect"`, for a text in more than one argument, on `barn new`
- `argument --account: not allowed without argument --start`, and the same for `--folder` and `--no-open`, on `barn new`
- `--on was renamed: use --account` and `--in was renamed: use --folder`, on `barn start` and `barn new`
- `--to was removed: give the account after the task, as in barn switch fix-login codex:work`, on `barn switch`
- `-n was renamed: use --tail`, on `barn events`
- `takes no args after --`, for a command that doesn't launch
- `args after --: <flag> is set by Barn; remove it`, on `barn start`, `barn switch`, `barn reopen` and `barn new --start`. [Args](config/accounts.md#args) lists the flags
