<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn cookbook remove`

Deletes a cookbook.

```text
barn cookbook remove <name> [-f]
```

It refuses while one of the cookbook's recipes is in use or `default_view` names one of its views. `-f` removes it anyway. A recipe is in use when your config lists it, another recipe includes it, or a task *to do* or *in progress* picked it with `--recipe`.

It deletes the cookbook's folder with any edits you made in it. Barn deletes only the link for a cookbook you linked in.

| Option          | Description                                |
| --------------- | ------------------------------------------ |
| `-f`, `--force` | Delete it even when its recipes are in use |
