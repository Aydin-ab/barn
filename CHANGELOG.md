# Changelog

Notable changes to Barn, newest first.

## Unreleased

## 0.1.0 (2026-12-22)

The first public release.

- Each task is a folder in `~/barn-tasks` with a `TASK.md`. Its status (to do, in progress, done) is kept in the folder, which never moves. `barn new`, `barn validate` and `barn rm` manage them.
- `barn` shows what's in progress, on which account and for how long, what's to do, and each account's usage and limits.
- Views: your own dashboard, a script that reads Barn's tasks and accounts as JSON. `default_view` makes `barn` show it, and `barn status --live` redraws it as things change. Cookbooks can share views in `views/`.
- A task starts as Claude Code's, Codex's or Grok Build's own background session, on the account you pick. `barn attach` opens it again, and `barn switch` moves it to another account, by hand or at a usage limit. After a reboot, the dashboard marks the Claude Code sessions that stopped and `barn restore` resumes them, and `barn attach --session` opens any earlier session of a task, *done* ones included.
- Every opinionated step of a command is a handler you can replace with a shell command or a prompt, and a check can refuse any launch or finish. Recipes bundle handlers, picked per task or applied to the tasks they `match`, and `--var` passes a value for one command to the handlers that declare it.
- Cookbooks share recipes: a folder or git repo in `cookbooks_dir`, with its recipes in `recipes/`. `barn cookbook add`, `update` and `rm` install, pull and remove them.
- Event handlers, such as one that posts each finished task to a webhook.
- `barn watch` for usage limits, their resets and sessions that stop, and `barn doctor` to check the setup.
- `barn init` writes a starter config, with a `default` account for each supported harness on your `PATH`.
- Every command takes `--json` and prints one JSON object.
- Editor schemas for `config.toml` and `recipe.toml`, tab completion for fish and zsh, and an [fzf](https://github.com/junegunn/fzf) picker for a missing task, account or recipe.
