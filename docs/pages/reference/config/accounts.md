# Accounts and harnesses

Use several accounts to keep tasks running when one hits its usage limit, or to keep work and personal tasks apart. An account is one sign-in to a harness, such as your work account on Claude Code.

Your accounts go in your config. Each harness also takes settings for its usage reads and the arguments its sessions get.

## `[accounts.<harness>]`

Each line names an account and the folder it signs in with:

```toml
[accounts.codex]
work = "~/.codex"

[accounts.grok]
work = "~/.grok"
```

See the list of [supported harnesses](../harnesses.md).

An account whose folder is empty shows as signed out.

## `[harness.<harness>]`

| Key | Default | Meaning |
|---|---|---|
| `usage` | `"probe"` | Whether Barn reads each account's usage. Disable with `"off"` to stop the reads, making Barn unable to see or react to limits |
| `usage_every` | `"15m"` | How long Barn reuses a [usage read](#usage-reads) before it reads again: a [duration](index.md#durations) of 5 minutes or more |
| `args` | `[]` | Arguments for every session on this harness, as a list of strings. See [Harness arguments](#harness-arguments) |

### Usage reads

The dashboard, `barn accounts` and `barn watch` share each account's usage read, and reuse it for `usage_every`.

!!! note

    When a window would reach its limit within 30 minutes, Barn reuses a read for only 2 minutes, to stay accurate as the limit nears.

An account that isn't installed or signed in is checked every time.

## Harness arguments

Every session starts with your config's `args` for its harness.

A task's own session, from `start`, `switch` or `reopen`, then gets each recipe's `args` in the order the recipes apply, then the command's `-- <args>`.

A prompt handler's session then gets the handler's own `args`.

Write each argument as its own string:

```toml
[harness.claude-code]
args = ["--model", "opus", "--add-dir", "$HOME/notes"]
```

Barn fills in each `$NAME` and `${NAME}`, and passes each string as one argument. There's no shell, so `~`, quotes, `*` and `$(…)` stay as written.

See [Values](values.md) for the variables Barn sets.

`args` can't include a flag that Barn sets itself, such as Claude Code's `--resume`, and neither can a prompt handler's. See [Supported harnesses](../harnesses.md) for each harness's flags.
