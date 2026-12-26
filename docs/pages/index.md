# Barn

A task manager for your agent harnesses.
{ .lead }

Use it to run coding agents on several tasks at once, across your accounts and harnesses.

A harness is the program a coding agent runs in, such as Claude Code or Codex.

Barn starts each agent in the background and keeps track of every task for you.

![A terminal recording: barn creates the task fix-login, starts it on Claude Code's work account, shows it in progress with each account's usage, switches it to the personal account with more room, finishes it and shows it done.](assets/demo.gif)

## What you can do

- Write down tasks and start an agent on each, with the account you choose.
- See what's running, on which account and for how long, and how close each account is to its usage limits. Or [make your own dashboard](views.md).
- Move a task to another account by hand, or [have Barn move it when an account hits its limit](limits.md).
- [Customize how Barn runs your tasks](handlers.md). For example, start each one in its own git worktree.
- Bundle your favorite setups into [recipes](recipes.md), combine them, and [share them as a cookbook](cookbooks.md). Start from the recipes in [barn-cookbook](https://github.com/Aydin-ab/barn-cookbook), the official cookbook.

## How it works

Each agent works in its harness's own session. How it solves a task is up to you.

Barn sits one level up and manages the tasks on your machine.

Barn's only opinion is that each task is a folder, which you and your agents can read and edit with any tool. You can change everything else, from where a session starts to what happens at a usage limit.

Barn sees the limits of each [harness that reports usage](reference/harnesses.md).

## A quick look

```sh
barn new fix-login "Fix the login redirect loop"   # note down a task
barn start fix-login --account claude-code:work    # start an agent on it and open its session
barn                                               # see what's running
barn attach fix-login                              # open its session again
barn switch fix-login claude-code:personal         # move it to another account
barn finish fix-login                              # mark it done and stop its session
```

## Next steps

- [Install Barn](install.md) on macOS or Linux.
- [Run your first task](getting-started.md): set up your accounts, start an agent on a task and finish it.
- Read [how Barn works](explanation/tasks-and-sessions.md) for the ideas behind it.
