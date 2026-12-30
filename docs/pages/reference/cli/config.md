<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn config`

Prints your config.

```text
barn config [--path] [--edit]
```

It fills in Barn's defaults and prints TOML you could paste back. Comments after it list every recipe with its description and `match`, then every view.

| Option   | Description                  |
| -------- | ---------------------------- |
| `--path` | Print the config file's path |
| `--edit` | Open the config in `$EDITOR` |
