# Accounts and harnesses

An account is one sign-in to a [harness](../harnesses.md), such as your work account on Claude Code. You can use several to keep tasks running when one hits its usage limit or to keep work and personal tasks apart.

Your config lists your accounts and can also set how Barn reads each harness's usage and which arguments its sessions get.

## `[accounts.<harness>]`

Each line names an account and the folder it signs in with:

```toml
[accounts.codex]
work = "~/.codex"

[accounts.grok]
work = "~/.grok"
```

`<harness>` is the name of a [supported harness](../harnesses.md).

An account whose folder is empty shows as signed out.

## `[harness.<harness>]`

| Key              | Default   | Meaning                                                                                                                                                                                                           |
| ---------------- | --------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `usage`          | `"probe"` | Whether Barn reads each account's usage. Barn can't see or react to limits when this is `"off"`                                                                                                                   |
| `usage_interval` | `"15m"`   | How long Barn reuses a [usage read](#usage-reads) before it reads again, as a [duration](index.md#durations). It drops to 2 minutes when a [usage window](../glossary.md) would reach its limit within 30 minutes |
| `args`           | `[]`      | Arguments for every session on this harness, as a list of strings. See [Harness arguments](#harness-arguments)                                                                                                    |

### Usage reads

The dashboard, `barn accounts` and `barn watch` share each account's usage read.

An account that isn't installed or signed in is checked every time.

## Harness arguments

Barn adds a session's arguments in this order:

1. Your config's `args` for the harness
2. Each recipe's `args`, in the order the recipes apply. Only a task's own session gets them
3. The command's `-- <args>`, or a message's own `args` for its session

See [Pass arguments to a harness](../../arguments.md) to set them.
