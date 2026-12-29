# Changelog

## Unreleased

## 0.1.0 (2026-12-22)

The first public release.

- Each task is a folder in `~/barn-tasks` with a `TASK.md`. It stays in that folder whether it's *to do*, *in progress* or *done*.
- `barn new`, `barn edit` and `barn remove` manage tasks, and `barn doctor` checks them.
- `barn` shows what's *in progress*, on which account and for how long, what's *to do*, and each account's usage and limits.
- A view replaces the dashboard with your own: a script that reads Barn's tasks and accounts as JSON. `default_view` makes `barn` show it, and `barn status --live` redraws it as things change.
- A task starts as Claude Code's, Codex's or Grok Build's own background session, on the account you pick. `barn attach` opens it again.
- `barn switch` moves a task to another account, by hand or at a usage limit.
- `barn restart` stops a task's session and resumes it, such as after a harness update. `--fresh` starts a new one instead.
- The dashboard marks the Claude Code sessions that stopped after a reboot, and `barn restore` resumes them. `barn attach --session` opens any earlier session of a task, even a *done* one.
- Your own shell command can replace each step of a command. An agent can write each new task, and a check can refuse any launch or finish. Recipes bundle these handlers, for one task or for the tasks they `match`. `barn recipe new` starts one, `barn recipe list` lists them, and `barn recipe show` shows what one would run.
- Cookbooks share recipes and views: a git repo in `cookbooks_dir`, with its recipes in `recipes/` and its views in `views/`. `barn cookbook add`, `update` and `remove` install, pull and delete them, and `barn cookbook check` checks one before you share it.
- Event handlers, such as one that posts each finished task to a webhook.
- `barn watch` for usage limits, their resets and sessions that stop, and `barn doctor` to check the setup.
- `barn init` writes a starter config, with a `default` account for each supported harness on your `PATH`.
- Every command takes `--json` for scripts.
- Editor schemas for `config.toml` and `recipe.toml`, tab completion for fish and zsh, and an [fzf](https://github.com/junegunn/fzf) picker for a missing task, account or recipe.
