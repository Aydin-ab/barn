# Manage tasks

A task is a folder with a `TASK.md` that describes a piece of work for an agent. Its status is *to do*, *in progress* or *done*.

Barn's commands change that status and start, switch or stop the agent's [session](explanation/tasks-and-sessions.md) along the way.

## Create a task

A new task goes in [your tasks folder](reference/files.md):

```sh
barn new fix-login "Fix the login redirect loop"
```

Leave out the name and Barn names the task from its text:

```sh
barn new "write the release notes"     # Created write-the-release-notes.
```

You can add your own keys to its `TASK.md`, such as a priority or a link, and have a recipe [match](recipes.md#choose-which-tasks-get-it) them.

## Find and check tasks

List the tasks *to do* and *in progress*:

```sh
barn list
```

Add `--all` to include the *done* ones:

```sh
barn list --all
```

Show a task's `TASK.md` along with its status, account and sessions:

```sh
barn show fix-login
```

Print a task's folder:

```sh
barn cd fix-login
```

[Add a function to your shell](install.md#change-folder-with-barn-cd) to move there instead.

Check that a task's `TASK.md` is valid:

```sh
barn doctor fix-login
```

[`barn doctor`](reference/cli/setup.md#barn-doctor) with no name checks your whole setup, including every task's `TASK.md`.

## Start a task

Starting a task moves it to *in progress* and starts its session on the account you pick:

```sh
barn start fix-login --account claude-code:work
```

Barn opens the session in this terminal. It keeps running in the background when you detach.

An account is one sign-in to a [harness](reference/harnesses.md) and is written as `harness:name`, such as `claude-code:work`.

Barn uses the default account from your config unless you pass `--account`:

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

The dashboard shows your tasks by status and each account's usage:

```sh
barn
```

`barn status` does the same. You can customize the dashboard with [views](views.md).

To see [the accounts alone](customize/limits.md#check-each-accounts-usage):

```sh
barn accounts
```

## Open a task's session

Open a task's current session in this terminal:

```sh
barn attach fix-login
```

You can also open an earlier session, even on a task that's *done*:

```sh
barn attach fix-login --session 4a3f21
```

List the task's sessions to find a session's id:

```sh
barn show fix-login
```

## Bring sessions back after a reboot

A reboot or a crash stops every session but leaves the tasks *in progress*.

The dashboard marks those tasks `(stopped)` on a harness that [can restore](reference/harnesses.md). You can resume them all where they stopped:

```sh
barn restore
```

Add a task's name to restore only that one:

```sh
barn restore fix-login
```

!!! note

    A Codex or Grok Build session ends after each turn, so `barn restore` leaves its task alone. Attach to the task to continue it:

    ```sh
    barn attach fix-login
    ```

Add a [handler](customize/index.md) for `task.stopped` to have Barn's background [watcher](concepts/usage-and-limits.md#the-watcher) tell you when a session stops on a harness that can restore:

```toml
[events]
"task.stopped" = { shell = '~/.config/barn/scripts/notify.sh "$BARN_TASK stopped"' }
```

## Switch a task to another account

Switching a task moves it to a new session on another account:

```sh
barn switch fix-login claude-code:personal
```

Barn stops the old session and starts [a fresh one](explanation/tasks-and-sessions.md#why-a-switch-starts-a-fresh-session) in the same folder to continue where the old one stopped. The new session sees the task's files but not the old conversation, so have your agents keep their notes in the task folder.

You can also switch to another harness:

```sh
barn switch fix-login codex:work
```

!!! note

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

The task stays *in progress* if your `check_finish` [handler](customize/index.md#refuse-a-launch-or-a-finish) fails. Add `--force` to finish anyway:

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
barn remove fix-login
```

Finish or reset a task *in progress* before you delete it.
