<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn new`

Creates a task.

```text
barn new <name> [<text>] [--set KEY=VALUE] [--start] [--account ACCOUNT] [--work-dir DIR] [--no-open] [--recipe NAME] [--no-recipe NAME] [-- <args>]
```

It makes `<name>/` in your [tasks folder](../files.md#tasks-folder), with a `TASK.md` holding the name and the text.

Give only a sentence and Barn names the task after its first words. It adds `-2` when that name is taken.

`--set repo=web` writes a key in the header of its `TASK.md`, which a recipe can [match](../../concepts/recipes.md#matching). It's repeatable, and each value is plain text.

`--start` also [starts the task](start.md).

| Argument    | Description                                                   |
| ----------- | ------------------------------------------------------------- |
| `<name>`    | The task's name, or its text alone                            |
| `<text>`    | What the task is, in quotes                                   |
| `-- <args>` | Arguments for the harness, passed as they are, with `--start` |

| Option              | Description                                                            |
| ------------------- | ---------------------------------------------------------------------- |
| `--set KEY=VALUE`   | Set a key in its `TASK.md`, such as repo=web (repeatable)              |
| `--start`           | Start the task once it is created                                      |
| `--account ACCOUNT` | The account to start it on, such as `claude-code:work`, with `--start` |
| `--work-dir DIR`    | The folder its session works in, with `--start`                        |
| `--no-open`         | Don't open the session, with `--start`                                 |
| `--recipe NAME`     | Add this recipe to the ones that match (repeatable)                    |
| `--no-recipe NAME`  | Leave out this recipe and its includes (repeatable)                    |
