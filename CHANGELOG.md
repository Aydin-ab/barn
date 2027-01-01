# Changelog

## 0.2.1 (2027-01-01)

- Barn marks each Claude Code session's folder trusted before it launches, on the account it launches on, so a new worktree, repository or account no longer needs Claude Code's trust prompt first. A launch Claude Code still refuses fails with its own reason, which names the folder.

## 0.2.0 (2026-12-31)

- A session a handler starts is named after its task, event and time, such as `fix-login-task-finished-20261229-143205`, instead of `<task>-event`, which every event session of a task shared. A second session from the same event gets `-2`.
- `barn new --set key=value` writes a key in the new task's `TASK.md` header, such as one a recipe matches. It's repeatable, takes plain text, and refuses a near miss of `work_dir`.
- `barn new` only makes the task's folder and its `TASK.md`. The `write_task` step and `$BARN_TEXT` are removed, and a config or recipe that still sets `write_task` fails to load until it's deleted. A task's session can flesh out its `TASK.md` when it starts.
- A step's handler reads the step's session in `data.session_id`, or null.
- `barn watch` checks an account whose harness is missing, or that's signed out, every 5 minutes instead of every poll.
- `barn recipe show` fills a recipe's own variables in its args, as a launch does.
- A Grok Build launch or resume that exits non-zero in its first 2 seconds fails, and the error gives the exit code when grok wrote nothing on stderr.
- Barn runs each session only with a sign-in folder your config lists, never one the task's `.barn.json` names, which could run the harness with another folder's settings.
- A message Barn sends into a running Claude Code session keeps only the session's recorded permission flags, and a `--settings` file only when your config or recipes pass it.
- A handler's message to the task's own session gets your recipes' harness args too, as `barn reopen` does, so a session it resumes keeps them.
- `barn switch` keeps how an already ended session ended, and no longer calls it still running.
- Barn doesn't read a `TASK.md` or `.barn.json` over 1 MiB, or an event log line over 16 MiB.
- A symlink in Barn's state or cache folder no longer makes Barn tighten its target to owner-only.
- A time with no UTC offset in a hand-edited `.barn.json` keeps its meaning when Barn rewrites the file: a zero time stays unset, and a clock time skipped by a daylight-saving change stays as written.

## 0.1.0 (2026-12-29)

The first public release.

- Each task is a folder in `~/barn-tasks` with a `TASK.md`. It stays in that folder whether it's *to do*, *in progress* or *done*.
- `barn new`, `barn edit` and `barn remove` manage tasks, `barn list`, `barn show` and `barn cd` find them, and `barn doctor` checks them.
- `barn` shows what's *in progress*, on which account and for how long, what's *to do*, and each account's usage and limits, which `barn accounts` shows on its own.
- A view replaces the dashboard with your own: a script that reads Barn's tasks and accounts as JSON. `default_view` makes `barn` show it, and `barn status --live` redraws it as things change.
- `barn start` starts a task as Claude Code's, Codex's or Grok Build's own background session, on the account you pick. `barn attach` opens it again. `barn finish` marks it *done*, `barn reopen` brings it back to *in progress*, and `barn reset` returns it to *to do*.
- `barn switch` moves a task to another account, by hand or at a usage limit.
- `barn restart` stops a task's session and resumes it, such as after a harness update. `--fresh` starts a new one instead.
- The dashboard marks the Claude Code sessions that stopped after a reboot, and `barn restore` resumes them. `barn attach --session` opens any earlier session of a task, even a *done* one.
- Your own shell command can replace each step of a command. An agent can write each new task, and a check can refuse any launch or finish. Recipes bundle these handlers, for one task or for the tasks they `match`. `barn recipe new` starts one, `barn recipe list` lists them, and `barn recipe show` shows what one would run.
- Cookbooks share recipes and views: a git repo in `cookbooks_dir`, with its recipes in `recipes/` and its views in `views/`. `barn cookbook add`, `update` and `remove` install, pull and delete them, and `barn cookbook check` checks one before you share it.
- An event log, which `barn events` prints, and event handlers, such as one that posts each finished task to a webhook.
- `barn watch` for usage limits, their resets and sessions that stop, and `barn doctor` to check the setup.
- `barn init` writes a starter config, with a `default` account for each supported harness on your `PATH`, and `barn config` prints it.
- Every command takes `--json` for scripts.
- Editor schemas for `config.toml` and `recipe.toml`, tab completion for fish and zsh from `barn completion`, and an [fzf](https://github.com/junegunn/fzf) picker for a missing task, account or recipe.
