# Accounts and harnesses

Which accounts Barn can use, and how it runs each harness.

## `[accounts.<harness>]`

One line per account: `<name> = "<folder>"`, the folder that account signs in with. The harness is one of the [supported harnesses](../harnesses.md), which lists each one's sign-in folder. Any other is `E005`.

The name becomes part of a cache file's name, so an empty name, `.`, `..`, or one with a `/`, a `\` or a NUL character is `E005`. Quote a name that has a `.` in it, as in `"team.a" = "~/.claude-team"`.

```toml
[accounts.codex]
work = "~/.codex"

[accounts.grok]
work = "~/.grok"
```

Barn runs every harness command with the harness's sign-in variable set to the folder, so each account keeps its own sign-in. An empty folder shows as signed out. `barn doctor` reports a harness Barn doesn't know as `no harness named <h>`.

## `[harness.<harness>]`

| Key | Default | Meaning |
|---|---|---|
| `usage` | `"probe"` | `"probe"` or `"off"`. Any other value is `E005`. `"probe"` reads the account's usage and limits. `"off"` doesn't, and with it `barn watch` raises no `harness.limit`. A harness that doesn't report usage, as [Supported harnesses](../harnesses.md) lists, shows `unknown` whatever this says |
| `usage_every` | `"15m"` | How long a [usage read](#usage-reads) is reused, and how often `barn watch` polls each account. A [duration](index.md#durations). A bad one is `E005` |
| `args` | `[]` | A list of strings, the harness's command-line arguments for every session Barn launches on it: a task's, and a prompt handler's. They come first, before a recipe's `args`, then the command's own `-- <args>` or the prompt handler's `args`. See [Args](#args). `options` here is `E005`: it was renamed `args` |
| `dir` | `<cache>/harness/fake` | `fake` only: its sessions folder, a string. `BARN_FAKE_DIR` wins over it |

The harness is one of the [supported harnesses](../harnesses.md). A table for any other is `E005`, and so is any other key.

### Usage reads

- The dashboard, `barn accounts` and `barn watch` share each account's read. It's reused for `usage_every`, even one that gave nothing. `barn watch` picks up a newer read at its next check.
- A read is reused for 2 minutes instead, or for `usage_every` if that's shorter, when a window would reach its limit within 30 minutes at its pace.
- The pace is the faster of its rise since the previous read and its average since the window started. A window with no length or no reset time has no average, so on its first read it counts from 90%.
- An account found not installed or not signed in is checked again each time.

## Args

A session's arguments come from three places, in this order:

1. the config's `[harness.<h>] args`, for the harness the session launches on.
2. for a task's own sessions (`start`, `switch`, `reopen`), each recipe in effect's `[harness.<h>] args`, in the order recipes apply: defaults, then picks, with includes before the recipe that includes them.
3. the command's `-- <args>` for a task's session, or the handler's `args` for a prompt handler's session.

At launch, Barn fills in each `$NAME` and `${NAME}` in a config or recipe item, as [Values](values.md) says. Nothing else is read: there's no shell, so no `~`, quotes, splitting, globbing or `$(…)`, and each item stays exactly one argument. The command's own `-- <args>` were already read by your shell and pass as they are.

```toml
[harness.claude-code]
args = ["--model", "opus", "--add-dir", "$HOME/notes"]
```

Barn sets some flags itself, so `args` can't. [Supported harnesses](../harnesses.md) lists them for each harness. One of them, alone or as `--flag=value`, is `E005` in the config or a recipe, and a bad argument (exit 2) after `--`. An item `--` ends the flags, so nothing after it is checked.

A prompt handler's `args` are checked for its `account`'s harness, else `default_account`'s. They're checked again when it runs, for the harness it runs on, and a flag Barn sets there fails the handler. With `session = "task"` or `"fork"`, that's the only check.
