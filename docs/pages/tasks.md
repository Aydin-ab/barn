# Manage tasks

Create tasks, start agents on them, move them between accounts and finish them.

## Create a task

A new task gets its own folder and `TASK.md` in [your tasks folder](reference/files.md):

```sh
barn new fix-login "Fix the login redirect loop"
```

You can set its priority, type and due date:

```sh
barn new fix-login "Fix the login redirect loop" --priority high --type coding --due 2027-01-15
```

You can leave out the name, and Barn names the task from its text:

```sh
barn new "write the release notes"     # Created write-the-release-notes.
```

You can keep a link to where the task came from, such as a Jira ticket or a Slack message:

```sh
barn new fix-login --from https://jira.example.com/browse/WEB-42
```

## Find and check tasks

You can list the tasks *to do* and *in progress*:

```sh
barn list
```

Add `--all` to include the *done* ones:

```sh
barn list --all
```

You can show a task's `TASK.md`, with its status, account and sessions:

```sh
barn show fix-login
```

You can print a task's folder:

```sh
barn cd fix-login
```

Most users would rather move there. You can [add a function to your shell](install.md#change-folder-with-barn-cd) to wrap it and change its behavior.

You can check that a task's `TASK.md` is valid:

```sh
barn validate fix-login
```

With no name, it checks every task *to do* and *in progress*:

```sh
barn validate
```

## Start a task

Starting a task moves it to *in progress* and starts its session on the account you pick:

```sh
barn start fix-login --account claude-code:work
```

Barn opens the session in this terminal. When you detach, it keeps running in the background.

An account is written `harness:name`, such as `claude-code:work`. See the list of [Supported harnesses](reference/harnesses.md). Without `--account`, Barn uses the default account from your config:

```toml
default_account = "claude-code:work"
```

You can start the session in another folder, such as the repo the task is about:

```sh
barn start fix-login --folder ~/src/api
```

You can start it without opening it:

```sh
barn start fix-login --no-open
```

You can pass arguments to the harness after `--`:

```sh
barn start fix-login -- --model opus
```

## View the dashboard

The dashboard shows your tasks by status, and each account's usage:

```sh
barn
```

`barn status` is the same. You can also see [the accounts alone](limits.md#check-each-accounts-usage):

```sh
barn accounts
```

## Open a task's session

You can open a task's current session in this terminal:

```sh
barn attach fix-login
```

You can open an earlier session too, even on a task that's *done*:

```sh
barn attach fix-login --session 4a3f21
```

To find a session's id, list the task's sessions:

```sh
barn show fix-login
```

## Bring sessions back after a reboot

A reboot or a crash stops every session, but its task stays *in progress*. The dashboard shows `(stopped)` after the task's name. You can resume each one where it stopped:

```sh
barn restore
```

Add a task's name to restore only that one:

```sh
barn restore fix-login
```

[Supported harnesses](reference/harnesses.md) lists the harnesses it works on.

Barn can tell you when a session stops, with a handler for `task.stopped`. Barn runs the [watcher](explanation.md#the-background-watcher) in the background for it, which raises the event once it finds the session stopped on two checks in a row, a minute apart by default:

```toml
[events]
"task.stopped" = { shell = '~/.config/barn/scripts/notify.sh "$BARN_TASK stopped"' }
```

## Switch a task to another account

Switching a task moves it to a new session on another account:

```sh
barn switch fix-login claude-code:personal
```

Barn stops the old session and starts a new one in the same folder. It tells the new session to continue where the last one stopped. See [why a switch starts a fresh session](explanation.md#why-a-switch-starts-a-fresh-session).

You can switch across harnesses too:

```sh
barn switch fix-login codex:work
```

Claude Code only starts in a folder the account trusts. [Trust your tasks folder](install.md#trust-your-tasks-folder-in-claude-code) on each account you switch to.

## Finish a task

Finishing a task moves it to *done* and stops its session:

```sh
barn finish fix-login
```

Add `--keep-session` to leave the session running:

```sh
barn finish fix-login --keep-session
```

If your [`finish` step](handlers.md#refuse-a-launch-or-a-finish) fails, the task stays *in progress*. Add `--force` to finish it anyway:

```sh
barn finish fix-login --force
```

## Start a task once the ones it waits on are done

A task can wait on others with `depends_on` in its `TASK.md`:

```yaml
---
depends_on: [fix-login, add-tests]
---
```

When `barn finish` finishes the last of them, Barn raises `task.ready` for the waiting task. This handler starts it then, without opening it, since a handler has no terminal:

```toml
[events]
"task.ready" = { shell = 'barn start "$BARN_TASK" --no-open' }
```

## Reopen a finished task

Reopening a task moves it back to *in progress* and resumes its last session:

```sh
barn reopen fix-login
```

Add `--fresh` to start a new session instead:

```sh
barn reopen fix-login --fresh
```

## Put a task back in *to do*

Resetting a task moves it back to *to do* and stops its session:

```sh
barn reset fix-login
```

Add `--keep-session` to leave the session running:

```sh
barn reset fix-login --keep-session
```

## Delete a task

Deleting a task removes its folder:

```sh
barn rm fix-login
```

Barn refuses a task *in progress*. Add `-f` to delete one that other tasks depend on:

```sh
barn rm fix-login -f
```
