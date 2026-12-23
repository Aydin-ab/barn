# Supported harnesses

A harness is the program a coding agent runs in. Barn can start, stop and resume sessions in each of these:

| Harness     | Name          | Sign-in folder                              | Fork | Usage and limits | Restore |
|-------------|---------------|---------------------------------------------|------|------------------|---------|
| Claude Code | `claude-code` | `CLAUDE_CONFIG_DIR`, `~/.claude` by default | yes  | yes              | yes     |
| Codex       | `codex`       | `CODEX_HOME`, `~/.codex` by default         | yes  | yes              | no      |
| Grok Build  | `grok`        | `GROK_HOME`, `~/.grok` by default           | no   | no               | no      |

- The name is the harness part of an account, as in `claude-code:work`, and of the `[accounts.<harness>]` and `[harness.<harness>]` tables in [your config](config/index.md).
- Each account's folder is its sign-in folder. Barn runs every harness command with that variable set to the folder, so each account keeps its own sign-in.
- A prompt handler with `session = "fork"` needs Fork. Without usage, Barn can't see an account hit a limit. [`barn restore`](cli.md#barn-restore) and the dashboard's `(stopped)` need Restore.

## Claude Code

- `barn start` runs `claude --bg`, and `barn attach` runs `claude attach`, or `claude --resume` once the session has stopped.
- Claude Code must trust the folder a session starts in. See [Trust your tasks folder in Claude Code](../install.md#trust-your-tasks-folder-in-claude-code).
- A background session runs until it's stopped. `barn restore` and the dashboard find the ones that stopped in `claude agents`.
- Each usage read asks Haiku to reply "ok", which costs a little of the account's own usage. [How usage is read](../explanation.md#how-usage-is-read) says why.
- Barn sets these flags itself, so `args` can't: `--bg`, `-n`/`--name`, `-p`/`--print`, `--output-format`, `--input-format`, `-r`/`--resume`, `-c`/`--continue`, `--session-id`, `--fork-session`.

## Codex

- `barn start` runs `codex exec` in the background, and `barn attach` runs `codex resume`.
- A session ends with each turn, so Barn can't tell a crash from a finished turn. `barn restore` leaves its tasks alone, and `barn attach` opens one to continue it.
- Usage is read through `codex app-server`, with no model call. A window that isn't 5 hours or a week is named by its length, such as `60-minute`.
- Barn sets these flags itself, so `args` can't: `--json`, `--skip-git-repo-check`.

## Grok Build

- `barn start` runs `grok` headless in the background, and `barn attach` runs `grok -r`.
- A session ends with each turn, so `barn restore` leaves its tasks alone. `barn attach` opens one to continue it.
- Grok Build doesn't report usage. Its accounts show `unknown`, and Barn never sees one hit a limit.
- It can't fork a session, so a prompt handler with `session = "fork"` fails with `E010`.
- Barn sets these flags itself, so `args` can't: `--prompt-file`, `--output-format`, `-s`/`--session-id`, `--cwd`, `-r`/`--resume`.

## fake

The `fake` harness is a stand-in for trying Barn and for tests. It runs no agent.
