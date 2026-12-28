# Glossary

| Term                                                          | Meaning                                                                                       |
| ------------------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| [Account](../concepts/accounts.md)                            | One sign-in to a harness, named like `claude-code:work`                                       |
| [Cookbook](../concepts/cookbooks.md)                          | A git repository of recipes and views                                                         |
| [Event](../concepts/events.md)                                | A record of one change, such as `task.finished`                                               |
| [Handler](../concepts/handlers.md)                            | A shell command, message or `switch_to` that replaces a step's default or runs after an event |
| [Harness](../concepts/accounts.md)                            | The program an agent runs in: Claude Code, Codex or Grok Build                                |
| [Message](../concepts/handlers.md#messages)                   | The text Barn sends to a session                                                              |
| [Recipe](../concepts/recipes.md)                              | Handlers bundled under one name, for one task or every task                                   |
| [Session](../concepts/sessions.md)                            | One run of an agent on a task, in a harness                                                   |
| [Status](../concepts/tasks.md#status)                         | Where a task stands: *to do*, *in progress* or *done*                                         |
| [Step](../concepts/steps.md)                                  | A decision or action inside a command, with a default a handler can replace                   |
| [Task](../concepts/tasks.md)                                  | A folder in your tasks folder that holds a `TASK.md`                                          |
| [Usage window](../concepts/usage-and-limits.md#usage-windows) | A span such as five hours or a week, and how much an account may use in it                    |
| [View](../concepts/views.md)                                  | A script that replaces the dashboard                                                          |
| [Watcher](../concepts/usage-and-limits.md#watcher)            | `barn watch`, which Barn runs in the background to catch limits and stopped sessions          |

## Next

- [Design principles](../explanation/what-barn-is.md): the ideas behind the commands.
