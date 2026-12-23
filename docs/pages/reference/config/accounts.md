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

The harness is one of the [supported harnesses](../harnesses.md), which lists each one's sign-in folder. Barn runs the harness with the account's folder, so each account keeps its own sign-in. An account whose folder is empty shows as signed out.

A name can't be empty, `.` or `..`, and can't hold a `/`, a `\` or a NUL character, since it becomes part of a file name. Quote a name with a `.` in it, as in `"team.a" = "~/.claude-team"`.

## `[harness.<harness>]`

Each table sets how Barn runs one harness:

| Key | Default | Meaning |
|---|---|---|
| `usage` | `"probe"` | `"probe"` reads each account's usage and limits. `"off"` stops the reads, so Barn sees no limit on this harness. A harness that doesn't report usage shows `unknown` either way, as [Supported harnesses](../harnesses.md) lists |
| `usage_every` | `"15m"` | How long a [usage read](#usage-reads) is reused, and so how often `barn watch` reads each account. A [duration](index.md#durations) of 5 minutes or more, since each read runs the harness, unless `usage` is `"off"` |
| `args` | `[]` | Arguments for every session Barn launches on this harness, a task's or a prompt handler's, as a list of strings. They come first. See [Args](#args) |
| `dir` | `<cache>/harness/fake` | For the `fake` harness only: the folder for its sessions. `BARN_FAKE_DIR` overrides it |

Barn refuses a table for a harness it doesn't support, and any other key.

### Usage reads

Barn reads each account's usage from its harness, then reuses the read for a while:

- The dashboard, `barn accounts` and `barn watch` share each account's read. They reuse it for `usage_every`, even when it gave nothing. `barn watch` picks up a newer read at its next check.
- Near a limit, a read is reused for only 2 minutes. A window is near its limit when it would reach it within 30 minutes at its pace.
- The pace is the faster of two: the rise since the previous read, and the average since the window started. A window with no earlier read and no length or reset time has no pace, so it counts as near from 90% used.
- An account found not installed or not signed in is checked again each time.

## Args

A session's arguments come from three places, in this order:

1. Your config's `args` for the harness the session launches on.
2. For a task's own sessions, from `start`, `switch` and `reopen`: each recipe's `args` for that harness. Recipes come in the order they apply: the ones you list, then the ones you pick, each after the recipes it includes.
3. The command's `-- <args>` for a task's session, or the handler's `args` for a prompt handler's session.

Write each argument as its own string:

```toml
[harness.claude-code]
args = ["--model", "opus", "--add-dir", "$HOME/notes"]
```

Barn fills in each `$NAME` and `${NAME}`, as [Values](values.md) says, and passes each string as one argument. There's no shell, so `~`, quotes, `*` and `$(…)` stay as written. Arguments after `--` on the command line pass as your shell gave them.

Barn sets some flags itself, so `args` can't. [Supported harnesses](../harnesses.md) lists them for each harness. Barn refuses one in your config or a recipe, alone or as `--flag=value`. After `--` on the command line, it's a bad argument (exit 2). Nothing after an argument `--` is checked.

A prompt handler's `args` are checked for its `account`'s harness, or `default_account`'s. They're checked again when it runs, for the harness it runs on, and a flag Barn sets fails the handler then. With `session = "task"` or `"fork"`, that's the only check.
