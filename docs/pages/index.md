# Barn

A task manager for your agent harnesses.

Barn starts your coding agents' tasks in the background and keeps track of them, on any harness and account.

- A task is a folder holding a `TASK.md` and a `refs/` folder. It sits in `todo/`, `in-progress/` or `done/`, inside [your tasks folder](reference/files.md), and moves only when you run a `barn` command.
- `barn start fix-login --account claude-code:work` starts a task as the harness's own background session, on the account you pick.
- `barn` shows each task with its account, how long it has run, and how close each account is to its limits.

## Who it's for

For anyone who runs coding agents on several tasks at once, often across accounts: a work and a personal one, or accounts in different orgs.

Barn tracks which task runs where, and moves a task to another account when its account hits a limit. Each harness still runs its own agent.

Barn works with:

- Claude Code: background sessions, with stop, resume, usage and limits.
- Codex: `codex exec` in the background, with resume, usage and limits.
- Grok Build: headless sessions, with stop and resume.

## Customization

Each decision Barn makes, such as the folder a session starts in or what happens at a usage limit, is a *step* with a plain default.

You can replace any step with a *handler*: a shell command or a prompt. A [recipe](recipes.md) bundles handlers into a folder you can share, and a [cookbook](cookbooks.md) is a git repo of recipes.

## Quick tour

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

With `--json`, every command prints one JSON object, for scripts and other agents.

Next: [install Barn](install.md), then [get started](getting-started.md).
