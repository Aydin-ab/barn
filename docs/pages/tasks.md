# Manage tasks

Create tasks, start agents on them, move them between accounts and finish them.

## Create a task

```sh
barn new fix-login "Fix the login redirect loop" --priority high
```

This creates `todo/fix-login/` in [your tasks folder](reference/files.md), with a `TASK.md` written from your text and flags. `--priority`, `--type` and `--due YYYY-MM-DD` each set their field.

You can leave out the name, and Barn names the task from its text:

```sh
barn new "write the release notes"     # Created write-the-release-notes.
```

You can keep a link to where the task came from, such as a Jira ticket or a Slack message:

```sh
barn new fix-login --from https://jira.example.com/browse/WEB-42
```

You can create a task and start it at once:

```sh
barn new fix-login --start
```

## Find and check tasks

You can list the tasks *to do* and *in progress*:

```sh
barn list
```

Add `--all` to include the *done* ones.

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

Leave out the name to check every task *to do* and *in progress*.

## Start a task

```sh
barn start fix-login --account claude-code:work
```

The task moves to *in progress*, its session starts in the background on that account, and Barn opens it in this terminal. When you detach, the session keeps running.

An account is written `harness:name`, such as `claude-code:work`. See the list of [Supported harnesses](reference/harnesses.md). Without `--account`, Barn uses the `default_account` from your config.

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

```sh
barn
```

The dashboard shows the tasks *in progress*, the ones *to do*, the last few *done*, and each account's usage. `barn status` is the same, and `barn accounts` shows [the accounts alone](limits.md#check-each-accounts-usage).

## Open a task's session

```sh
barn attach fix-login
```

The task's current session opens in this terminal, with the harness's own resume command.

## Switch a task to another account

```sh
barn switch fix-login claude-code:personal
```

Barn starts a new session on the other account in the same folder, and tells it to continue where the last one stopped. It stops the old session where the harness can. See [why a switch starts a fresh session](explanation.md#why-a-switch-starts-a-fresh-session).

You can switch across harnesses too:

```sh
barn switch fix-login codex:work
```

Claude Code only starts in a folder the account trusts. [Trust your tasks folder](install.md#trust-your-tasks-folder-in-claude-code) on each account you switch to.

## Finish a task

```sh
barn finish fix-login
```

The task moves to *done*, and Barn stops its session where the harness can. Add `--keep-session` to leave it running. Barn says which happened:

```text
Finished fix-login; session 46457969 stopped.
Finished fix-login. Session 46457969 on claude-code:work is still running.
```

If you set a `finish` step, such as a check that the branch is pushed, and it fails, the task stays *in progress*. Add `--force` to finish it anyway.

## Reopen a finished task

```sh
barn reopen fix-login
```

The task moves back to *in progress*. Barn resumes its last session where the harness can, or starts a new one. Add `--fresh` to always start a new one.

## Put a task back in *to do*

```sh
barn reset fix-login
```

The task moves from *in progress* to *to do*, and Barn stops its session. Add `--keep-session` to leave it running.

## Delete a task

```sh
barn rm fix-login
```

It takes the task's exact name and deletes its folder. It refuses a task *in progress*, and one that other tasks depend on unless you add `-f`.
