<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn cookbook check`

Checks a cookbook before you share it.

```text
barn cookbook check [<folder>] [<name>]
```

It checks each recipe and view in a cookbook folder, the current one by default, as a new user's Barn would load them. It installs nothing.

Each must load under a name Barn can use, its includes must resolve, and each handler's program must exist. An include can name a recipe in one of your installed cookbooks. Your own recipes, views and inputs don't count, so a required input left unset is fine.

The cookbook is named `<name>`, or after its folder. It prints a line for each check, as `barn doctor` does, and warns about a recipe or view with no `README.md` or description. It exits 1 when a check fails.
