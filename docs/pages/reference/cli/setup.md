# Setup commands

Use these to set Barn up and keep it working.

They write a starter config, check your setup, print or edit your config, and add tab completion.

## `barn init`

Sets Barn up.

```text
barn init [--force]
```

It writes a starter config. When `claude` is on your `PATH`, the config has a `claude-code:default` account at `~/.claude`. It also writes the schemas `config.schema.json` and `recipe.schema.json` next to the config, and makes your tasks folder.

When a config exists, it keeps it, refreshes the two schema files, makes the tasks folder if it's missing, and says so. `--force` replaces the config.

`--json` gives `config`, `tasks_dir` and `wrote`, the paths of the files it wrote.

## `barn doctor`

Checks your setup.

```text
barn doctor
```

Each line starts with `ok` or `fail`, and it exits 1 on any `fail`. A warning goes to stderr as `barn: warning: …` and doesn't change the exit code. See [Errors](../errors.md#doctor-failures-and-warnings) for its failures and warnings.

It checks:

- your config, your tasks folder and each account, installed and signed in.
- the handlers: each script must exist and be executable, and each bare command must be on your `PATH`.
- each recipe: its folder, `recipe.toml`, its scripts, its `match`, and no list on a step that answers.
- each listed recipe's inputs and accounts, with its includes.
- every `TASK.md`.

## `barn config`

Prints your config.

```text
barn config [--path] [--edit] [--schema]
```

It prints the config Barn uses, defaults included, as TOML you could paste back. Comments after it list every recipe, with its description and `match`. Paths show as Barn uses them, with `~` for your home folder.

- `--path` prints the config file's path.
- `--edit` opens it in `$EDITOR`.
- `--schema` prints the [JSON Schema](../config/index.md#schemas) of `config.toml`, without reading your config. With `--json`, it's under `schema`.

## `barn completion`

Prints a tab-completion script.

```text
barn completion fish|zsh
```

Put it [where your shell looks](../../install.md#set-up-tab-completion). The script asks `barn` on every Tab, so it stays right when Barn or your config changes. With `--json`, the script is in `script` and the shell in `shell`.

Tab completes:

- commands and their options, each with its help line.
- a `<task>`: the tasks in the statuses the command takes, such as *to do* for `barn start`.
- accounts, installed recipes and cookbooks, event kinds, the `--var` keys the config and recipes declare, and the values of `--status` and `--priority`.
- the sessions of the task before it, for `--session`.
- folders for `--folder`, and files for `--config` and after `--` on `start`, `switch`, `reopen` and `new --start`.

Tab only reads files: it runs no harness or handler, and changes nothing.
