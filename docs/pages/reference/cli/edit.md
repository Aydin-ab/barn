<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn edit`

Opens a task's `TASK.md` in your editor.

```text
barn edit <task>
```

It uses `$EDITOR`, or `vi` when it's unset.

`--json` prints the command it would run instead of running it.

| Argument | Description                         |
| -------- | ----------------------------------- |
| `<task>` | Task name, or a unique start of one |
