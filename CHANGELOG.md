# Changelog

Notable changes to Barn, newest first.

## Unreleased

## 0.1.0 (2026-12-22)

The first public release.

The first public release.

- Tasks are folders in `~/Tasks` (to do, in progress, done), each with a `TASK.md`; `barn new`, `barn validate` and `barn rm` manage them.
- `barn` shows what's in progress, on which account and for how long, what's to do, and each account's usage and limits.
- A task starts as Claude Code's, Codex's or Grok Build's own background session, on the account you pick; `barn attach` opens it again, and `barn switch` moves it to another account, by hand or at a usage limit.
- Every opinionated step of a command is a handler you can replace with a shell command or a prompt. Recipes bundle handlers, picked per task or applied by `when` rules on `TASK.md`, with `--var` values and inputs.
- Cookbooks share recipes: a folder or git repo in `cookbooks_dir`, with `includes` and `barn recipe show`.
- Events and their handlers, `barn watch` for harness events, and `barn doctor` to check the setup.
- Every command takes `--json` and prints one JSON object.
- A shell handler runs as written and gets the run's values as `BARN_` environment variables (`BARN_TASK`, `BARN_TEXT`, `BARN_VAR_<KEY>`, …), never pasted into the command, so the shell doesn't read a task's text or a `--var` as code. A recipe's shell commands also get `BARN_RECIPE` and `BARN_INPUT_<NAME>`.
- On a terminal, `barn` fits each table to the terminal's width, cutting long folders, then Waiting on, with `…`; task names are never cut, and piped output and `--json` stay whole.
- Usage percentages in text round down, so 99.6% reads 99% and only a window at its limit reads 100%; `--json` keeps the exact number.
- A config named by `--config` or `BARN_CONFIG` that doesn't exist is `E005` (`no such file`) instead of quietly meaning the defaults; a missing file at the default path still means the defaults.
- A `switch_to` handler anywhere but `on_limit`, on another step or on an event, in the config or a recipe, is `E005` when it loads instead of failing only when it runs.
- `takes no args after --` prints the command's usage and exits 2, as every other bad argument does.
- **Breaking:** `[harness.<h>] options` is now `args`, a list of strings, and reaches every session Barn launches on that harness, a prompt handler's included. `options` there is `E005`: `harness.<h>.options was renamed: write args`.
- A recipe may carry `[harness.<h>]` with `args`, for the task's own sessions on that harness while it's in effect; any other key there is `E005`. A prompt handler takes `args` for its session.
- **Breaking:** the `options` step is gone, so there are nine steps; `options` under `[steps]` is `E005`. Args come in order: the config's, each recipe's, then `-- <args>` or the prompt handler's. `$NAME` and `${NAME}` in an item are filled in at launch (`BARN_TASK`, `BARN_TASK_PATH`, `BARN_ON`, a recipe's own `BARN_RECIPE` and `BARN_INPUT_<NAME>`, else Barn's environment), with no shell: each item stays one argument. Help and docs say `-- <args>`.
- **Breaking:** a handler is always a table. A plain string on a step or an event, alone or in a list, in the config or a recipe, is `E005`, which says what to write: `{ shell = "<command>" }`.
- **Breaking:** the `prompt` and `handoff` steps take a message table: `skill`, which starts with `/`, and at most one of `text`, `file` and `shell`, as in `prompt = { skill = "/work-on-task", text = "$BARN_TASK_PATH" }`. `{ shell = "…" }` alone works as before. `barn doctor` checks that a message's `file` exists.
- **Breaking:** each value has one name, everywhere: prompts, messages, `on`, `switch_to` and `args` take the `$BARN_…` names that shell commands get, such as `$BARN_TASK`, instead of `{…}` placeholders. An old placeholder, such as `{task}` or `${var.budget}`, is `E005` with the name to write, and so is a `$BARN_` name Barn doesn't know. `$$` is a literal `$`, other `$NAME`s in a prompt stay as written, and braces are plain text, with no `{{ }}` escaping. `barn doctor` warns about an unknown `$BARN_` name in a shell command.
- `barn recipe show` lists a recipe's `[harness.<h>] args` as written, one line per harness; `--json` gives them under `args`.
- `type` and `created` are optional in `TASK.md`, and an empty one counts as not given; `type` may be any text, `barn new --type` included; a task without `created` sorts after the dated ones.
- `barn events --task` takes a current task's exact name, then an exact name in the log, such as a removed task's, then a unique prefix of a current task, as the other commands do. Its columns line up when a name has wide characters, and a `task.switched` line names each account once: the new one in the account column, then `from <old account>`.
- An account found not installed or not signed in is checked again each time, so signing in shows at once.
- A Claude Code usage read that exits non-zero still counts when its output reports the limit, so `barn watch` sees it.
- `barn attach` is `E013` when the session id in `.barn.json` isn't one of the harness's, instead of opening the harness's own session picker.
- `barn validate` warns when `depends_on` names the task itself or makes a cycle, reading each `TASK.md` once.
- `barn list` and the dashboard mark a `depends_on` name with no task as `(missing)`; `barn list --json` and `barn status --json` list them in `missing`.
- `barn new` says when it added `-2` because the name was taken.
- `barn events -n` refuses a negative number.
- `barn config` shows each path as Barn uses it, with `~` for the home folder.
- `barn accounts` heads its last column `Note`: `at limit`, or why an account can't run tasks, such as `not installed`; `--json` keeps the probe's full `detail`.
- `barn validate <task>` says `<task> is valid.` when it finds no problems.
- **Breaking:** the account and the folder have clear names. `--on` is now `--account` and `--in` is `--folder`, on `barn start` and `barn new --start`, and `barn switch` takes the account after the task: `barn switch fix-login codex:work`. In the config, `default_on` is now `default_account`, a prompt handler's `on` is `account`, and `$BARN_ON` is `$BARN_ACCOUNT`. The dashboard and `barn show` say `Account`, and `--json` says `account` instead of `on`. Each old option exits 2 and each old config name is `E005`, with what to write. Barn can't see inside a script that a handler runs: one that reads `BARN_ON` must switch to `BARN_ACCOUNT`.
- **Breaking:** `barn new <name> "<text>"` takes the text as one argument; more words exit 2 instead of being joined.
- **Breaking:** `barn validate` checks to do and in progress, as `barn list` does; `--all` checks every folder and `--status` one. It says what it checked. `barn doctor` still checks every `TASK.md`.
- **Breaking:** `barn events -n` is now `--tail`. `--since` and `--until` pick a range by how long ago (`30m`, `3d`, `2h40m`), a date, or a date and time with an optional zone, such as the `at` that `--json` prints, and `--tail 0 --follow` shows only new events.
- Every duration takes the same forms, in `usage_every`, `[watch] every`, `barn watch --every`, and `barn events --since` and `--until`: days (`3d`), and several units together (`2h40m50s`, `1d6h`), the last unit optional (`3h40` is `3h40m`).
- **Breaking:** a duration with a space, a `_`, a sign or an exponent, such as `"30 m"`, `"1_000"`, `"+5s"` or `"1e3s"`, is refused, and so is one over about 292 years.
- `barn config` prints `watch.every` in full, such as `2592000s` for `30d`, so it can be pasted back.
- **Breaking:** an unknown key under `[watch]` or `[harness.<h>]`, such as `usage_evry`, is `E005`, and so is a `dir` under `[harness.fake]` that isn't a string.
- **Breaking:** a `usage_every` that isn't a duration is `E005`, as `[watch] every` is, instead of a warning and 15 minutes.
- **Breaking:** a config with a mistake that is certain to break is `E005` when it loads, with what to write: an account that isn't under `[accounts]` (in `default_account`, a prompt handler's `account` or `switch_to`; in a recipe, when it's in effect for the command), a flag in `args` that Barn sets itself, such as Claude Code's `--resume`, a key under `[recipe."<name>"]` that the recipe doesn't declare, and a `task.` or `barn.` event kind Barn doesn't raise; in the config and in recipes. After `--`, such a flag is a bad argument (exit 2). `barn doctor` fails a handler script that isn't executable, and warns about likely mistakes: accounts sharing a sign-in folder, a limit handler that can't run, a secret in `args`, a mistyped `when` key, a skill only some accounts have, an undefined account in a recipe that isn't listed, reads or polls too close together, and an event kind no harness raises. An unknown name close to a known one gets `(did you mean "…"?)`.
- A JSON Schema for `config.toml` and one for `recipe.toml`, so an editor marks mistakes as you type: `barn config --schema` and `barn recipe schema` print them, and `barn init` writes both next to the config and starts it with a `#:schema` line, which Taplo and Even Better TOML read. With a config already there, `barn init` now refreshes both files, makes any missing status folder, keeps the config and exits 0, instead of `E005`; `--force` still replaces it, and `--json` lists the files written under `wrote`. `barn doctor` warns when a schema file is out of date.
- Tab completion for fish and zsh: `barn completion fish|zsh` prints the script. It completes commands, options and their values: the tasks a command can take, accounts, recipes, event kinds, statuses, folders and files.
- A missing task, `barn switch` account or `barn recipe show` name opens [fzf](https://github.com/junegunn/fzf), when it's installed and Barn runs on a terminal, to pick one from what Tab offers. The install page has a function for fish and zsh that makes `barn cd` change folder.
