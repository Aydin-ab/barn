# Task commands

Use these to write down, find, check and delete tasks.

A [task](../config/tasks.md) is a folder with a `TASK.md`, in your [tasks folder](../files.md#your-tasks-folder).

## `barn new`

Run it when you have work for an agent.

```text
barn new <name> ["<text>"] [--start [--account H:A] [--work-dir DIR] [--no-open] [-- <args>]]
```

It runs the `intake` step, which makes `<name>/` in your tasks folder and writes its `TASK.md` from the text:

```sh
barn new fix-login "Fix the login redirect"
```

Given only a sentence, Barn names the task from its first words. It adds `-2` when that name is taken:

```sh
barn new "fix the typo in README"    # names it fix-the-typo-in-readme
```

`--start` starts the task in the same command, and allows `start`'s `--account`, `--work-dir`, `--no-open` and `-- <args>`. See [Shared options](index.md#shared-options) for `--recipe` and `--var`.

An `intake` handler writes `TASK.md` instead. It gets the text in the `BARN_TEXT` [variable](../config/variables.md).

Event: `task.created`.

## `barn list` (`barn ls`)

Run it to see your tasks.

```text
barn list [--all] [--status todo|in_progress|done]
```

It shows the tasks *to do* and *in progress*, sorted by status, then oldest first. `--all` adds *done*, and `--status` shows one status.

`--json` adds each task's `TASK.md` keys under `frontmatter`.

## `barn show`

Run it to check on one task.

```text
barn show <task>
```

It prints the task's `TASK.md`, then its status, account, folder, time since start and sessions. It also lists the recipes in effect, each with its reason: `default`, `match: <key>`, `picked`, `dropped` or `included by <name>`.

## `barn cd`

Run it to go to a task's folder.

```text
barn cd <task>
```

Use it as `cd "$(barn cd fix-login)"`, or add [a small shell function](../../install.md#change-folder-with-barn-cd) so `barn cd` changes the folder itself.

## `barn validate`

Run it to catch mistakes in your `TASK.md` files.

```text
barn validate [<task> | --all | --status todo|in_progress|done]
```

With no argument, it checks the tasks *to do* and *in progress*. A task name checks only that task.

`--status` checks one status, and `--all` every task.

It exits 1 on any error. It also warns about a key that looks like a misspelling of one Barn reads:

```text
fix-login: warning: unknown key craeted (did you mean created?)
```

Other keys are yours, and never flagged.

## `barn rm`

Run it to delete a task you no longer need.

```text
barn rm <task>
```

It takes the exact name of a task *to do* or *done*.

Event: `task.removed`.
