# Script Barn

You can drive Barn from a program, a scheduled job or another agent. Add `--json` to any command to print JSON instead of text.

## Read a command's output

`--json` prints one JSON object. You can list the tasks *in progress* with a JSON tool such as `jq`:

```sh
barn status --json | jq '.in_progress[].name'
```


## Read your own keys

Each task's `frontmatter` holds all the keys in its `TASK.md`, including your own. This prints the tasks you marked `priority: high`:

```sh
barn list --json | jq -r '.tasks[] | select(.frontmatter.priority == "high") | .name'
```

To show such a list as your dashboard, make it a [view](views.md).

## Handle errors

The exit code is 0 on success, 1 on an error and 2 on bad arguments. On an error, the JSON object holds the error's [code](reference/errors.md) and message:

```json
{"api_version": 1, "error": {"code": "E001", "message": "…"}}
```

In a script, check `code`, such as `E001` when no task has that name. The message is written for people, and its wording can change.

## Create and start a task

Create a task and start it in one call:

```sh
barn new "triage the flaky test" --start --json
```

With `--json`, Barn never opens a session or asks you to pick a missing argument. It exits with 2 when an argument is missing.

## Open a session from your own tool

Your tool can get the command that opens a task's session and run it itself:

```sh
barn attach fix-login --json
```

The output's `attach` key holds that command as a list of arguments.

## Follow events as they happen

Add `--follow` to print events as Barn logs them:

```sh
barn events --follow --json
```

Each line is an [event record](reference/events.md#the-record).
