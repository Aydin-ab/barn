<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn start`

Starts a task.

```text
barn start <task> [--account ACCOUNT] [--work-dir DIR] [--no-open] [--recipe NAME] [--no-recipe NAME] [-- <args>]
```

It moves the task from *to do* to *in progress*. It runs the [steps](../../concepts/steps.md#all-steps) `choose_account`, `check_launch`, `setup_folder` and `start_message`, starts the session, then runs `open_session`.

`--account` skips `choose_account`, and `--work-dir` skips `setup_folder`.

| Argument    | Description                                   |
| ----------- | --------------------------------------------- |
| `<task>`    | Task name, or a unique start of one           |
| `-- <args>` | Arguments for the harness, passed as they are |

| Option              | Description                                            |
| ------------------- | ------------------------------------------------------ |
| `--account ACCOUNT` | The account to start it on, such as `claude-code:work` |
| `--work-dir DIR`    | The folder its session works in                        |
| `--no-open`         | Don't open the session once it starts                  |
| `--recipe NAME`     | Add this recipe to the ones that match (repeatable)    |
| `--no-recipe NAME`  | Leave out this recipe and its includes (repeatable)    |
