# Glossary

| Term         | Meaning                                                                                                                               |
| ------------ | ------------------------------------------------------------------------------------------------------------------------------------- |
| Account      | A harness sign-in with its own config folder, named like `claude-code:work`. See [Accounts](config/accounts.md)                       |
| Cookbook     | A git repository of recipes and views that Barn installs. See [Cookbooks](../cookbooks.md)                                            |
| Event        | A change Barn logs, such as `task.finished`, which a handler can react to. See [Events](events.md)                                    |
| Handler      | What replaces a step's default or runs after an event: a shell command, a message or an agent. See [Handlers](config/handlers.md)     |
| Handoff      | The prompt a session starts with when Barn moves a task to it or reopens the task. See [Steps](config/steps.md)                       |
| Harness      | The program an agent runs in: Claude Code, Codex or Grok Build. See [Supported harnesses](harnesses.md)                               |
| Intake       | The step that writes a new task's `TASK.md` on `barn new`. See [Steps](config/steps.md)                                               |
| Message      | The text a session starts with: a skill, a text, a file's contents or a command's output. See [Messages](config/handlers.md#messages) |
| Recipe       | Handlers bundled under one name, which you turn on for one task or for every task. See [Recipes](config/recipes.md)                   |
| Session      | One run of an agent on a task, in a harness. See [Session commands](cli/sessions.md)                                                  |
| Status       | Where a task stands: *to do*, *in progress* or *done*. See [Task commands](cli/tasks.md)                                              |
| Step         | A decision or action inside a command, with a plain default that a handler can replace. See [Steps](config/steps.md)                  |
| Task         | A piece of work: a folder in your tasks folder that holds a `TASK.md`. See [Tasks](config/tasks.md)                                   |
| Usage window | A span such as five hours or a week, and how much an account may use in it. See [Work around usage limits](../limits.md)              |
| View         | A script that replaces the dashboard, reading Barn's tasks and accounts as JSON. See [Views](config/views.md)                         |
| Watcher      | `barn watch`, which Barn runs in the background to catch limits and stopped sessions. See [Watch](config/watch.md)                    |
