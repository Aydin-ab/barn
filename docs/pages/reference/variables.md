# Variables

Variables tell a [handler](../concepts/handlers.md) which task it runs for and anything else it needs. Their names start with `BARN_`, such as `BARN_TASK` for the task's name.

Use them as `$BARN_TASK` in shell commands, prompts, messages and [other fields](#scope).

| Name                | Value                                                                                                        | When it's set                               |
| ------------------- | ------------------------------------------------------------------------------------------------------------ | ------------------------------------------- |
| `BARN_TASK`         | The task's name                                                                                              | Always, but empty for an event with no task |
| `BARN_TASK_PATH`    | The task's folder                                                                                            | Always, but empty for an event with no task |
| `BARN_ACCOUNT`      | The account, such as `claude-code:work`. `args` get the account a session launches on                        | Once the task or event has one              |
| `BARN_SESSION`      | The session's id. `continue_message` gets the id of the session being left                                   | When there's one                            |
| `BARN_TEXT`         | The text given to `barn new`                                                                                 | The `write_task` step                       |
| `BARN_COMMAND`      | The launching command: `start`, `switch`, `restart`, `reopen`, `restore`, or `watch` for a switch at a limit | The `check_launch` step                     |
| `BARN_ATTACH`       | The command that attaches to the session                                                                     | The `open_session` step                     |
| `BARN_EVENT`        | The event's kind, such as `task.finished`. A step gets `step.<step>`                                         | Always                                      |
| `BARN_STEP`         | The step's name                                                                                              | Always, but empty in an event handler       |
| `BARN_RECIPE`       | The recipe's folder                                                                                          | In a recipe                                 |
| `BARN_INPUT_<NAME>` | One of the recipe's [inputs](../concepts/recipes.md#inputs), such as `BARN_INPUT_NOTES` for `notes`          | In a recipe that declares it                |

## Scope

| Where                                                     | Variables                                                                                                                                                      |
| --------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A shell command                                           | Every variable is in its environment                                                                                                                           |
| A message's `text`, `file` path and file contents         | Every variable                                                                                                                                                 |
| A message's `skill`, a handler's `account` or `switch_to` | Only a recipe's own: `BARN_RECIPE` and `BARN_INPUT_<NAME>`                                                                                                     |
| `args`                                                    | Only `BARN_TASK`, `BARN_TASK_PATH`, `BARN_ACCOUNT` and a recipe's own, because [arguments](../concepts/accounts.md#harness-arguments) show in the process list |

`$$` is a literal `$` outside a shell command, so `$$BARN_TASK` sends the text `$BARN_TASK`.

## In a view

A [view](../concepts/views.md)'s command gets these in its environment:

| Variable            | Holds                                                                                  |
| ------------------- | -------------------------------------------------------------------------------------- |
| `BARN_VIEW`         | The view's folder                                                                      |
| `BARN_INPUT_<NAME>` | Each input's value                                                                     |
| `COLUMNS`           | The width to fit, when Barn prints to a terminal                                       |
| `NO_COLOR`          | `1` when Barn's output is [plain](cli/index.md#output-styling), such as through a pipe |

## Next

- [Errors](errors.md): what each error code means, and how to fix it.
