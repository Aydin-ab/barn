# Values

A value has the same name in a shell command and in every other field.

| Name | Value | When it's set |
|---|---|---|
| `BARN_TASK` | The task's name | Always, but empty for an event with no task |
| `BARN_TASK_PATH` | The task's folder | Always, but empty for an event with no task |
| `BARN_ACCOUNT` | The account, as `harness:account`. In `args`, the one the session launches on | Once the task or event has one |
| `BARN_SESSION` | The session's id. For `handoff`, the session being left | When there's one |
| `BARN_TEXT` | The text given to `barn new` | The `intake` step |
| `BARN_LINK` | The link given with `--from` | The `intake` step |
| `BARN_ATTACH` | The command that attaches to the session | The `open` step |
| `BARN_EVENT` | The event's kind, such as `task.finished`, or `step.<step>` for a step | Always |
| `BARN_STEP` | The step's name | In a step. Empty in an event handler |
| `BARN_VAR_<KEY>` | A `--var`: `--var ticket=AB-12` gives `BARN_VAR_TICKET` | When the command got it |
| `BARN_RECIPE` | The recipe's folder | In a recipe |
| `BARN_INPUT_<NAME>` | One of the recipe's `[inputs]` | In a recipe that declares it |

## In a shell command

The values are environment variables, and Barn runs the command as written, so the shell reads them.

A var can carry a secret, so a handler gets only the vars its command names, and the programs it starts inherit them. A script can read every var from the JSON on stdin. No other process Barn starts, such as a session, gets these variables. `barn doctor` warns about a `$BARN_` name in a command that nothing sets.

## In every other field

Barn fills in `$BARN_NAME` and `${BARN_NAME}` itself, once, with no shell:

| Field | Barn's values it takes | Any other `$NAME` |
|---|---|---|
| A prompt handler's `prompt`, a message's `text` | All, when it runs | Stays as written, so a prompt can show shell code |
| A message's `file` path | All, when it runs | Filled from Barn's environment, or as written if unset |
| `args`, in the config, a recipe or a prompt handler | `BARN_TASK`, `BARN_TASK_PATH` and `BARN_ACCOUNT`, and in a recipe `BARN_RECIPE` and `BARN_INPUT_<NAME>`, at launch. The others stay as written, `BARN_VAR_<KEY>` included, since [args](accounts.md#args) show in the process list | Filled from Barn's environment, or as written if unset |
| A message's `skill` | `BARN_RECIPE` and `BARN_INPUT_<NAME>`, when the recipe loads. Any other is `E005` | `E005` |
| `account`, `switch_to` | `BARN_RECIPE` and `BARN_INPUT_<NAME>`, when the recipe loads. Any other is `E005` | Stays as written |

- A name with no value, such as `$BARN_TEXT` outside `intake` or a `--var` that wasn't given, is empty, as in a shell.
- A `$BARN_` name that isn't in the table, such as `$BARN_TSK`, is `E005` when the config or recipe loads. So are a recipe's own names outside a recipe, and `$BARN_ON`, the old name of `$BARN_ACCOUNT`, in every field, shell commands included.
- `$$` is a literal `$`: `$$BARN_TASK` sends the text `$BARN_TASK`.
- A filled value is never expanded again, so a `$BARN_TASK` in a task's text, a `--var` or an input is sent as written. `barn doctor` warns about an input that holds one.
- Braces are plain text, so JSON passes as written. Only the placeholders that these names replaced, such as `{task}`, `{path}` and `{var.<key>}`, are `E005` in every field, shell commands included, with the name to write. Outside a shell command, `${var.<key>}` and `${input.<name>}` are refused too: write `$$$BARN_VAR_<KEY>` for a literal `$` before the value. `${task}` and the others with no dot are treated as any other `${NAME}`: a prompt or a `text` sends them as written. To send one as text, put it in a message's `file`.
