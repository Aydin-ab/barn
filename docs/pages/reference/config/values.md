# Values

Barn passes each handler values such as the task's name, under the same name in a shell command and in every other field:

| Name | Value | When it's set |
|---|---|---|
| `BARN_TASK` | The task's name | Always, but empty for an event with no task |
| `BARN_TASK_PATH` | The task's folder | Always, but empty for an event with no task |
| `BARN_ACCOUNT` | The account, as `harness:account`, or in `args` the one the session launches on | Once the task or event has one |
| `BARN_SESSION` | The session's id, or for `handoff` the session being left | When there's one |
| `BARN_TEXT` | The text given to `barn new` | The `intake` step |
| `BARN_LINK` | The link given with `--from` | The `intake` step |
| `BARN_TYPE` | The `--type` given to `barn new` | The `intake` step |
| `BARN_PRIORITY` | The `--priority` given to `barn new` | The `intake` step |
| `BARN_DUE` | The `--due` given to `barn new`, as `YYYY-MM-DD` | The `intake` step |
| `BARN_COMMAND` | The launching command: `start`, `switch`, `reopen`, `restore`, or `watch` for a switch at a limit | The `launch` step |
| `BARN_ATTACH` | The command that attaches to the session | The `open` step |
| `BARN_EVENT` | The event's kind, such as `task.finished`, or `step.<step>` for a step | Always |
| `BARN_STEP` | The step's name | In a step, and empty in an event handler |
| `BARN_VAR_<KEY>` | A `--var`: `--var ticket=AB-12` gives `BARN_VAR_TICKET` | When the command got it and the handler's file declares it under [`[vars]`](#vars) |
| `BARN_RECIPE` | The recipe's folder | In a recipe |
| `BARN_INPUT_<NAME>` | One of the recipe's `[inputs]` | In a recipe that declares it |

## `[vars]`

Your config and each recipe declare under `[vars]` the `--var` keys their handlers take, one line each:

```toml
[vars]
ticket = { description = "the ticket the task is for" }
```

- A name is lowercase letters, digits and `_`, and `description` is required. A var has no default, so one the command didn't get is empty.
- A handler gets only the vars its own file declares: your config's handlers get the config's, and a recipe's handlers get the recipe's. Two files that declare the same name both get its value.
- Barn refuses a `$BARN_VAR_<KEY>` that its file doesn't declare, except in `args`, which keep it as written.
- Barn warns about a `--var` that nothing declares, since no handler gets it.

## In a shell command

In a shell command, the values are environment variables: Barn runs the command as written, and your shell fills them in.

A var can carry a secret, so a shell handler gets the vars its file declares in the JSON on its stdin, and as environment variables only the ones its command names. The programs it starts inherit those, but sessions and the other programs Barn starts never get them. The JSON reaches the handler through a private temporary file that Barn deletes as the handler starts. `barn doctor` warns about a `$BARN_` name in a command that nothing sets.

## In every other field

Elsewhere, Barn fills in `$BARN_NAME` and `${BARN_NAME}` itself, once, with no shell:

| Field | Barn's values it takes | Any other `$NAME` |
|---|---|---|
| A prompt handler's `prompt`, a message's `text` | All, when it runs | Stays as written, so a prompt can show shell code |
| A message's `file` path | All, when it runs | Filled from Barn's environment, or as written if unset |
| `args`, in the config, a recipe or a prompt handler | `BARN_TASK`, `BARN_TASK_PATH` and `BARN_ACCOUNT`, and in a recipe `BARN_RECIPE` and `BARN_INPUT_<NAME>`, at launch. The others stay as written, `BARN_VAR_<KEY>` included, since [args](accounts.md#args) show in the process list | Filled from Barn's environment, or as written if unset |
| A message's `skill` | `BARN_RECIPE` and `BARN_INPUT_<NAME>`, when the recipe loads. Barn refuses any other | Refused |
| `account`, `switch_to` | `BARN_RECIPE` and `BARN_INPUT_<NAME>`, when the recipe loads. Barn refuses any other | Stays as written |

- A name with no value, such as `$BARN_TEXT` outside `intake` or a `--var` that wasn't given, is empty, as in a shell.
- When the config or a recipe loads, Barn refuses a `$BARN_` name that isn't in the table, such as `$BARN_TSK`, and a recipe's own names outside a recipe.
- `$$` is a literal `$`: `$$BARN_TASK` sends the text `$BARN_TASK`.
- A var filled into a prompt or a message becomes part of that session, which the harness keeps on disk, so keep a secret out of prompts and messages.
- A filled value is never expanded again, so a `$BARN_TASK` in a task's text, a `--var` or an input is sent as written. `barn doctor` warns about an input that holds one.
- Braces are plain text, so JSON passes as written.
