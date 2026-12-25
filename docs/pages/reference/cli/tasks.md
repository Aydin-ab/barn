# Task commands

Use these to write down, find, check and delete tasks.

A task is a folder with a [`TASK.md`](../files.md#taskmd), in your tasks folder.

## `barn new`

Creates a task.

```text
barn new <name> ["<text>"] [--from LINK] [--type T] [--priority P] [--due YYYY-MM-DD] [--start [--account H:A] [--folder DIR] [--no-open] [-- <args>]]
```

It runs the `intake` step, which makes `<name>/` in your tasks folder with a `TASK.md`. A name takes lowercase letters, digits and `-`. Put the text in quotes, as one argument.

- `--from` keeps a link the task came from.
- `--type` is any text, such as `coding` (`other` by default).
- `--priority` is `low`, `medium` (the default) or `high`.
- `--due` is a date, `YYYY-MM-DD`.
- `--start` starts the task in the same command, and allows `start`'s `--account`, `--folder`, `--no-open` and `-- <args>`.
- See [Shared options](index.md#shared-options) for `--recipe` and `--var`.

An `intake` handler writes `TASK.md` instead, with the text and flags as [variables](../config/variables.md), such as `$BARN_TEXT`.

When the first argument is several words, as in `barn new "fix the typo in README"`, Barn names the task from its first words, here `fix-the-typo-in-readme`, and adds `-2` when that name is taken.

Event: `task.created`.

## `barn list` (`barn ls`)

Lists tasks.

```text
barn list [--all] [--status todo|in-progress|done]
```

It shows the tasks *to do* and *in progress*. `--all` adds *done*, and `--status` shows one status. Tasks sort by status, priority, due date, then creation day.

A task whose `depends_on` isn't done shows what it's waiting on, and a name no task has shows as `<name> (missing)`. With `--json`, `missing` lists those names.

## `barn show`

Shows one task.

```text
barn show <task>
```

It prints the task's `TASK.md`, then its status, account, folder, time since start and sessions. It also lists the recipes in effect, each with its reason: `default`, `match: <key>`, `picked`, `dropped` or `included by <name>`.

## `barn cd`

Prints a task's folder.

```text
barn cd <task>
```

Use it as `cd "$(barn cd fix-login)"`, or add [a small shell function](../../install.md#change-folder-with-barn-cd) so `barn cd` changes the folder itself.

## `barn validate`

Checks tasks' `TASK.md` files.

```text
barn validate [<task> | --all | --status todo|in-progress|done]
```

With no argument, it checks the tasks *to do* and *in progress*. `--status` checks one status, `--all` every task, and a task name that task.

It exits 1 on any error.

These are warnings:

- a `depends_on` that names the task itself (`depends_on names this task`) or makes a cycle through other tasks (`depends_on makes a cycle: a → b → a`).
- a key a typo away from one Barn reads: `unknown key prioirty (did you mean priority?)`. Any other key Barn doesn't read is yours and never flagged.

## `barn rm`

Deletes a task.

```text
barn rm <task> [-f]
```

It takes the exact name of a task *to do* or *done*, and refuses one that other tasks depend on unless you add `-f`.

Event: `task.removed`.
