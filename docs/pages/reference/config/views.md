# Views

Use a view to show your own dashboard in place of Barn's board. A view is a folder with a `view.toml` and the script it runs.

`barn` shows the view that `default_view` names in [your config](index.md#top-level-keys). To write one, see [Make your own dashboard](../../views.md).

## `[view."<name>"]`

Set a view's inputs in your config, in one table per view:

```toml
[view."alice/standup"]
team = "web"
```

## `view.toml`

It lives in the view's [folder](../files.md#your-views-folder), with the script it runs.

| Key | Default | Meaning |
|---|---|---|
| `description` | none | A short summary of what the view shows |
| `shell` | required | The command that prints the dashboard. It runs in the view's folder |
| `interval` | `"30s"` | How often `barn status --live` [checks for changes](../cli/status.md#barn-status-barn), as a [duration](index.md#durations) |
| `[inputs]` | none | One line per input: `name = { description = "…", default = "…" }`, as in [a recipe](recipes.md#inputs) |

## What a view reads

Its command reads one JSON object on stdin:

```json
{
  "api_version": 1,
  "generated_at": "2026-12-26T02:16:53.645636+00:00",
  "tasks": [
    {
      "name": "fix-login",
      "status": "in_progress",
      "path": "/home/you/barn-tasks/fix-login",
      "created": "2026-12-26",
      "account": "claude-code:work",
      "work_dir": "/home/you/barn-tasks/fix-login",
      "started_at": "2026-12-26T02:13:41.995036+00:00",
      "finished_at": null,
      "session_id": "41550cba",
      "frontmatter": {"priority": "high", "created": "2026-12-26"},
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

| Key | Holds |
|---|---|
| `tasks` | Every task as `barn list --all --json` [prints it](../cli/tasks.md#barn-list-barn-ls), with `running` added |
| `running` | Whether the task's session still runs. `null` when the task isn't *in progress* or its harness can't tell |
| `accounts` | Every account, as `barn accounts --json` [prints it](../cli/status.md#barn-accounts) |
| `generated_at` | When Barn read them |

## What a view gets

| Variable | Holds |
|---|---|
| `BARN_VIEW` | The view's folder |
| `BARN_INPUT_<NAME>` | Each input's value |
| `COLUMNS` | The width to fit, when Barn prints to a terminal |
| `NO_COLOR` | `1` when Barn's output is [plain](../cli/index.md#output-styling), such as through a pipe |

## What Barn shows

Barn prints what the command prints, as it is.

When the command fails or runs longer than 10 seconds, Barn shows its own board instead. A warning above it says why.
