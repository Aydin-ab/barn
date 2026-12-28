# Steps, handlers and recipes

People disagree on how to name a task, where a session should start and what to do at a usage limit. So Barn makes each of those decisions a step with a plain default, and you can replace any step with a handler of your own: a shell command, or a message Barn sends to a session.

A recipe bundles handlers under one name. You can turn a whole setup on for one task or for every task, and share it in a cookbook.

```mermaid
flowchart LR
    default["Barn's default"] --> config["Your config"] --> defaults["Default recipes"] --> picked["Recipes you pick"]
```

Each layer is more specific to the task than the one before it, so it wins.

A step that answers a question takes the last answer. Choosing the folder to start in is such a step.

A step that acts runs every layer's handlers in turn. Opening the session is such a step.

So a recipe can handle the cases it knows and leave the rest to the layers before it. [How layers combine](../reference/config/recipes.md#how-layers-combine) has the rules.

## Why some steps take one handler

A question has one answer, so a step that answers takes a single handler. Actions can follow one another, so a step that acts takes a list.

## Why recipes include others

A recipe can include other recipes, which puts a whole setup under one name. Its own settings apply last, so they override what it includes.
