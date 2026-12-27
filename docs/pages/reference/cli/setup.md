# Setup commands


## `barn init`

`barn init` writes a starter config. You run it once after you install Barn.

```text
barn init [--force]
```


Each [supported harness](../harnesses.md) on your `PATH` gets a `default` account at its usual folder, such as `claude-code:default` at `~/.claude`. The first one in that list becomes your default account.

It also creates your tasks folder and writes the schemas `config.schema.json` and `recipe.schema.json` next to the config.

If you already have a config, Barn keeps it and tells you so. You can replace it with `--force`.

Either way, Barn refreshes the two schema files and creates the tasks folder if it's missing.

With `--json`, it prints `config`, `tasks_dir` and `wrote`. The `wrote` key lists the paths of the files it wrote.

## `barn doctor`

`barn doctor` checks your setup. You can run it after you change something or when a command fails.

```text
barn doctor [<task>]
```

It exits 1 on any `fail`:

```text
ok   config: /home/you/.config/barn/config.toml
ok   config not writable by others: /home/you/.config/barn/config.toml is mode 0600
ok   tasks_dir: /home/you/barn-tasks
fail account claude-code:default: not signed in
ok   tasks valid: 0 tasks, 0 warnings
```

It checks:

- your config, your tasks folder and whether each account is installed and signed in.
- the handlers: each script must exist and be executable, and each bare command must be on your `PATH`.
- each recipe: its folder, `recipe.toml`, scripts and `match`.
- each listed recipe's inputs and accounts, with its includes.
- each view: its folder, `view.toml`, script and inputs.
- every `TASK.md`, with a `fail` line for each mistake.

With a task's name, it checks only that task's `TASK.md`:

```text
ok   task fix-login: valid
```

It also warns about a key that looks like a misspelling of one Barn reads, and never flags any other key you add:

```text
barn: warning: fix-login: unknown key workdir (did you mean work_dir?)
```

## `barn config`

`barn config` shows your config or opens it for editing.

```text
barn config [--path] [--edit] [--schema]
```

It prints the config Barn uses with its defaults, as TOML you could paste back.

Paths show as Barn uses them, with `~` for your home folder. Comments after the config list every recipe with its description and `match`, then every view.

- `--path` prints the config file's path.
- `--edit` opens it in `$EDITOR`.
- `--schema` prints the [JSON Schema](../config/index.md#schemas) of `config.toml`, without reading your config. With `--json`, it's under `schema`.

## `barn completion`

`barn completion` prints a tab-completion script for your shell.

```text
barn completion fish|zsh
```

Put the script [where your shell looks](../../install.md#set-up-tab-completion). You never need to regenerate it because it asks `barn` each time.

With `--json`, the script is in `script` and the shell in `shell`.
