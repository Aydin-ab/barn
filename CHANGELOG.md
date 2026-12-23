# Changelog

Notable changes to Barn, newest first.

## Unreleased

- The docs are now a tutorial, how-to guides, a reference and an explanation. The Everyday use page is split across them.

## 0.1.0 (2026-12-22)

The first public release.

- Tasks are folders in `~/Tasks` (to do, in progress, done), each with a `TASK.md`. `barn new`, `barn validate` and `barn rm` manage them.
- `barn` shows what's in progress, on which account and for how long, what's to do, and each account's usage and limits.
- A task starts as Claude Code's, Codex's or Grok Build's own background session, on the account you pick. `barn attach` opens it again, and `barn switch` moves it to another account, by hand or at a usage limit.
- Every opinionated step of a command is a handler you can replace with a shell command or a prompt. Recipes bundle handlers, picked per task or applied by `when` rules.
- Cookbooks share recipes: a folder or git repo in `cookbooks_dir`.
- Event handlers, `barn watch` for harness events, and `barn doctor` to check the setup.
- Every command takes `--json` and prints one JSON object.
- Editor schemas for `config.toml` and `recipe.toml`, tab completion for fish and zsh, and an [fzf](https://github.com/junegunn/fzf) picker for a missing task, account or recipe.
