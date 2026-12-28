# Why every decision is a step

People disagree on how to name a task, where a session should start and what to do at a usage limit. A tool that picks one answer for everyone fits no one.

So Barn makes each decision a [step](../concepts/steps.md) with a plain default. You replace a step with a [handler](../concepts/handlers.md), and bundle handlers into a [recipe](../concepts/recipes.md) to turn a whole setup on at once.

## Why the most specific layer wins

```mermaid
flowchart LR
    default["Barn's default"] --> config["Your config"] --> defaults["Default recipes"] --> picked["Recipes you pick"]
```

Each layer knows more about the task than the one before it. A recipe you pick for one task knows more than your config, which knows more than Barn.

So a step that answers takes the last layer's answer, such as the folder to start in. A step that acts runs every layer's handlers in turn, such as the ones that open the session.

A recipe can handle the cases it knows and leave the rest to the layers before it.

## Why some steps take one handler

A question has one answer, so a step that answers takes a single handler. Actions can follow one another, so a step that acts takes a list.

## Why recipes include others

A recipe can include other recipes, so a whole setup goes under one name. Its own handlers apply last, so it can override anything it includes.

## Next

- [Why Barn watches usage](usage-and-limits.md): why Barn reads each account's usage and acts at a limit.
