# Get started

Install Barn, then take a first task from idea to done, in about five minutes.

You need Claude Code, installed and signed in. For Codex or Grok Build, name [their accounts](reference/config.md#accountsharness) in step 2 instead.

## 1. Install and initialize

```sh
brew install Aydin-ab/tap/barn
```

There are [other ways to install](install.md#install-the-binary). Then:

```sh
barn init
```

Barn prints where it put [your config and your tasks folder](reference/files.md).

## 2. Name your accounts

Open your config:

```sh
barn config --edit
```

List each account you sign in with, as `name = "its config folder"`, and pick a default. Replace the starter's `default` account, or keep it:

```toml
default_account = "claude-code:work"

[accounts.claude-code]
work = "~/.claude"
personal = "~/.claude-personal"
```

Save it and run `barn config`. It prints the accounts you listed.

## 3. Check everything

First, [trust your tasks folder in Claude Code](install.md#trust-your-tasks-folder-in-claude-code), once per account. Then:

```sh
barn doctor
```

Each line starts with `ok` or `fail`, and warnings start with `barn: warning:`. Fix any `fail` before you go on: an account that isn't signed in, a folder that's missing, a config file others can write. For that last one:

```sh
chmod 600 ~/.config/barn/config.toml
```

Run `barn doctor` again until every line says `ok`.

## 4. Capture a task

```sh
barn new fix-login "Fix the login redirect loop" --priority high
```

```text
Created fix-login.
```

Open `todo/fix-login/TASK.md` in your tasks folder. It holds your text under a short YAML header, and you can add detail:

```markdown
---
type: other
created: 2026-12-20
priority: high
source: typed by user
---
# fix-login

Fix the login redirect loop
```

Files the agent should read go in the `refs/` folder next to it.

## 5. Start it

```sh
barn start fix-login
```

```text
Started fix-login on claude-code:work in ~/Tasks/in-progress/fix-login (session 46457969).
```

The agent's session opens in your terminal. Leave it the way you leave any Claude Code session. It keeps running.

## 6. Watch it

```sh
barn
```

The dashboard shows `fix-login` in progress, with its account and how long it has run. Open its session again:

```sh
barn attach fix-login
```

## 7. Finish it

```sh
barn finish fix-login
```

```text
Finished fix-login; session 46457969 stopped.
```

Run `barn` once more. The task is under Done.

## Next

- [Manage tasks](tasks.md): switch accounts, reopen a task, reset it.
- [Handle usage limits](limits.md): move tasks to another account when theirs hits a limit.
- [Write a recipe](recipes.md): start each task in a fresh worktree, for example.
- [How Barn works](explanation.md): the ideas behind the commands.
