<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn restore`

Brings back sessions that stopped.

```text
barn restore [<task>...]
```

Run it after a reboot or a crash. It resumes each task *in progress* whose session stopped, or only the tasks you name.

It runs `check_launch` for each one, and `setup_folder` too if the session's folder is gone. It then resumes the session with the `continue_message` message, or starts a new one when the harness can't resume it.

The sessions stay in the background until you open them with `barn attach`. Tasks on harnesses that [can't restore](../harnesses.md) are skipped unless you name them.

It prints a line for each task it restores, and `Nothing to restore.` when there's none. A failed task prints its error and the others go on, then Barn exits 1.

| Argument | Description                         |
| -------- | ----------------------------------- |
| `<task>` | Task name, or a unique start of one |
