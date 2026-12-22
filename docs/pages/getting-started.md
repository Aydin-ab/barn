# Getting started

From a fresh install to a first task, finished. This takes about five minutes and assumes Claude Code. For Codex or Grok Build, swap the account names as shown in step 2.

## 1. Install and initialize

Install Barn one of the ways on the [install page](install.md), then:

```sh
barn init
```

It prints where it put [your config and your tasks folder](install.md#where-barn-keeps-things).

## 2. Name your accounts

Open your config:

```sh
barn config --edit
```

List each account you sign in with, as `name = "its config folder"`, and pick the one `barn start` uses by default:

```toml
default_account = "claude-code:work"

[accounts.claude-code]
work = "~/.claude"
personal = "~/.claude-personal"
```

Codex and Grok Build accounts work the same way: the folder is the harness's `CODEX_HOME` or `GROK_HOME`:

```toml
[accounts.codex]
work = "~/.codex"

[accounts.grok]
work = "~/.grok"
```

## 3. Check everything

```sh
barn doctor
```

Each line starts with `ok` or `fail`, and warnings come on stderr as `barn: warning: …`. Fix any `fail` before you go on: an account that isn't signed in, a config file others can write, a folder that's missing.

For Claude Code, trust your tasks folder once per account, as shown in [Folder trust](install.md#folder-trust-for-claude-code).

## 4. Capture a task

```sh
barn new fix-login "Fix the login redirect loop" --priority high
```

```text
Created fix-login.
```

This creates `todo/fix-login/` in your tasks folder, with a `TASK.md`, written from your text and flags, and an empty `refs/` folder for anything the agent should read. Open `TASK.md` and add detail if you like. It's plain Markdown with a short YAML header:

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

You can leave the name out, and Barn names the task from its text:

```sh
barn new "write the release notes"     # Created write-the-release-notes.
```

## 5. Start it

```sh
barn start fix-login
```

```text
Started fix-login on claude-code:work in ~/Tasks/in-progress/fix-login (session 46457969).
```

The task moves to `in-progress/`, and the agent starts as a background session on `default_account`, with the prompt "Do the task in TASK.md at `<path>`." Barn then opens the session in this terminal. Leave it the harness's way. The session keeps running.

`--account claude-code:personal` picks another account, `--folder ~/src/api` starts the session in another folder, such as the repo the task is about, and `--no-open` starts it without opening it.

## 6. Watch it

```sh
barn
```

The dashboard shows what's in progress (with its account, folder and how long it has run), what's to do, the last few done, and each account's usage and limits. To look at the session again:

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

The task moves to `done/` and Barn stops its session. Changed your mind? `barn reopen fix-login` brings it back to in progress and resumes the session.

## Next

- [Everyday use](everyday-use.md): switching accounts, limits, events, and driving Barn from scripts.
- [Recipes](recipes.md): make Barn work your way, such as starting each task in a fresh worktree.
