<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# Setup commands

## `barn init`

Writes a starter config.

```text
barn init [--force]
```

Run it once after you install Barn. Each [supported harness](../harnesses.md) on your `PATH` gets a `default` account at its usual folder, such as `claude-code:default` at `~/.claude`, and the first one becomes your default account.

It also creates your tasks folder if it's missing. It keeps a config you already have and says so, unless you add `--force`.

| Option    | Description                |
| --------- | -------------------------- |
| `--force` | Replace an existing config |

## `barn doctor`

Checks your setup, or one task's `TASK.md`.

```text
barn doctor [<task>]
```

It checks these:

- Your config, your tasks folder, and whether each account is installed and signed in.
- Your handlers' scripts and commands.
- Each recipe: its folder, `recipe.toml`, scripts and `match`, and each listed recipe's inputs, accounts and includes.
- Each view: its folder, `view.toml`, script and inputs.
- Every `TASK.md`.

It prints an `ok` or `fail` line for each check and exits 1 on any `fail`. Give a task's name to check only its `TASK.md`.

A `TASK.md` key that looks like a misspelling of one Barn reads gets a warning, such as `unknown key workdir (did you mean work_dir?)`. Barn ignores any other key you add.

| Argument | Description                      |
| -------- | -------------------------------- |
| `<task>` | Check only this task's `TASK.md` |

## `barn config`

Prints your config.

```text
barn config [--path] [--edit]
```

It prints the config Barn uses, with its defaults, as TOML you could paste back. Comments after it list every recipe with its description and `match`, then every view.

| Option   | Description                  |
| -------- | ---------------------------- |
| `--path` | Print the config file's path |
| `--edit` | Open the config in `$EDITOR` |

## `barn completion`

Prints a tab-completion script.

```text
barn completion <shell>
```

Put the script [where your shell looks](../../install.md#set-up-tab-completion). It asks Barn for every completion, so you never need to regenerate it.

| Argument  | Description |
| --------- | ----------- |
| `<shell>` | Fish or zsh |

## Next

- [Configuration files](../config/index.md): every key in your config, recipes and views.
