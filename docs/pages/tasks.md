# Manage tasks

Take a task from capture to done, and move it between accounts on the way.

A unique start of a task's name is enough: `barn start fix` finds `fix-login`. `barn <command> --help` lists a command's options, and [Commands](reference/cli.md) has them all.

## Capture a task

```sh
barn new fix-login "Fix the login redirect loop" --priority high
```

This creates `todo/fix-login/` in [your tasks folder](reference/files.md), with a `TASK.md` written from your text and flags, and an empty `refs/` folder for files the agent should read.

Put the text in quotes, as one argument. Without a name, Barn names the task from its text:

```sh
barn new "write the release notes"     # Created write-the-release-notes.
```

- `--type`, `--priority` and `--due YYYY-MM-DD` fill those fields.
- `--from <link>` keeps a link the task came from, such as an issue.
- `--start` starts the task at once.

## Find and check tasks

- `barn list` lists what's to do and in progress. `--all` adds done, and `--status todo` shows one status.
- `barn show <task>` prints a task's `TASK.md`, with its status, account, folder, sessions and recipes.
- `barn cd <task>` prints its folder, for `cd "$(barn cd fix-login)"`. With a [shell function](install.md#change-folder-with-barn-cd), it goes there.
- `barn validate` checks each `TASK.md` in to do and in progress. `barn validate <task>` checks one.

## Start a task

```sh
barn start fix-login --account claude-code:work
```

The task moves to in progress, its session starts in the background on that account, and Barn opens it in this terminal. Leave it the harness's way. The session keeps running.

An account is written `harness:name`, such as `claude-code:work`, `codex:work` or `grok:work`.

- Without `--account`, Barn uses `default_account` from your config.
- `--folder ~/src/api` starts the session in another folder, such as the repo the task is about.
- `--no-open` starts it without opening it.
- Anything after `--` goes to the harness: `barn start fix-login -- --model opus`.

## See what's running

```sh
barn
```

The dashboard shows the tasks in progress, the ones to do, the last few done, and each account's usage. `barn status` is the same, and `barn accounts` shows [the accounts alone](limits.md#see-how-close-each-account-is).

## Open a task's session

```sh
barn attach fix-login
```

The task's current session opens in this terminal, with the harness's own resume command.

## Switch a task to another account

```sh
barn switch fix-login claude-code:personal
```

Barn stops the current session where the harness can, and starts a new one on the other account, in the same folder. The new session is told to continue where the last one stopped. The task stays in progress.

You can switch across harnesses too: `barn switch fix-login codex:work`.

If Claude Code refuses with `E014`, [trust your tasks folder](install.md#trust-your-tasks-folder-in-claude-code) on that account. [Why a switch starts a fresh session](explanation.md#why-a-switch-starts-a-fresh-session) has the reason for the new session.

## Finish a task

```sh
barn finish fix-login
```

The task moves to done, and Barn stops its session where the harness can. `--keep-session` leaves it running. Barn says which happened:

```text
Finished fix-login; session 46457969 stopped.
Finished fix-login. Session 46457969 on claude-code:work is still running.
```

If you set a `finish` step, such as a check that the branch is pushed, and it fails, the task stays in progress. `--force` finishes it anyway.

## Reopen a finished task

```sh
barn reopen fix-login
```

The task moves back to in progress. Barn resumes its last session where the harness can, or starts a new one. `--fresh` always starts a new one.

## Put a task back in to do

```sh
barn reset fix-login
```

The task moves from in progress to to do, and Barn stops its session. `--keep-session` leaves it running.

## Delete a task

```sh
barn rm fix-login
```

`barn rm` takes the exact name and deletes the task's folder. It refuses a task in progress, and one that other tasks depend on unless you add `-f`.
