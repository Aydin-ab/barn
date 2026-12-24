# Values

Barn passes each handler values such as the task's name. A value has the same name in a shell command and in every other field:

| Name | Value | When it's set |
|---|---|---|
| `BARN_TASK` | The task's name | Always, but empty for an event with no task |
| `BARN_TASK_PATH` | The task's folder | Always, but empty for an event with no task |
| `BARN_ACCOUNT` | The account, as `harness:account`. In `args`, the one the session launches on | Once the task or event has one |
| `BARN_SESSION` | The session's id. For `handoff`, the session being left | When there's one |
| `BARN_TEXT` | The text given to `barn new` | The `intake` step |
| `BARN_LINK` | The link given with `--from` | The `intake` step |
| `BARN_TYPE` | The `--type` given to `barn new` | The `intake` step |
| `BARN_PRIORITY` | The `--priority` given to `barn new` | The `intake` step |
| `BARN_DUE` | The `--due` given to `barn new`, as `YYYY-MM-DD` | The `intake` step |
| `BARN_COMMAND` | The command that launches: `start`, `switch`, `reopen`, `restore`, or `watch` for a switch at a limit | The `launch` step |
| `BARN_ATTACH` | The command that attaches to the session | The `open` step |
| `BARN_EVENT` | The event's kind, such as `task.finished`, or `step.<step>` for a step | Always |
| `BARN_STEP` | The step's name | In a step. Empty in an event handler |
| `BARN_VAR_<KEY>` | A `--var`: `--var ticket=AB-12` gives `BARN_VAR_TICKET` | When the command got it |
| `BARN_RECIPE` | The recipe's folder | In a recipe |
| `BARN_INPUT_<NAME>` | One of the recipe's `[inputs]` | In a recipe that declares it |

## In a shell command

In a shell command, the values are environment variables. Barn runs the command as written, so your shell fills them in.

A var can carry a secret, so a command gets only the vars it names. The programs it starts inherit those, and a script can read every var from the JSON on stdin. Sessions and the other programs Barn starts never get them. `barn doctor` warns about a `$BARN_` name in a command that nothing sets.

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
- Barn refuses a `$BARN_` name that isn't in the table, such as `$BARN_TSK`, when the config or recipe loads. It also refuses a recipe's own names outside a recipe.
- `$$` is a literal `$`: `$$BARN_TASK` sends the text `$BARN_TASK`.
- A filled value is never expanded again, so a `$BARN_TASK` in a task's text, a `--var` or an input is sent as written. `barn doctor` warns about an input that holds one.
- Braces are plain text, so JSON passes as written.
