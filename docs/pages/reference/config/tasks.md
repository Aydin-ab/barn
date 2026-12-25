# Tasks

Use a task's `TASK.md` to describe the work and tell Barn what it needs to know, such as its priority or the tasks it waits on. A task is a folder with a `TASK.md`: Markdown with a YAML header.

`barn new` writes it, and you can edit it any time:

```markdown
---
type: coding              # written by barn new
created: 2026-12-26
priority: high
source: typed by user
due: 2026-12-31           # added by you
depends_on: [fix-api]
repo: ~/code/web
---
# fix-login

Fix the login redirect
```

## Keys

| Key | Holds |
|---|---|
| `type` | Any text, such as `coding` |
| `created` | The day the task was made, `YYYY-MM-DD` |
| `priority` | `low`, `medium` (the default) or `high` |
| `source` | Where the task came from: text or a list |
| `due` | `YYYY-MM-DD` |
| `depends_on` | A list of task names that must be done first |
| `folder` | Where sessions start |
| `repo`, `branch`, `branches`, `worktree` | For recipes to read and match |

`barn new` writes `type`, `created`, `priority` and `source`. You can add any other key, and a recipe can [match](../../recipes.md#choose-which-tasks-get-it) it.
