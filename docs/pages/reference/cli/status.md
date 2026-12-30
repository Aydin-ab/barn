<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn status` (`barn`)

Prints the dashboard.

```text
barn status [--view NAME] [--live] [--interval DURATION]
```

It shows Barn's board, or the [view](../../concepts/views.md) that `--view` or `default_view` names. The board has four sections:

- *In progress*: each task with its account, folder and running time, longest first. `(stopped)` marks a task whose session stopped.
- *To do*: each task, oldest first.
- *Done*: the last 5 tasks.
- *Accounts*: each account's sign-in state and [usage](accounts.md#usage-columns). `Limit` shows `at limit` when the account is at one.

A table too wide for the terminal is cut with `…` in its Folder column. Piped output and `--json` are never cut.

`--json` prints Barn's own board, so it doesn't combine with `--view`, `--live` or `--interval`.

| Option                | Description                                                                                                |
| --------------------- | ---------------------------------------------------------------------------------------------------------- |
| `--view NAME`         | Show this view instead of `default_view`                                                                   |
| `--live`              | Redraw whenever the dashboard changes, until Ctrl-C                                                        |
| `--interval DURATION` | Check this often, such as `30s` or `15m`, which turns on `--live` (default: the view's interval, or `30s`) |
