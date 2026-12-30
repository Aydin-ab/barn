<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn list`

Lists the tasks to do and in progress.

```text
barn list [--all] [--status todo|in_progress|done]
```

It sorts them by status, then oldest first.

| Option            | Description                                                           |
| ----------------- | --------------------------------------------------------------------- |
| `--all`           | Add the done tasks                                                    |
| `--status STATUS` | Show only the tasks with this status: `todo`, `in_progress` or `done` |
