<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn attach`

Opens a task's session in this terminal.

```text
barn attach <task> [--session ID]
```

It opens the session in the folder it works in, and resumes it if it stopped. It works on any started task, even a *done* one.

`--json` prints the command it would run and its folder instead of attaching.

| Argument | Description                         |
| -------- | ----------------------------------- |
| `<task>` | Task name, or a unique start of one |

| Option         | Description                                          |
| -------------- | ---------------------------------------------------- |
| `--session ID` | An earlier session: its id, or a unique start of one |
