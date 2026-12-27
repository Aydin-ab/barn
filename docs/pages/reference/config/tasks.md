# Tasks

A task's `TASK.md` describes the work for its agent, and your [recipes](recipes.md) can match its keys.

A task is a folder with a `TASK.md`, which is a Markdown file with an optional YAML header. `barn new` writes it and you can edit it any time:

```markdown
---
repo: ~/code/web       # added by you
---
# fix-login

Fix the login redirect
```

## Keys

| Key        | Holds                |
| ---------- | -------------------- |
| `work_dir` | Where sessions start |

Every other key is yours to choose. Barn keeps keys such as `repo` above, and a recipe can [match](../../recipes.md#choose-which-tasks-get-it) them.
