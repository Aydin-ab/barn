<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn init`

Writes a starter config.

```text
barn init [--force]
```

Run it once after you install Barn. Each [supported harness](../harnesses.md) on your `PATH` gets a `default` account at its usual folder, such as `claude-code:default` at `~/.claude`. The first one becomes your default account.

It also creates your tasks folder if it's missing. It keeps a config you already have and says so, unless you add `--force`.

| Option    | Description                |
| --------- | -------------------------- |
| `--force` | Replace an existing config |
