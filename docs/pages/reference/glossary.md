# Glossary

| Term         | Meaning                                                                                                                                              |
| ------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| Account      | One sign-in to a harness, named like `claude-code:work`. See [Accounts and harnesses](../concepts/accounts.md)                                       |
| Cookbook     | A git repository of recipes and views. See [Cookbooks](../concepts/cookbooks.md)                                                                     |
| Event        | A record of one change, such as `task.finished`. See [Events](../concepts/events.md)                                                                 |
| Handler      | A shell command, message or `switch_to` that replaces a step's default or runs after an event. See [Handlers](../concepts/handlers.md)               |
| Harness      | The program an agent runs in: Claude Code, Codex or Grok Build. See [Accounts and harnesses](../concepts/accounts.md)                                |
| Message      | The text Barn sends to a session. See [Messages](../concepts/handlers.md#messages)                                                                   |
| Recipe       | Handlers bundled under one name, for one task or every task. See [Recipes](../concepts/recipes.md)                                                   |
| Session      | One run of an agent on a task, in a harness. See [Sessions](../concepts/sessions.md)                                                                 |
| Status       | Where a task stands: *to do*, *in progress* or *done*. See [Status](../concepts/tasks.md#status)                                                     |
| Step         | A decision or action inside a command, with a default a handler can replace. See [Steps](../concepts/steps.md)                                       |
| Task         | A folder in your tasks folder that holds a `TASK.md`. See [Tasks](../concepts/tasks.md)                                                              |
| Usage window | A span such as five hours or a week, and how much an account may use in it. See [Usage windows](../concepts/usage-and-limits.md#usage-windows)       |
| View         | A script that replaces the dashboard. See [Views](../concepts/views.md)                                                                              |
| Watcher      | `barn watch`, which Barn runs in the background to catch limits and stopped sessions. See [The watcher](../concepts/usage-and-limits.md#the-watcher) |

## Next

- [Why Barn works this way](../explanation/what-barn-is.md): the ideas behind the commands.
