<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn doctor`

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

It prints an `ok` or `fail` line for each check and exits 1 on any `fail`.

A `TASK.md` key that looks misspelled gets a warning, such as `unknown key workdir (did you mean work_dir?)`. Barn ignores any other key you add.

| Argument | Description                      |
| -------- | -------------------------------- |
| `<task>` | Check only this task's `TASK.md` |
