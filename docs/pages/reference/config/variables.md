# Variables

Use variables to tell a handler which task it runs for, and anything else it needs, such as a value you pass with `--var`. Each is a `BARN_` name, such as `BARN_TASK` for the task's name.

A shell command gets them as environment variables, and Barn fills them into prompts and other fields itself.

## Built-in variables

| Name | Value | When it's set |
|---|---|---|
| `BARN_TASK` | The task's name | Always, but empty for an event with no task |
| `BARN_TASK_PATH` | The task's folder | Always, but empty for an event with no task |
| `BARN_ACCOUNT` | The account, as `harness:account`, or the one a session launches on in `args` | Once the task or event has one |
| `BARN_SESSION` | The session's id, or the one being left in `handoff` | When there's one |
| `BARN_TEXT` | The text given to `barn new` | The `intake` step |
| `BARN_LINK` | The link given with `--from` | The `intake` step |
| `BARN_TYPE` | The `--type` given to `barn new` | The `intake` step |
| `BARN_PRIORITY` | The `--priority` given to `barn new` | The `intake` step |
| `BARN_DUE` | The `--due` given to `barn new`, as `YYYY-MM-DD` | The `intake` step |
| `BARN_COMMAND` | The launching command: `start`, `switch`, `reopen`, `restore`, or `watch` for a switch at a limit | The `launch` step |
| `BARN_ATTACH` | The command that attaches to the session | The `open` step |
| `BARN_EVENT` | The event's kind, such as `task.finished`, or `step.<step>` for a step | Always |
| `BARN_STEP` | The step's name | In a step, and empty in an event handler |
| `BARN_RECIPE` | The recipe's folder | In a recipe |

## Your own variables

| Name | Value | When it's set |
|---|---|---|
| `BARN_VAR_<KEY>` | A `--var`: `--var ticket=AB-12` gives `BARN_VAR_TICKET` | When the command got it and the handler's file declares it under [`[vars]`](#vars) |
| `BARN_INPUT_<NAME>` | One of the recipe's [`[inputs]`](recipes.md#inputs) | In a recipe that declares it |

### `[vars]`

Your config and each recipe declare under `[vars]` the `--var` keys their handlers take, one line each:

```toml
[vars]
ticket = { description = "the ticket the task is for" }
```

A handler gets only the vars its own file declares. A var has no default, so one the command didn't get is empty.

## In a shell command

Barn runs the command as written, and your shell fills in the variables.

A var can carry a secret, so a shell handler gets its file's vars in the JSON on its stdin, and as environment variables only the ones its command names.

The programs it starts inherit those, but sessions and the other programs Barn starts never get them.

## In every other field

Elsewhere, Barn fills in `$BARN_NAME` and `${BARN_NAME}` itself, with no shell:

| Field | Takes |
|---|---|
| A prompt handler's `prompt`, a message's `text` and `file` path | Every variable |
| A message's `skill`, a handler's `account` or `switch_to` | Only a recipe's own: `BARN_RECIPE` and `BARN_INPUT_<NAME>` |
| `args` | `BARN_TASK`, `BARN_TASK_PATH`, `BARN_ACCOUNT` and a recipe's own. Not the others, since [arguments](accounts.md#harness-arguments) show in the process list |

- A name with no value, such as `$BARN_TEXT` outside `intake`, is empty.
- `$$` is a literal `$`: `$$BARN_TASK` sends the text `$BARN_TASK`.
- Keep a secret `--var` out of prompts and messages, since the harness keeps each session's prompts on disk.
