# Supported harnesses

Check here which harnesses Barn works with, and what it can do in each. A harness is the program a coding agent runs in, such as Claude Code.

Barn can start, stop and resume sessions in each of these:

| Harness | Name | Sign-in folder | Fork | Usage and limits | Restore |
|---|---|---|---|---|---|
| Claude Code | `claude-code` | `CLAUDE_CONFIG_DIR`, `~/.claude` by default | ✅ | ✅ | ✅ |
| Codex | `codex` | `CODEX_HOME`, `~/.codex` by default | ✅ | ✅ | ❌ |
| Grok Build | `grok` | `GROK_HOME`, `~/.grok` by default | ❌ | ❌ | ❌ |

- The name goes in accounts and [config](config/index.md) tables, as in `claude-code:work` and `[accounts.claude-code]`.
- Barn sets the sign-in variable, such as `CLAUDE_CONFIG_DIR`, to each account's folder. So each account keeps its own sign-in.
- Fork lets a prompt handler copy a task's session with [`session = "fork"`](config/handlers.md#a-prompt-handlers-session).
- Usage and limits let Barn see an account hit its limit.
- Restore lets [`barn restore`](cli/sessions.md#barn-restore) and the dashboard find sessions that stopped.

## Claude Code

- `barn start` runs `claude --bg`. `barn attach` runs `claude attach`, or `claude --resume` once the session has stopped.
- A session runs in the background until it's stopped. `barn restore` and the dashboard find stopped ones in `claude agents`.
- Each usage read costs a little of the account's own usage. See [How usage is read](../explanation.md#how-usage-is-read).
- Barn sets these flags itself, so `args` can't: `--bg`, `-n`/`--name`, `-p`/`--print`, `--output-format`, `--input-format`, `-r`/`--resume`, `-c`/`--continue`, `--session-id`, `--fork-session`.

## Codex

- `barn start` runs `codex exec` in the background. `barn attach` runs `codex resume`.
- A session ends after each turn, so Barn can't tell a crash from a finished turn. `barn restore` leaves these tasks alone. `barn attach` opens the session to continue it.
- Usage reads make no model call, so they don't use the account's own usage.
- Barn sets these flags itself, so `args` can't: `--json`, `--skip-git-repo-check`.

## Grok Build

- `barn start` runs `grok` headless in the background. `barn attach` runs `grok -r`.
- A session ends after each turn, so `barn restore` leaves these tasks alone. `barn attach` opens the session to continue it.
- Grok Build doesn't report usage, so its accounts show `unknown`.
- Barn sets these flags itself, so `args` can't: `--prompt-file`, `--output-format`, `-s`/`--session-id`, `--cwd`, `-r`/`--resume`.
