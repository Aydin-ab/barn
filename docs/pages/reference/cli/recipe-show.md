<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn recipe show`

Shows what a recipe would run.

```text
barn recipe show <name>
```

It runs nothing. The name can be a cookbook's recipe, such as `alice/daily`.

It prints the recipe's description, folder, `match`, includes, inputs, args, steps and events. Each input is marked `yours`, `default` or `missing` to show where its value comes from. Includes show as a tree in the order they apply.
