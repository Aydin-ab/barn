<!-- Generated from Barn's CLI parser by make docs. Edit internal/cli, not this page. -->

# `barn recipe list`

Lists every recipe with its description.

```text
barn recipe list [<cookbook>]
```

It prints each recipe in your [recipes folder](../files.md#recipes-folder), then each cookbook's, with its description. A cookbook's name narrows it to that cookbook's recipes. Your [default recipes](../../concepts/recipes.md#default-recipes) say `(default)`, and a recipe that can't load says why.
