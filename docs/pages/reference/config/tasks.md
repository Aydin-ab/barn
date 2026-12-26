# Tasks

A task's `TASK.md` describes the work for its agent, and your [recipes](recipes.md) can match its keys.

A task is a folder with a `TASK.md`, which is a Markdown file with a YAML header. `barn new` writes it and you can edit it any time:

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

Every other key is yours to choose. Barn keeps keys such as `repo` above, and a recipe can [match](../../recipes.md#choose-which-tasks-get-it) them.
