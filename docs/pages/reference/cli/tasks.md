<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# Task commands

A [task](../../concepts/tasks.md) is a folder in your [tasks folder](../files.md#your-tasks-folder) that holds a `TASK.md`.

## `barn new`

Creates a task.

```text
barn new <name> [<text>] [--start] [--account ACCOUNT] [--work-dir DIR] [--no-open] [--recipe NAME] [--no-recipe NAME] [-- <args>]
```

It runs the `write_task` [step](../../concepts/steps.md#all-steps), which makes `<name>/` in your [tasks folder](../files.md#your-tasks-folder) and writes its `TASK.md` from the text.

Give only a sentence and Barn names the task after its first words. It adds `-2` when that name is taken.

`--start` then starts the task, as `barn start` [does](sessions.md#barn-start).

| Argument    | Description                                                   |
| ----------- | ------------------------------------------------------------- |
| `<name>`    | The task's name, or its text alone                            |
| `<text>`    | What the task is, in quotes                                   |
| `-- <args>` | Arguments for the harness, passed as they are, with `--start` |

| Option              | Description                                                            |
| ------------------- | ---------------------------------------------------------------------- |
| `--start`           | Start the task once it is created                                      |
| `--account ACCOUNT` | The account to start it on, such as `claude-code:work`, with `--start` |
| `--work-dir DIR`    | The folder its session works in, with `--start`                        |
| `--no-open`         | Don't open the session, with `--start`                                 |
| `--recipe NAME`     | Add this recipe to the ones that match (repeatable)                    |
| `--no-recipe NAME`  | Leave out this recipe and its includes (repeatable)                    |

## `barn list`

Lists the tasks to do and in progress.

```text
barn list [--all] [--status todo|in_progress|done]
```

It sorts them by status, oldest first within each status.

| Option            | Description                                                           |
| ----------------- | --------------------------------------------------------------------- |
| `--all`           | Add the done tasks                                                    |
| `--status STATUS` | Show only the tasks with this status: `todo`, `in_progress` or `done` |

## `barn show`

Shows a task.

```text
barn show <task>
```

It prints the task's `TASK.md`, then its status, account, folder, time since start and sessions. The recipes in effect come last, each with the reason it applies.

| Argument | Description                         |
| -------- | ----------------------------------- |
| `<task>` | Task name, or a unique start of one |

## `barn edit`

Opens a task's `TASK.md` in your editor.

```text
barn edit <task>
```

It opens the task's `TASK.md` in `$EDITOR`, or in `vi` when `$EDITOR` is unset.

`--json` prints the command it would run instead of running it.

| Argument | Description                         |
| -------- | ----------------------------------- |
| `<task>` | Task name, or a unique start of one |

## `barn cd`

Prints a task's folder.

```text
barn cd <task>
```

Change to it with `cd "$(barn cd fix-login)"`, or add [a shell function](../../install.md#change-folder-with-barn-cd) so that `barn cd` changes the folder itself.

| Argument | Description                         |
| -------- | ----------------------------------- |
| `<task>` | Task name, or a unique start of one |

## `barn remove`

Deletes a task.

```text
barn remove <task>
```

It deletes the task's folder. The task must be *to do* or *done*.

| Argument | Description           |
| -------- | --------------------- |
| `<task>` | The task's exact name |

## Next

- [Session commands](sessions.md): start, switch, restart and finish a task's sessions.
