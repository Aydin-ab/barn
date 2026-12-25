# Accounts and harnesses

Use several accounts to keep tasks running when one hits its usage limit, or to keep work and personal tasks apart. An account is one sign-in to a harness, such as your work account on Claude Code.

Your accounts go in your config, with their sign-in folders. Each harness also takes settings for its usage reads and the arguments its sessions get.

## `[accounts.<harness>]`

Each line names an account and the folder it signs in with:

```toml
[accounts.codex]
work = "~/.codex"

[accounts.grok]
work = "~/.grok"
```

See the list of [supported harnesses](../harnesses.md).

Barn runs the harness with the account's folder, so each account keeps its own sign-in. An account whose folder is empty shows as signed out.

## `[harness.<harness>]`

Each table sets how Barn runs one harness:

| Key | Default | Meaning |
|---|---|---|
| `usage` | `"probe"` | `"probe"` reads each account's usage and limits, and `"off"` stops the reads, so Barn sees no limits |
| `usage_every` | `"15m"` | How long a [usage read](#usage-reads) is reused, as a [duration](index.md#durations) of at least 5 minutes |
| `args` | `[]` | Arguments for every session on this harness, as a list of strings. See [Args](#args) |

### Usage reads

The dashboard, `barn accounts` and `barn watch` share each account's usage read and reuse it for `usage_every`, or for only 2 minutes when a window would reach its limit within 30 minutes.

An account that isn't installed or signed in is checked every time.

## Args

A session's arguments come from three places, in this order:

1. Your config's `args` for the harness the session launches on.
2. Each recipe's `args` for that harness, in the order the recipes apply. Only a task's own sessions get them, from `start`, `switch` and `reopen`.
3. The command's `-- <args>` for a task's session, or the handler's `args` for a prompt handler's session.

Write each argument as its own string:

```toml
[harness.claude-code]
args = ["--model", "opus", "--add-dir", "$HOME/notes"]
```

Barn fills in each `$NAME` and `${NAME}`, and passes each string as one argument. There's no shell, so `~`, quotes, `*` and `$(…)` stay as written.

See [Values](values.md) for the variables Barn sets.

`args` can't include a flag that Barn sets itself, such as Claude Code's `--resume`, and neither can a prompt handler's. See [Supported harnesses](../harnesses.md) for each harness's flags.
