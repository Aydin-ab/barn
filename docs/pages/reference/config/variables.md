# Variables

Variables tell a handler which task it runs for and anything else it needs. Their names start with `BARN_`, such as `BARN_TASK` for the task's name.

Use them as `$BARN_TASK` in shell commands, prompts, messages and [other fields](#where-you-can-use-them).

## Built-in variables

| Name | Value | When it's set |
|---|---|---|
| `BARN_TASK` | The task's name | Always, but empty for an event with no task |
| `BARN_TASK_PATH` | The task's folder | Always, but empty for an event with no task |
| `BARN_ACCOUNT` | The account, such as `claude-code:work`. In `args`, it's the account a session launches on | Once the task or event has one |
| `BARN_SESSION` | The session's id. In `handoff`, it's the id of the session being left | When there's one |
| `BARN_TEXT` | The text given to `barn new` | The `intake` step |
| `BARN_COMMAND` | The launching command: `start`, `switch`, `reopen`, `restore`, or `watch` for a switch at a limit | The `launch` step |
| `BARN_ATTACH` | The command that attaches to the session | The `open` step |
| `BARN_EVENT` | The event's kind, such as `task.finished`. In a step, it's `step.<step>` | Always |
| `BARN_STEP` | The step's name | In a step, and empty in an event handler |
| `BARN_RECIPE` | The recipe's folder | In a recipe |

## Your own variables

| Name | Value | When it's set |
|---|---|---|
| `BARN_VAR_<KEY>` | A `--var`: `--var ticket=AB-12` gives `BARN_VAR_TICKET` | When the command got it and the handler's file [declares it](#vars) |
| `BARN_INPUT_<NAME>` | One of the recipe's [inputs](recipes.md#inputs) | In a recipe that declares it |

### `[vars]`

Your config and each recipe declare their handlers' `--var` keys under `[vars]`, one per line:

```toml
[vars]
ticket = { description = "the ticket the task is for" }
```

A handler gets only the vars its own file declares. A var has no default, so it's empty when the command didn't get it.

## Where you can use them

| Where | Variables |
|---|---|
| A shell command | Every variable is in its environment, except a `--var` that the command doesn't name |
| A prompt handler's `prompt`, a message's `text` or `file` path | Every variable |
| A message's `skill`, a handler's `account` or `switch_to` | Only a recipe's own: `BARN_RECIPE` and `BARN_INPUT_<NAME>` |
| `args` | Only `BARN_TASK`, `BARN_TASK_PATH`, `BARN_ACCOUNT` and a recipe's own, because [arguments](accounts.md#harness-arguments) show in the process list |

- A name with no value is empty, such as `$BARN_TEXT` outside `intake`.
- Outside a shell command, `$$` is a literal `$`, so `$$BARN_TASK` sends the text `$BARN_TASK`.
- A `--var` reaches only the shell commands that name it and the programs they start. It never reaches a session's environment.
- Keep a secret `--var` out of prompts and messages too, since the harness keeps each session's prompts on disk.
