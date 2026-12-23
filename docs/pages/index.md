# Barn

A task manager for your agent harnesses.

Barn starts your coding agents on tasks in the background and keeps track of them, whether you use one account or several. It works with agent harnesses, the programs your agents run in, such as Claude Code and Codex.

![A terminal recording: barn creates the task fix-login, starts it on Claude Code's work account, shows it in progress with each account's usage, switches it to the personal account, which has more room, finishes it, and shows it done.](assets/demo.gif)

## What you can do

- Write down tasks for your agents and keep track of each one until it's done.
- Start an agent on a task with the account you choose. It keeps working in the background, and you can jump back into its session at any time.
- See what's running, on which account and for how long, and how close each account is to its usage limits.
- Move a task to another account by hand, or [have Barn move it when an account hits its limit](limits.md). A new session there continues the work, without the old conversation.
- [Customize how Barn runs your tasks](handlers.md). For example, start each one in its own git worktree.
- Bundle your favorite setups into [recipes](recipes.md), combine them, and [share them as a cookbook](cookbooks.md). The [community cookbook](https://github.com/Aydin-ab/barn-cookbook) has recipes to start from.

## How it works

Each agent works in its harness's own session, and how it solves a task is still up to you. Barn sits one level up and manages the tasks across the harnesses and accounts on your machine.

Barn's only opinion is that each task is a folder, which you and your agents can read and edit with any tool. You can change everything else, from where a session starts to what happens at a usage limit.

Some harnesses don't report usage, so Barn can't see their limits. [Supported harnesses](reference/harnesses.md) lists what Barn can do in each.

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
- [Get started](getting-started.md) by naming your accounts and taking a first task from idea to done, in about five minutes.
- Read [how Barn works](explanation.md) for the ideas behind it.
