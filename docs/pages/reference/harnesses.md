# Supported harnesses

A harness is the program a coding agent runs in, such as Claude Code.

Barn can start, stop and resume sessions in each of these:

| Harness     | Name          | Sign-in folder                              | Live prompts | Usage and limits | Restore | New args on resume |
| ----------- | ------------- | ------------------------------------------- | ------------ | ---------------- | ------- | ------------------ |
| Claude Code | `claude-code` | `CLAUDE_CONFIG_DIR`, `~/.claude` by default | ✅           | ✅               | ✅      | ❌                 |
| Codex       | `codex`       | `CODEX_HOME`, `~/.codex` by default         | ❌           | ✅               | ❌      | ✅                 |
| Grok Build  | `grok`        | `GROK_HOME`, `~/.grok` by default           | ❌           | ❌               | ❌      | ✅                 |

- The name goes in accounts and [config](configuration.md) tables, as in `claude-code:work` and `[accounts.claude-code]`.
- Barn sets the sign-in variable to each account's folder, so each account keeps its own sign-in.
- Live prompts let a [message](../concepts/handlers.md#send-to-the-tasks-session) with `session = "task"` reach a session that's still running.
- Usage and limits let Barn see when an account hits its limit.
- Restore lets `barn restore` and the dashboard find [sessions that stopped](cli/restore.md).
- New args on resume let `barn restart` and `barn reopen` give the session they resume new [arguments](../arguments.md). A harness without them needs `--fresh`, which starts a new session with the arguments.

## Usage reads

| Harness     | How Barn reads it                                                                           | Cost                            |
| ----------- | ------------------------------------------------------------------------------------------- | ------------------------------- |
| Claude Code | Asks Haiku to reply "ok", since Claude Code reports its limits only alongside a model reply | A little of the account's usage |
| Codex       | Asks Codex for the account's rate limits                                                    | None                            |
| Grok Build  | Barn can't read its usage                                                                   | None                            |

## Commands

| Harness     | To start                           | To open                                            | Flags `args` can't set                                                                                                                           |
| ----------- | ---------------------------------- | -------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------ |
| Claude Code | `claude --bg`                      | `claude attach`, or `claude --resume` once stopped | `--bg`, `-n`/`--name`, `-p`/`--print`, `--output-format`, `--input-format`, `-r`/`--resume`, `-c`/`--continue`, `--session-id`, `--fork-session` |
| Codex       | `codex exec`, in the background    | `codex resume`                                     | `--json`, `--skip-git-repo-check`                                                                                                                |
| Grok Build  | `grok`, headless in the background | `grok -r`                                          | `--prompt-file`, `--output-format`, `-s`/`--session-id`, `--cwd`, `-r`/`--resume`                                                                |

## Folder trust

Claude Code starts a background session only in a folder the account trusts. Before each launch, Barn marks the session's folder trusted, as accepting Claude Code's trust prompt there would:

- In a repository, the mark goes on the repository's root, or on the main checkout for a worktree, and covers the whole repository.
- Outside a repository, it goes on the folder itself.
- It's saved in the account's `.claude.json`: `~/.claude.json` for `~/.claude`, else the one in the account's folder.

Barn never marks your home folder or a folder above it, since Claude Code trusts the home folder for one session at a time. A launch that Claude Code still refuses fails with [`E014`](errors.md) and Claude Code's own reason.

Trust lets a folder's `.claude` settings run, hooks and MCP servers included, so start tasks only in repositories you trust.
