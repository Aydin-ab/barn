<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn reset`

Puts a task back in to do.

```text
barn reset <task> [--keep-session] [--recipe NAME] [--no-recipe NAME]
```

It moves the task from *in progress* back to *to do*. It stops the session unless you add `--keep-session`, and prints whether it stopped or still runs.

| Argument | Description                         |
| -------- | ----------------------------------- |
| `<task>` | Task name, or a unique start of one |

| Option             | Description                                         |
| ------------------ | --------------------------------------------------- |
| `--keep-session`   | Leave the session running                           |
| `--recipe NAME`    | Add this recipe to the ones that match (repeatable) |
| `--no-recipe NAME` | Leave out this recipe and its includes (repeatable) |
