<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn accounts`

Shows each account's usage and limits.

```text
barn accounts [--refresh]
```

It prints whether each account is installed and signed in, its harness's version, and its usage and limits. The `Note` column says why an account can't run tasks, such as `at limit` or `not signed in`.

| Option      | Description                                     |
| ----------- | ----------------------------------------------- |
| `--refresh` | Read usage now instead of reusing the last read |

## Usage columns

The dashboard's *Accounts* table and `barn accounts` have one column per [usage window](../../customize/limits.md) the accounts report, such as `5-hour`, `Weekly` or `Spend limit`. A cell shows one of these:

- A percent and a time: how much is used, and when the window resets.
- `-`: the account reports usage, but not that window.
- `unknown`: its usage couldn't be read.

A single `Usage` column of `unknown` shows when no account reports a window. Percentages round down, so only a window at its limit reads `100%`. `--json` keeps the exact number.
