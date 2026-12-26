# Tasks

Use a task's `TASK.md` to describe the work. Its agent reads it, and your [recipes](recipes.md) can match its keys.

A task is a folder with a `TASK.md`: Markdown with a YAML header. `barn new` writes it, and you can edit it any time:

```markdown
---
created: 2026-12-26    # written by barn new
repo: ~/code/web       # added by you
---
# fix-login

Fix the login redirect
```

## Keys

Barn reads two keys:

| Key | Holds |
|---|---|
| `created` | The day the task was made. Tasks *to do* are listed oldest first |
| `work_dir` | Where sessions start |

Every other key is yours, such as `repo` above. Barn keeps it, and a recipe can [match](../../recipes.md#choose-which-tasks-get-it) it.
