<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn finish`

Marks a task done.

```text
barn finish <task> [--force] [--keep-session] [--recipe NAME] [--no-recipe NAME]
```

It moves the task from *in progress* to *done*. It runs `check_finish` first: a [handler](../../concepts/handlers.md) that exits non-zero keeps the task *in progress* unless you add `--force`.

It then stops the session unless you add `--keep-session`, and prints whether the session stopped or still runs. Barn warns you and still finishes the task when the harness can't stop sessions.

| Argument | Description                         |
| -------- | ----------------------------------- |
| `<task>` | Task name, or a unique start of one |

| Option             | Description                                         |
| ------------------ | --------------------------------------------------- |
| `--force`          | Finish even when the `check_finish` step refuses    |
| `--keep-session`   | Leave the session running                           |
| `--recipe NAME`    | Add this recipe to the ones that match (repeatable) |
| `--no-recipe NAME` | Leave out this recipe and its includes (repeatable) |
