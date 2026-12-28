# Views

A view shows your own dashboard in place of Barn's. It's a folder with a `view.toml` and the script it runs.

`barn` shows the view that `default_view` names in [your config](index.md#top-level-keys). [Make your own dashboard](../../views.md) shows how to write one.

## `[view."<name>"]`

Each view's inputs go in their own table in your config:

```toml
[view."alice/standup"]
team = "web"
```

## `view.toml`

This file lives in the view's [folder](../files.md#your-views-folder) with the script the view runs.

| Key           | Default  | Meaning                                                                                                                     |
| ------------- | -------- | --------------------------------------------------------------------------------------------------------------------------- |
| `description` | none     | A short summary of what the view shows                                                                                      |
| `shell`       | required | The command that prints the dashboard. It runs in the view's folder                                                         |
| `interval`    | `"30s"`  | How often `barn status --live` [checks for changes](../cli/status.md#barn-status-barn), as a [duration](index.md#durations) |
| `[inputs]`    | none     | One line per input: `name = { description = "…", default = "…" }`. See [Inputs](#inputs)                                    |

## Inputs

A view takes inputs the way [a recipe](recipes.md#inputs) does. Declare each one under `[inputs]` in its `view.toml`:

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

Each user sets the values in their config under the view's [own table](#viewname):

```toml
[view.mine]
owner = "sam"
```

## Standard input

A view's command reads one JSON object on stdin:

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
| `tasks`        | Every task as `barn list --all --json` [prints it](../cli/tasks.md#barn-list), with `running` added            |
| `running`      | Whether the task's session still runs. It's `null` when the task isn't *in progress* or its harness can't tell |
| `accounts`     | Every account, as `barn accounts --json` [prints it](../cli/status.md#barn-accounts)                           |
| `generated_at` | When Barn read them                                                                                            |

## Environment

| Variable            | Holds                                                                                     |
| ------------------- | ----------------------------------------------------------------------------------------- |
| `BARN_VIEW`         | The view's folder                                                                         |
| `BARN_INPUT_<NAME>` | Each input's value                                                                        |
| `COLUMNS`           | The width to fit, when Barn prints to a terminal                                          |
| `NO_COLOR`          | `1` when Barn's output is [plain](../cli/index.md#output-styling), such as through a pipe |

## Output

Barn prints the command's output unchanged.

Barn falls back to its own dashboard when the command fails or runs longer than 10 seconds. A warning above it says why.
