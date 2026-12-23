# Script Barn with --json

Drive Barn from a script, a scheduled job or another agent.

## Read a command's output

Add `--json` to any command, before or after its name. It prints one JSON object with `"api_version": 1`:

```sh
barn status --json | jq '.in_progress[].name'
```

This prints the name of each task *in progress*, one per line.

## Handle errors

Check the exit code: 0 is success, 1 an error and 2 bad arguments. On an error, the JSON object holds its code and message:

```json
{"api_version": 1, "error": {"code": "E001", "message": "…"}}
```

Match on `code`. [Errors](reference/errors.md) lists them all.

## Create and start a task

```sh
barn new "triage the flaky test" --start --no-open --json
```

With `--json`, `barn start`, `barn switch` and `barn reopen` never open the session, so nothing takes over the terminal. Barn also never asks you to pick a missing argument: that's a bad argument, exit 2.

## Open a session from your own tool

```sh
barn attach fix-login --json
```

`attach` in the output is the command to run, as a list of arguments. Barn doesn't run it.

## Follow events as they happen

```sh
barn events --follow --json
```

With `--follow`, the output is one JSON event per line, until you stop it. [The record](reference/events.md#the-record) has each field.
