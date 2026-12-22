# Barn

Barn organizes, launches and watches agent tasks, whatever harness, account or org they run on.

- **Tasks are folders.** A task is a folder, `<status>/<name>/` in [your tasks folder](install.md#where-barn-keeps-things), holding a `TASK.md` and a `refs/` folder. Its status (to do, in progress or done) changes only when you run a `barn` command.
- **Launch on any account.** `barn start fix-login --account claude-code:work` starts the task as the harness's own background session, on the account you pick.
- **Watch it all.** `barn` shows what's in progress, on which account and for how long, what's to do, and each account's usage and limits.

## Who it's for

Barn is for anyone who runs coding agents on more than one task at a time, often on more than one account: a work account and a personal one, or a few accounts across orgs. It keeps track of which task runs where, moves a task to another account when one hits its limit, and leaves the agent itself to the harness.

Barn works with:

- **Claude Code**: background sessions, with stop, resume, usage and limit events.
- **Codex**: `codex exec` in the background, with resume and usage.
- **Grok Build**: headless sessions, with stop and resume.

## Your way, not Barn's

Every opinionated part of a command, such as how a task is written, which folder its session starts in, or what happens at a usage limit, is a *step* with a plain default. You replace a step with a shell command or a prompt. Bundle those into [recipes](recipes.md), and share them as [cookbooks](cookbooks.md), so your own way of working lives in your files, not in Barn.

## A 30-second tour

```sh
barn new fix-login "Fix the login redirect loop" --priority high   # a task in to do
barn start fix-login --account claude-code:work                     # launch it and open its session
barn                                                                # the dashboard
```

```text
In progress
  Task       Account           Folder                         Since
  fix-login  claude-code:work  ~/Tasks/in-progress/fix-login  12m

To do
  Task                 Priority  Due  Waiting on
  write-release-notes  medium

Done
  Nothing done yet.

Accounts
  Account               Signed in  5-hour            Weekly            Limit
  claude-code:personal  yes        12% · Mon 18:00   30% · Fri 09:00
  claude-code:work      yes        64% · Mon 16:00   41% · Thu 11:00
```

```sh
barn attach fix-login                              # open its session again
barn switch fix-login claude-code:personal         # carry on on another account
barn finish fix-login                              # move it to done and stop its session
```

Every command takes `--json` and prints one JSON object, so a script or another agent can drive Barn as easily as you can.

Next: [install Barn](install.md), then [get started](getting-started.md).
