# Setup commands

Use these to set Barn up and keep it working.

They write a starter config, check your setup, print or edit your config, and add tab completion.

## `barn init`

Sets Barn up.

```text
barn init [--force]
```

It writes a starter config. Each [supported harness](../harnesses.md) on your `PATH` gets a `default` account at its usual folder, such as `claude-code:default` at `~/.claude`. The first one in that list becomes your default account.

It also writes the schemas `config.schema.json` and `recipe.schema.json` next to the config, and makes your tasks folder.

When a config exists, it keeps it and says so. It still refreshes the two schema files and makes the tasks folder if it's missing. `--force` replaces the config.

`--json` gives `config`, `tasks_dir` and `wrote`, the paths of the files it wrote.

## `barn doctor`

Checks your setup.

```text
barn doctor
```

Each line starts with `ok` or `fail`, and it exits 1 on any `fail`:

```text
ok   config: /home/you/.config/barn/config.toml
ok   config not writable by others: /home/you/.config/barn/config.toml is mode 0600
ok   tasks_dir: /home/you/barn-tasks
fail account claude-code:default: not signed in
ok   tasks valid: 0 tasks, 0 warnings
```

Warnings go to stderr as `barn: warning: …` and don't change the exit code.

It checks:

- your config, your tasks folder and each account, installed and signed in.
- the handlers: each script must exist and be executable, and each bare command must be on your `PATH`.
- each recipe: its folder, `recipe.toml`, scripts and `match`.
- each listed recipe's inputs and accounts, with its includes.
- each view: its folder, `view.toml`, script and inputs.
- every `TASK.md`.

## `barn config`

Prints your config.

```text
barn config [--path] [--edit] [--schema]
```

It prints the config Barn uses, defaults included. The output is TOML you could paste back. Comments after it list every recipe with its description and `match`, then every view. Paths show as Barn uses them, with `~` for your home folder.

- `--path` prints the config file's path.
- `--edit` opens it in `$EDITOR`.
- `--schema` prints the [JSON Schema](../config/index.md#schemas) of `config.toml`, without reading your config. With `--json`, it's under `schema`.

## `barn completion`

Prints a tab-completion script.

```text
barn completion fish|zsh
```

Put it [where your shell looks](../../install.md#set-up-tab-completion). It asks `barn` each time, so you never regenerate it. With `--json`, the script is in `script` and the shell in `shell`.
