# Manage tasks

Barn's commands move a [task](concepts/tasks.md) through its statuses. They start, switch or stop its [session](concepts/sessions.md) on the way.

## Create a task

A new task goes in [your tasks folder](reference/files.md):

```sh
barn new fix-login "Fix the login redirect loop"
```

Each task is a folder with its `TASK.md`:

```text
~/barn-tasks/           # your tasks, one folder each
  fix-login/
    TASK.md
```

Leave out the name and Barn names the task from its text:

```sh
barn new "write the release notes"     # Created write-the-release-notes.
```

Open a task's `TASK.md` in your editor to add detail:

```sh
barn edit fix-login
```

Add your own keys to its `TASK.md`, such as a priority or a link. A recipe can [match](recipes.md#choose-matching-tasks) them.

## List and inspect tasks

List the tasks *to do* and *in progress*:

```sh
barn list
```

Add `--all` to include the *done* ones:

```sh
barn list --all
```

Show a task's `TASK.md` with its status, account and sessions:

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

`barn doctor` with no name [checks your whole setup](reference/cli/setup.md#barn-doctor), including every task's `TASK.md`.

## Start a task

Starting a task moves it to *in progress* and starts its session on the account you pick:

```sh
barn start fix-login --account claude-code:work
```

The session opens in this terminal and keeps running when you detach.

Barn uses the [default account](concepts/accounts.md) from your config unless you pass `--account`:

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

`barn status` does the same. A [view](views.md) customizes the dashboard.

Show only [each account's usage](customize/limits.md#check-usage):

```sh
barn accounts
```

## Attach to a session

Open a task's current session in this terminal:

```sh
barn attach fix-login
```

`--session` opens an earlier session, even on a task that's *done*:

```sh
barn attach fix-login --session 4a3f21
```

List the task's sessions to find a session's id:

```sh
barn show fix-login
```

## Restore sessions after a reboot

A reboot or a crash [stops every session](concepts/sessions.md#unexpected-stops) but leaves the tasks *in progress*. Resume them all where they stopped:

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

Barn's background [watcher](concepts/usage-and-limits.md#watcher) logs `task.stopped` when a session stops on a harness that can restore. A [handler](customize/index.md) for it can notify you:

```toml
[events]
"task.stopped" = { shell = '~/.config/barn/scripts/notify.sh "$BARN_TASK stopped"' }
```

## Restart a session

Restart a task's session to have it pick up a harness update or [new arguments](arguments.md#change-a-running-tasks-arguments):

```sh
barn restart fix-login
```

The session stops, then resumes where it was on the same account. Add `--fresh` to start a new session instead.

## Switch accounts

Switching a task moves it to a new session on another account:

```sh
barn switch fix-login claude-code:personal
```

The [new session](concepts/sessions.md#new-or-resumed-sessions) works in the same folder but doesn't see the old conversation. Have your agents keep their notes in the task folder.

Switching to another harness works the same way:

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

## Reopen a task

Reopening a task moves it back to *in progress* and resumes its last session:

```sh
barn reopen fix-login
```

Add `--fresh` to start a new session instead:

```sh
barn reopen fix-login --fresh
```

## Reset a task

Resetting a task moves it back to *to do* and stops its session:

```sh
barn reset fix-login
```

Add `--keep-session` to leave the session running:

```sh
barn reset fix-login --keep-session
```

## Remove a task

Deleting a task removes its folder:

```sh
barn remove fix-login
```

Finish or reset a task *in progress* before you delete it.

## Next

- [Pass arguments to a harness](arguments.md): give a task's sessions options such as `--model`.
- [Customize Barn](customize/index.md): replace Barn's defaults with your own commands and messages.
