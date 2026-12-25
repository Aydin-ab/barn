# Script Barn with --json

Script Barn when a program, a scheduled job or another agent should drive it instead of you. `--json` makes any command print JSON instead of text.

Your script reads that output and the exit code, and can follow events as they happen.

## Read a command's output

Read it with a JSON tool, such as `jq`:

```sh
barn status --json | jq '.in_progress[].name'
```

It prints one JSON object with `"api_version": 1`. This one prints the name of each task *in progress*, one per line.

## Handle errors

Check the exit code: 0 is success, 1 an error and 2 bad arguments. On an error, the JSON object holds its code and message:

```json
{"api_version": 1, "error": {"code": "E001", "message": "…"}}
```

Match on `code`. See [Errors](reference/errors.md) for every code.

## Create and start a task

Create a task and start it in one call:

```sh
barn new "triage the flaky test" --start --no-open --json
```

With `--json`, Barn never opens a session, so nothing takes over the terminal.

It also never asks you to pick a missing argument. That's a bad argument, exit 2.

## Open a session from your own tool

Get the command that opens a task's session, to run it yourself:

```sh
barn attach fix-login --json
```

`attach` in the output is that command, as a list of arguments.

## Follow events as they happen

Follow events as Barn logs them, one JSON object per line, until you stop it:

```sh
barn events --follow --json
```

Each line is an [event record](reference/events.md#the-record).
