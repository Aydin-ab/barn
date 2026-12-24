# Accounts and harnesses

Which accounts Barn can use, and how it runs each harness.

## `[accounts.<harness>]`

Each line names an account and the folder it signs in with:

```toml
[accounts.codex]
work = "~/.codex"

[accounts.grok]
work = "~/.grok"
```

The harness is one of the [supported harnesses](../harnesses.md), which lists each one's sign-in folder.

Barn runs the harness with the account's folder, so each account keeps its own sign-in. An account whose folder is empty shows as signed out.

## `[harness.<harness>]`

Each table sets how Barn runs one harness:

| Key | Default | Meaning |
|---|---|---|
| `usage` | `"probe"` | `"probe"` reads each account's usage and limits, and `"off"` stops the reads, so Barn sees no limits |
| `usage_every` | `"15m"` | How long a [usage read](#usage-reads) is reused, as a [duration](index.md#durations) of at least 5 minutes |
| `args` | `[]` | Arguments for every session on this harness, as a list of strings, as [Args](#args) says |
| `dir` | `<cache>/harness/fake` | For the `fake` harness only: the folder for its sessions, which `BARN_FAKE_DIR` overrides |

### Usage reads

Barn reuses each account's usage read for a while:

- The dashboard, `barn accounts` and `barn watch` share each account's read and reuse it for `usage_every`, even when it gave nothing. `barn watch` picks up a newer read at its next check.
- A read is reused for only 2 minutes near a limit, when a window would reach it within 30 minutes at its pace.
- The pace is the faster of two: the rise since the previous read, and the average since the window started.
- An account found not installed or not signed in is checked again each time.

## Args

A session's arguments come from three places, in this order:

1. Your config's `args` for the harness the session launches on.
2. For a task's own sessions, from `start`, `switch` and `reopen`: each recipe's `args` for that harness, in the order the recipes apply.
3. The command's `-- <args>` for a task's session, or the handler's `args` for a prompt handler's session.

Write each argument as its own string:

```toml
[harness.claude-code]
args = ["--model", "opus", "--add-dir", "$HOME/notes"]
```

Barn fills in each `$NAME` and `${NAME}`, as [Values](values.md) says, and passes each string as one argument. There's no shell, so `~`, quotes, `*` and `$(…)` stay as written.

Barn sets some flags itself, as [Supported harnesses](../harnesses.md) lists for each harness, so `args` can't set them. That holds for a prompt handler's `args` too, on the harness it runs on.
