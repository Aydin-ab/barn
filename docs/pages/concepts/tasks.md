# Tasks

A task is a piece of work for an agent: a folder in your [tasks folder](../reference/files.md#tasks-folder) that holds a `TASK.md`. The folder's name is the task's name, such as `fix-login`.

```markdown
---
repo: ~/code/web       # a key of your own
---
# fix-login

Fix the login redirect
```

`TASK.md` is Markdown with an optional YAML header. `barn new` writes it, with any keys you give it with `--set`, and `barn edit` opens it in your editor.

Barn reads one [key](../reference/configuration.md#taskmd) from the header, `work_dir`. Every other key is yours, and a recipe can [match](recipes.md#matching) it. Barn keeps its own record of the task beside it, in `.barn.json`.

## Status

A task is *to do*, *in progress* or *done*. Commands move it from one status to another:

```mermaid
stateDiagram-v2
    direction LR
    state "to do" as todo
    state "in progress" as doing
    [*] --> todo: barn new
    todo --> doing: barn start
    doing --> doing: barn switch
    doing --> done: barn finish
    done --> doing: barn reopen
    doing --> todo: barn reset
    todo --> [*]: barn remove
    done --> [*]: barn remove
```

Only a command changes a status, so a task stays *in progress* when its [session](sessions.md) ends or crashes.

## Next

- [Sessions](sessions.md): how an agent runs on a task, and when its session stops.
