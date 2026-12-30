# Errors

Each error has a code, such as `E005`.

`barn doctor` checks the whole setup before a command fails.

## Format

An error prints its code and a message that says what to fix. The message also names the file for a config or recipe problem:

```text
barn: E005 config: watch.auto = "yes": write true or false (in /home/you/.config/barn/config.toml)
```

A config or recipe problem stops the command before it changes anything.

`--json` also sends the code and message to stdout as JSON.

A warning prints `barn: warning: …` on stderr, and the command still succeeds. Bad arguments print the command's usage.

## Codes

<!-- generated:codes -->

| Code   | Message                                      | Fix                                                                                                                           |
| ------ | -------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------- |
| `E000` | `unexpected error: {problem}`                | It's a bug in Barn. Report it with the message                                                                                |
| `E001` | `no task named {name}`                       | Check the name with `barn list --all`                                                                                         |
| `E002` | `{name} matches several tasks: {matches}`    | Type more of the name                                                                                                         |
| `E003` | `a task named {name} exists`                 | Pick another name                                                                                                             |
| `E004` | `{name} is {status}, but this needs {needs}` | Use the command for that status, such as `barn finish` before `barn remove`                                                   |
| `E005` | `config: {problem} (in {path})`              | Fix it with `barn config --edit`, then run `barn doctor`                                                                      |
| `E006` | `no harness named {harness}`                 | Use the name of a [supported harness](harnesses.md)                                                                           |
| `E007` | `no account {account} in config`             | Add the account to your [config](configuration.md#accountsharness)                                                            |
| `E008` | `{account}: {problem}`                       | Install the harness, or sign in to the account                                                                                |
| `E009` | `step {step} failed: {reason}`               | Read the handler's reason in the message                                                                                      |
| `E010` | `{harness} can't {capability}`               | Do what the message says, or use a [harness that can](harnesses.md)                                                           |
| `E011` | `{name}: {problem}`                          | Fix the task's `TASK.md`, then run `barn doctor <task>`                                                                       |
| `E013` | `{name} has no session`                      | Start the task first, or fix the `--session` id                                                                               |
| `E014` | `launch on {account} failed: {reason}`       | Read the harness's reason, and [trust your tasks folder](../install.md#trust-your-tasks-folder-in-claude-code) on Claude Code |
| `E015` | `event log: {problem}`                       | Check the space and permissions of the [state folder](files.md#state-folder)                                                  |
| `E016` | `barn watch is already running ({holder})`   | Stop the other watcher, or read its log                                                                                       |
| `E018` | `cookbook {name}: {problem}`                 | Do what the message says                                                                                                      |
| `E019` | `sending to session {id} failed: {reason}`   | Read the reason. Update Claude Code if it didn't run Barn's mod                                                               |
| `E020` | `EDITOR = {value} can't run: {problem}`      | Fix `EDITOR` in your shell, such as `export EDITOR="code --wait"`                                                             |
| `E021` | `recipe {name}: {problem}`                   | Do what the message says                                                                                                      |

<!-- /generated:codes -->
