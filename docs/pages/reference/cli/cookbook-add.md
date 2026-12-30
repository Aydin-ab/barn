<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn cookbook add`

Installs a cookbook.

```text
barn cookbook add <repo> [<name>]
```

It clones the repo with your `git` into your [cookbooks folder](../files.md#cookbooks-folder). The cookbook is named `<name>`, or after the repo. It prints the cookbook's recipes and views, and warns when the cookbook has neither a `recipes/` nor a `views/` folder.

Nothing in it runs until you turn its recipes and views on.
