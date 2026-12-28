# Barn

A task manager for your agent harnesses.
{ .lead }

Barn runs coding agents on several tasks at once across your [accounts](reference/config/accounts.md) and harnesses. It starts each agent in the background and keeps track of every task for you.

A harness is the program a coding agent runs in, such as Claude Code or Codex.

![A terminal recording: barn creates the task fix-login, starts it on Claude Code's work account, shows it in progress with each account's usage, switches it to the personal account with more room, finishes it and shows it done.](assets/demo.gif)

## What you can do

- Write down tasks and start an agent on each one with the account you choose.
- See each task's account and running time, along with how close each account is to its usage limits. You can also [customize the dashboard](views.md).
- Move a task to another account by hand or [have Barn move it when an account hits its limit](customize/limits.md).
- [Customize how Barn runs your tasks](customize/index.md) with your own shell commands and messages.
- Bundle your setups into [recipes](recipes.md) that you can combine and [share as a cookbook](cookbooks.md). You can start from the recipes in the official [barn-cookbook](https://github.com/Aydin-ab/barn-cookbook).

## How it works

Each agent works in its harness's own session, and how it solves a task is up to you. Barn sits one level up and manages the tasks on your machine.

Barn has [one rule](explanation/what-barn-is.md#one-rule-the-rest-is-yours): each task is a folder that you and your agents can read and edit with any tool. You can change everything else, from where a session starts to what happens at a usage limit.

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
- Read [what Barn is and isn't](explanation/what-barn-is.md) for the ideas behind it.
