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

## What Barn runs

| Harness | To start | To open | Flags `args` can't set |
|---|---|---|---|
| Claude Code | `claude --bg` | `claude attach`, or `claude --resume` once stopped | `--bg`, `-n`/`--name`, `-p`/`--print`, `--output-format`, `--input-format`, `-r`/`--resume`, `-c`/`--continue`, `--session-id`, `--fork-session` |
| Codex | `codex exec`, in the background | `codex resume` | `--json`, `--skip-git-repo-check` |
| Grok Build | `grok`, headless in the background | `grok -r` | `--prompt-file`, `--output-format`, `-s`/`--session-id`, `--cwd`, `-r`/`--resume` |
