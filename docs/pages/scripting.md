# Script Barn with --json

Drive Barn from a script, a scheduled job or another agent.

## Read a command's output

You can get any command's output as JSON. Add `--json`, before or after the command's name:

```sh
barn status --json | jq '.in_progress[].name'
```

It prints one JSON object with `"api_version": 1`. This one prints the name of each task *in progress*, one per line.

## Handle errors

Check the exit code: 0 is success, 1 an error and 2 bad arguments. On an error, the JSON object holds its code and message:

```json
{"api_version": 1, "error": {"code": "E001", "message": "…"}}
```

Match on `code`. [Errors](reference/errors.md) lists them all.

## Create and start a task

You can create a task and start it in one call:

```sh
barn new "triage the flaky test" --start --no-open --json
```

With `--json`, Barn never opens a session, so nothing takes over the terminal. It also never asks you to pick a missing argument: that's a bad argument, exit 2.

## Open a session from your own tool

You can get the command that opens a task's session, to run it yourself:

```sh
barn attach fix-login --json
```

`attach` in the output is that command, as a list of arguments.

## Follow events as they happen

You can follow events as Barn logs them, one JSON object per line, until you stop it:

```sh
barn events --follow --json
```

[The record](reference/events.md#the-record) has each field.
