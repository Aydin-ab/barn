<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn switch`

Moves a task to another account.

```text
barn switch <task> <account> [--no-open] [--recipe NAME] [--no-recipe NAME] [-- <args>]
```

The task stays *in progress*. Barn runs `check_launch` and `continue_message`, stops the current session if the harness can, and starts a new session on the other account in the same folder.

`setup_folder` picks a new folder first if that folder is gone.

| Argument    | Description                                     |
| ----------- | ----------------------------------------------- |
| `<task>`    | Task name, or a unique start of one             |
| `<account>` | The account to move it to, such as `codex:work` |
| `-- <args>` | Arguments for the harness, passed as they are   |

| Option             | Description                                         |
| ------------------ | --------------------------------------------------- |
| `--no-open`        | Don't open the new session                          |
| `--recipe NAME`    | Add this recipe to the ones that match (repeatable) |
| `--no-recipe NAME` | Leave out this recipe and its includes (repeatable) |
