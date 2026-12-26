# Task commands


A [task](../config/tasks.md) is a folder in your [tasks folder](../files.md#your-tasks-folder) that holds a `TASK.md`.

## `barn new`

`barn new` creates a task.

```text
barn new <name> ["<text>"] [--start [--account H:A] [--work-dir DIR] [--no-open] [-- <args>]]
```

It runs the `intake` step, which makes `<name>/` in your tasks folder and writes its `TASK.md` from the text:

```sh
barn new fix-login "Fix the login redirect"
```

If you give only a sentence, Barn names the task after its first words and adds `-2` when that name is taken:

```sh
barn new "fix the typo in README"    # names it fix-the-typo-in-readme
```

`--start` also starts the task and lets you use the `--account`, `--work-dir`, `--no-open` and `-- <args>` options of `barn start`. See [Shared options](index.md#shared-options) for `--recipe` and `--var`.

If you set an `intake` handler, it writes `TASK.md` instead of Barn and gets the text in the `BARN_TEXT` [variable](../config/variables.md).

Event: `task.created`.

## `barn list` (`barn ls`)

`barn list` shows the tasks *to do* and *in progress*. It sorts them by status and puts the oldest first within each one.

```text
barn list [--all] [--status todo|in_progress|done]
```

You can add the *done* tasks with `--all` or show only one status with `--status`.

`--json` adds each task's `TASK.md` keys under `frontmatter`.

## `barn show`

`barn show` prints a task's `TASK.md` followed by its status, account, folder, time since start and sessions.

```text
barn show <task>
```

It also lists the recipes in effect and gives the reason for each one as `default`, `match: <key>`, `picked`, `dropped` or `included by <name>`.

## `barn cd`

`barn cd` prints the path of a task's folder.

```text
barn cd <task>
```

You can go there with `cd "$(barn cd fix-login)"` or add [a small shell function](../../install.md#change-folder-with-barn-cd) so `barn cd` changes the folder itself.

## `barn validate`

`barn validate` checks your `TASK.md` files for mistakes.

```text
barn validate [<task> | --all | --status todo|in_progress|done]
```

By default, it checks the tasks *to do* and *in progress*. You can also check a single task by name, one status with `--status` or every task with `--all`.

It exits 1 on any error. It also warns about a key that looks like a misspelling of one Barn reads:

```text
fix-login: warning: unknown key workdir (did you mean work_dir?)
```

Barn never flags any other key you add.

## `barn rm`

`barn rm` deletes a task that is *to do* or *done*.

```text
barn rm <task>
```

You have to give the task's exact name.

Event: `task.removed`.
