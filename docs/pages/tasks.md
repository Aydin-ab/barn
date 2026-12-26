# Manage tasks

Keep each piece of agent work as a task, so you always know what's waiting, what's running and what's done.

A task is a folder with a `TASK.md`. Its status is *to do*, *in progress* or *done*.

Barn's commands move a task through those statuses. On the way, they start, switch or stop its agent's session.

## Create a task

A new task goes in [your tasks folder](reference/files.md):

```sh
barn new fix-login "Fix the login redirect loop"
```

Leave out the name and Barn names the task from its text:

```sh
barn new "write the release notes"     # Created write-the-release-notes.
```

Add your own keys to its `TASK.md`, such as a priority or a link. A recipe can [match](recipes.md#choose-which-tasks-get-it) them.

## Find and check tasks

List the tasks *to do* and *in progress*:

```sh
barn list
```

Add `--all` to include the *done* ones:

```sh
barn list --all
```

Show a task's `TASK.md`, with its status, account and sessions:

```sh
barn show fix-login
```

Print a task's folder:

```sh
barn cd fix-login
```

To move there instead, [add a function to your shell](install.md#change-folder-with-barn-cd).

Check that a task's `TASK.md` is valid:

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

Barn opens the session in this terminal. It keeps running in the background when you detach.

An account is one sign-in to a [harness](reference/harnesses.md). It's written `harness:name`, such as `claude-code:work`.

Without `--account`, Barn uses the default account from your config:

```toml
default_account = "claude-code:work"
```

Start the session in another folder, such as the repo the task is about:

```sh
barn start fix-login --work-dir ~/src/api
```

Start it without opening it:

```sh
barn start fix-login --no-open
```

Pass [arguments](arguments.md) to the harness after `--`:

```sh
barn start fix-login -- --model opus
```

## View the dashboard

The dashboard shows your tasks by status, and each account's usage:

```sh
barn
```

`barn status` is the same. To show something else, [make your own dashboard](views.md).

To see [the accounts alone](limits.md#check-each-accounts-usage):

```sh
barn accounts
```

## Open a task's session

Open a task's current session in this terminal:

```sh
barn attach fix-login
```

Or an earlier one, even on a task that's *done*:

```sh
barn attach fix-login --session 4a3f21
```

To find a session's id, list the task's sessions:

```sh
barn show fix-login
```

## Bring sessions back after a reboot

A reboot or a crash stops every session. Their tasks stay *in progress*.

On a harness that [can restore](reference/harnesses.md), the dashboard marks those tasks `(stopped)`. Resume each one where it stopped:

```sh
barn restore
```

Add a task's name to restore only that one:

```sh
barn restore fix-login
```

A Codex or Grok Build session ends after each turn, so Barn leaves its task alone. Attach to the task to continue it:

```sh
barn attach fix-login
```

Barn's [watcher](explanation/usage-and-limits.md#the-background-watcher) runs in the background and notices when a session stops. Add a handler for `task.stopped` to hear about it:

```toml
[events]
"task.stopped" = { shell = '~/.config/barn/scripts/notify.sh "$BARN_TASK stopped"' }
```

## Switch a task to another account

Switching a task moves it to a new session on another account:

```sh
barn switch fix-login claude-code:personal
```

Barn stops the old session and starts [a fresh one](explanation/tasks-and-sessions.md#why-a-switch-starts-a-fresh-session) in the same folder. It continues where the last one stopped.

It works across harnesses too:

```sh
barn switch fix-login codex:work
```

[Trust your tasks folder](install.md#trust-your-tasks-folder-in-claude-code) on each Claude Code account you switch to.

## Finish a task

Finishing a task moves it to *done* and stops its session:

```sh
barn finish fix-login
```

Add `--keep-session` to leave the session running:

```sh
barn finish fix-login --keep-session
```

If your `finish` [handler](handlers.md#refuse-a-launch-or-a-finish) fails, the task stays *in progress*. Add `--force` to finish anyway:

```sh
barn finish fix-login --force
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

Finish or reset a task *in progress* before you delete it.
