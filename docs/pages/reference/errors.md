# Errors

Each error has a code, such as `E005`.

You can check your whole setup with `barn doctor` before a command fails.

## Format

An error prints its code and a message that says what to fix. The message also names the file for a config or recipe problem:

```text
barn: E005 config: watch.auto = "yes": write true or false (in /home/you/.config/barn/config.toml)
```

A config or recipe problem stops the command before it changes anything.

`--json` also sends the code and message to stdout as JSON.

A warning prints `barn: warning: …` on stderr, and the command still succeeds. Bad arguments print the command's usage.

## Codes

| Code   | When                                                                                               | Fix                                                                                       |
| ------ | -------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------- |
| `E000` | A bug in Barn                                                                                      | Report it with the message                                                                |
| `E001` | No task has that name, or a name that starts with it                                               | Check `barn list --all`                                                                   |
| `E002` | Several tasks start with the name you gave                                                         | Type more of the name                                                                     |
| `E003` | `barn new` with a name in use                                                                      | Pick another name                                                                         |
| `E004` | The command doesn't work on a task with that status, such as `barn remove` on a task *in progress* | Use the command for that status                                                           |
| `E005` | A bad config value, handler or recipe                                                              | `barn config --edit`, then `barn doctor`                                                  |
| `E006` | A harness Barn doesn't know                                                                        | Fix its name                                                                              |
| `E007` | An account your config doesn't list                                                                | Add it under `[accounts]`                                                                 |
| `E008` | The harness isn't installed, or the account isn't signed in                                        | Install it, or sign in                                                                    |
| `E009` | A step's handler failed or timed out                                                               | Read the reason in the message                                                            |
| `E010` | The harness can't do what the command needs, such as taking a prompt while a session runs          | Use another harness                                                                       |
| `E011` | A bad or missing `TASK.md`                                                                         | Fix the file, then run `barn doctor <task>`                                               |
| `E013` | The task has no matching session, such as when you run `barn attach` before `barn start`           | Start the task, or fix the `--session` id                                                 |
| `E014` | The harness refused or crashed at launch                                                           | Read the reason. See [Folder trust](../install.md#trust-your-tasks-folder-in-claude-code) |
| `E015` | Barn can't write the event log                                                                     | Check the space and permissions of the [state folder](files.md#the-state-folder)          |
| `E016` | Another `barn watch` is running                                                                    | Stop it, or read its log                                                                  |
| `E018` | `barn cookbook` couldn't add, update or remove a cookbook                                          | Do what the message says                                                                  |
| `E019` | Barn couldn't send a prompt into a running session                                                 | Read the reason. Update Claude Code if it didn't run Barn's mod                           |
