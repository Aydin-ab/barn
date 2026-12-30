<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn reopen`

Takes a done task back to in progress.

```text
barn reopen <task> [--fresh] [--no-open] [--recipe NAME] [--no-recipe NAME] [-- <args>]
```

It moves the task from *done* back to *in progress*. It runs `check_launch`, then resumes the task's last session with the `continue_message` message.

It starts a new session instead with `--fresh`, or when the harness can't resume the last one. `setup_folder` picks a new folder first if the session's folder is gone.

A session you kept running at `barn finish` gets the message only on a harness that [takes messages mid-run](../harnesses.md). `barn reopen` refuses while that session runs on any other harness: try again once its turn ends, or add `--fresh`. It also refuses `-- <args>` without `--fresh` on a harness that can't [take them on resume](../harnesses.md).

| Argument    | Description                                   |
| ----------- | --------------------------------------------- |
| `<task>`    | Task name, or a unique start of one           |
| `-- <args>` | Arguments for the harness, passed as they are |

| Option             | Description                                                 |
| ------------------ | ----------------------------------------------------------- |
| `--fresh`          | Start a new session, and stop the last one if it still runs |
| `--no-open`        | Don't open the session                                      |
| `--recipe NAME`    | Add this recipe to the ones that match (repeatable)         |
| `--no-recipe NAME` | Leave out this recipe and its includes (repeatable)         |
