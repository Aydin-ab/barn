# Views

A view is your own dashboard in place of Barn's. It's a folder with a `view.toml` and the script it runs. Its keys are in [Configuration files](../reference/config/index.md#viewtoml).

`barn` shows the view your `default_view` [setting](../reference/config/index.md#top-level-keys) names, and `barn status --view` shows another. [Make your own dashboard](../views.md) to replace Barn's.

## Inputs

A view takes [inputs](recipes.md#inputs) the way a recipe does. It declares each one under `[inputs]` in its `view.toml`:

```toml
description = "One person's tasks"
shell = "./mine.sh"

[inputs]
owner = { description = "whose tasks to show" }
```

The script reads each value as `$BARN_INPUT_<NAME>`, here `$BARN_INPUT_OWNER`:

```sh
#!/bin/sh
jq -r --arg owner "$BARN_INPUT_OWNER" '.tasks[] | select(.frontmatter.owner == $owner) | .name'
```

Each user sets the values in their config, in the view's own table:

```toml
[view.mine]
owner = "sam"
```

## What a view reads

A view's command reads one JSON object on stdin, and its [variables](../reference/variables.md#in-a-view) in its environment:

```json
{
  "api_version": 1,
  "generated_at": "2026-12-26T02:16:53.645636+00:00",
  "tasks": [
    {
      "name": "fix-login",
      "status": "in_progress",
      "path": "/home/you/barn-tasks/fix-login",
      "created_at": "2026-12-26T02:10:12.380221+00:00",
      "account": "claude-code:work",
      "work_dir": "/home/you/barn-tasks/fix-login",
      "started_at": "2026-12-26T02:13:41.995036+00:00",
      "finished_at": null,
      "session_id": "41550cba",
      "frontmatter": {"priority": "high"},
      "running": true
    }
  ],
  "accounts": [
    {
      "id": "claude-code:work",
      "harness": "claude-code",
      "name": "work",
      "config_dir": "/home/you/.claude",
      "installed": true,
      "signed_in": true,
      "version": "2.1.352",
      "detail": "Example Org",
      "usage": {
        "windows": [
          {"name": "5-hour", "used_percent": 88.0, "resets_at": "2026-12-26T04:16:27+00:00", "status": "allowed_warning", "at_limit": false},
          {"name": "weekly", "used_percent": 41.0, "resets_at": "2026-12-29T02:16:27+00:00", "status": "allowed", "at_limit": false}
        ]
      },
      "at_limit": false,
      "read_at": "2026-12-26T02:16:27.589823+00:00"
    }
  ]
}
```

| Key            | Holds                                                                                                          |
| -------------- | -------------------------------------------------------------------------------------------------------------- |
| `tasks`        | Every task as `barn list --all --json` prints it, with `running` added                                         |
| `running`      | Whether the task's session still runs. It's `null` when the task isn't *in progress* or its harness can't tell |
| `accounts`     | Every account, as `barn accounts --json` prints it                                                             |
| `generated_at` | When Barn read them                                                                                            |

## What a view prints

Barn prints the command's output unchanged.

Barn falls back to its own dashboard when the command fails or runs longer than 10 seconds. A warning above it says why.

## Next

- [Usage and limits](usage-and-limits.md): how Barn reads each account's usage, and what happens at a limit.
