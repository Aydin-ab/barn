<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn cookbook update`

Updates cookbooks.

```text
barn cookbook update [<name>...]
```

It pulls every cookbook, or only the ones you name. It prints one line for each:

- `updated`, with the recipes and views that changed.
- `up to date` when there was nothing new.
- `skipped` for a cookbook you [linked in](../../cookbooks.md#write-a-cookbook), or that isn't a git repo.
- git's reason when git can't update it. The others still update.
