<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn restart`

Stops a task's session and resumes it.

```text
barn restart <task> [--fresh] [--no-open] [--recipe NAME] [--no-recipe NAME] [-- <args>]
```

The task stays *in progress*. Barn runs `check_launch`, stops the session, then resumes it on the same account with the `continue_message` message. The session then picks up a harness update, and new [arguments](../../arguments.md) on a harness that [takes them on resume](../harnesses.md).

`--fresh` starts a new session instead, which gets the current arguments on every harness. `barn restart` refuses `-- <args>` without it on a harness that can't take them on resume.

Barn also starts a new session when the harness can't resume the last one. `setup_folder` picks a new folder first if the session's folder is gone.

| Argument    | Description                                   |
| ----------- | --------------------------------------------- |
| `<task>`    | Task name, or a unique start of one           |
| `-- <args>` | Arguments for the harness, passed as they are |

| Option             | Description                                         |
| ------------------ | --------------------------------------------------- |
| `--fresh`          | Start a new session instead of resuming this one    |
| `--no-open`        | Don't open the session                              |
| `--recipe NAME`    | Add this recipe to the ones that match (repeatable) |
| `--no-recipe NAME` | Leave out this recipe and its includes (repeatable) |
