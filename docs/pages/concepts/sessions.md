# Sessions

A session is one run of an agent on a task, in a harness and on one [account](accounts.md). Barn starts it with the harness's own command and keeps its id. Later it asks the harness to open, stop or resume that session.

The conversation and the account's sign-in stay with the harness. A session works the same without Barn, and you can always open it with the harness alone.

## A task's sessions

A task has one current session at a time and keeps the ids of the earlier ones. `barn show` lists them, and `barn attach --session` opens an earlier one.

A session runs in the background, in the folder the [`setup_folder` step](steps.md#all-steps) picks. Opening it shows it in your terminal, and detaching leaves it running.

## What each command does to it

| Command                                                     | The session                                                              |
| ----------------------------------------------------------- | ------------------------------------------------------------------------ |
| [`barn start`](../reference/cli/sessions.md#barn-start)     | Starts with the `start_message` message, then opens in this terminal     |
| [`barn attach`](../reference/cli/sessions.md#barn-attach)   | Opens in this terminal, and resumes if it stopped                        |
| [`barn switch`](../reference/cli/sessions.md#barn-switch)   | Stops, and a new one starts on the other account with `continue_message` |
| [`barn finish`](../reference/cli/sessions.md#barn-finish)   | Stops, unless you add `--keep-session`                                   |
| [`barn reset`](../reference/cli/sessions.md#barn-reset)     | Stops, unless you add `--keep-session`                                   |
| [`barn reopen`](../reference/cli/sessions.md#barn-reopen)   | Resumes with `continue_message`, or a new one starts with `--fresh`      |
| [`barn restore`](../reference/cli/sessions.md#barn-restore) | Resumes after it stopped on its own                                      |

## New session or the same one

A session lives in its account's config folder, where no other account can open it. So `barn switch` starts a new session, which sees the task's files but not the old conversation.

`barn reopen` stays on the same account, so it resumes the last session with its history.

## When a session stops on its own

A reboot or a crash stops a session but leaves its task *in progress*. The dashboard marks the task `(stopped)` on a harness that [can restore](../reference/harnesses.md), and `barn restore` resumes the session where it stopped.

A Codex or Grok Build session ends after each turn, so it never counts as stopped. Attach to the task to continue it.

## Messages to a running session

A [message handler](handlers.md#messages) can send text to the task's current session. A session that's still running gets it only on a harness that takes [messages mid-run](../reference/harnesses.md).
