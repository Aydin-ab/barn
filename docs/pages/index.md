# Barn

A task manager for your agent harnesses.
{ .lead }

Barn runs coding agents on several tasks at once across your [accounts](concepts/accounts.md) and harnesses. It starts each agent in the background and keeps track of every task for you.

A harness is the program a coding agent runs in, such as Claude Code or Codex.

![A terminal recording: barn creates the task fix-login, starts it on Claude Code's work account, shows it in progress with each account's usage, switches it to the personal account with more room, finishes it and shows it done.](assets/demo.gif)

## What you can do

- [Start tasks](getting-started.md) in the background, each on the account you choose.
- [See every task](tasks.md#view-the-dashboard) and each account's usage on one dashboard.
- [Switch accounts](customize/limits.md) by hand, or automatically at a usage limit.
- [Customize each step](customize/index.md) with your own commands and messages.
- [Replace the dashboard](views.md) with your own.
- [Write recipes](recipes.md) and share them as cookbooks.

## How it works

Each agent works in its harness's own session, and how it solves a task is up to you. Barn sits one level up and manages the tasks on your machine.

Barn has one rule: each task is a folder with a `TASK.md` that you and your agents can edit with any tool. Everything else is a default you can change, from where a session starts to what happens at a usage limit. See [Why Barn has one rule](explanation/what-barn-is.md#why-barn-has-one-rule) for more.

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

## Next

- [Install Barn](install.md): get it running on macOS or Linux.
- [Run your first task](getting-started.md): set up your accounts, start an agent on a task and finish it.
- [Why Barn works this way](explanation/what-barn-is.md): the ideas behind the commands.
