# Pass arguments to a harness

Arguments give a session the harness options that Barn doesn't set, such as `--model`.

Barn adds them in a [fixed order](concepts/accounts.md#harness-arguments). They can't include a flag that Barn [sets itself](reference/harnesses.md#commands), such as Claude Code's `--resume`.

## Set default arguments

Give a harness `args` in your config:

```toml
[harness.claude-code]
args = ["--model", "opus"]
```

## Set arguments in a recipe

A recipe's `args` apply to the sessions of each task that uses it:

```toml
[harness.claude-code]
args = ["--add-dir", "$BARN_RECIPE/notes"]
```

## Pass arguments on the command line

Put the arguments after `--`:

```sh
barn start fix-login -- --model haiku
```

## Change a running task's arguments

Restart the task's session with the new arguments:

```sh
barn restart fix-login -- --model opus
```

Claude Code [can't give a resumed session](reference/harnesses.md) new arguments. Add `--fresh` there to start a new session with them, which doesn't see the old conversation:

```sh
barn restart fix-login --fresh -- --model opus
```

## Set arguments for a new session

A [message](concepts/handlers.md#send-to-a-new-session) that starts a new session can take `args` for that session only:

```toml
[events]
"task.finished" = { text = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", session = "new", args = ["--model", "haiku"] }
```

## Next

- [Customize Barn](customize/index.md): replace Barn's defaults with your own commands and messages.
