# Variables

Variables tell a [handler](handlers.md) which task it runs for and anything else it needs. Their names start with `BARN_`, such as `BARN_TASK` for the task's name.

Use them as `$BARN_TASK` in shell commands, prompts, messages and [other fields](#scope).

## Built-in variables

| Name             | Value                                                                                             | When it's set                               |
| ---------------- | ------------------------------------------------------------------------------------------------- | ------------------------------------------- |
| `BARN_TASK`      | The task's name                                                                                   | Always, but empty for an event with no task |
| `BARN_TASK_PATH` | The task's folder                                                                                 | Always, but empty for an event with no task |
| `BARN_ACCOUNT`   | The account, such as `claude-code:work`. In `args`, it's the account a session launches on        | Once the task or event has one              |
| `BARN_SESSION`   | The session's id. In `handoff`, it's the id of the session being left                             | When there's one                            |
| `BARN_TEXT`      | The text given to `barn new`                                                                      | The `intake` step                           |
| `BARN_COMMAND`   | The launching command: `start`, `switch`, `reopen`, `restore`, or `watch` for a switch at a limit | The `launch` step                           |
| `BARN_ATTACH`    | The command that attaches to the session                                                          | The `open` step                             |
| `BARN_EVENT`     | The event's kind, such as `task.finished`. In a step, it's `step.<step>`                          | Always                                      |
| `BARN_STEP`      | The step's name                                                                                   | In a step, and empty in an event handler    |
| `BARN_RECIPE`    | The recipe's folder                                                                               | In a recipe                                 |

## Your own variables

A recipe's [inputs](recipes.md#inputs) are its own variables. An input named `notes` is `$BARN_INPUT_NOTES` in that recipe.

## Scope

| Where                                                          | Variables                                                                                                                                          |
| -------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| A shell command                                                | Every variable is in its environment                                                                                                               |
| A prompt handler's `prompt`, a message's `text` or `file` path | Every variable                                                                                                                                     |
| A message's `skill`, a handler's `account` or `switch_to`      | Only a recipe's own: `BARN_RECIPE` and `BARN_INPUT_<NAME>`                                                                                         |
| `args`                                                         | Only `BARN_TASK`, `BARN_TASK_PATH`, `BARN_ACCOUNT` and a recipe's own, because [arguments](accounts.md#harness-arguments) show in the process list |

- A name with no value is empty, such as `$BARN_TEXT` outside `intake`.
- Outside a shell command, `$$` is a literal `$`, so `$$BARN_TASK` sends the text `$BARN_TASK`.
- To give a shell command a secret, have the command fetch it, such as from your password manager's command-line tool. Sessions inherit your environment, so a secret you export reaches them too.
- Keep secrets out of prompts and messages, since the harness keeps each session's prompts on disk.
