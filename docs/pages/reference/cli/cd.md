<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn cd`

Prints a task's folder.

```text
barn cd <task>
```

Change to it with `cd "$(barn cd fix-login)"`, or add [a shell function](../../install.md#change-folder-with-barn-cd) so that `barn cd` changes the folder itself.

| Argument | Description                         |
| -------- | ----------------------------------- |
| `<task>` | Task name, or a unique start of one |
