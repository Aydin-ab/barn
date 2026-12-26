# Pass arguments to a harness

Pass arguments when a session needs a harness option that Barn doesn't set, such as a model. An argument is one item on the harness's command line, such as `--model`.

Barn adds them in a [fixed order](reference/config/accounts.md#harness-arguments). They can't include a flag that Barn [sets itself](reference/harnesses.md#what-barn-runs), such as Claude Code's `--resume`.

## Set them for every session

Give a harness `args` in your config:

```toml
[harness.claude-code]
args = ["--model", "opus"]
```

## Add them in a recipe

A recipe's `args` reach the task's sessions while the recipe is in effect:

```toml
[harness.claude-code]
args = ["--add-dir", "$BARN_RECIPE/notes"]
```

## Pass them for one launch

Put them after `--`:

```sh
barn start fix-login -- --model haiku
```

## Give a prompt handler its own

The `args` of a [prompt handler](reference/config/handlers.md#prompt-handlers) are for its session only:

```toml
[events]
"task.finished" = { prompt = "Write a short summary of $BARN_TASK in $BARN_TASK_PATH/SUMMARY.md", args = ["--model", "haiku"] }
```
