# What Barn checks

Barn checks your config and recipes each time a command loads them, and `barn doctor` checks more.

## When it loads

Barn refuses a mistake that's certain to break, before the command changes anything, and shows `E005` with what to write. A recipe is checked when a command uses it, with its inputs filled in.

Besides wrong types, unknown keys and bad handlers, Barn refuses:

- an account missing from `[accounts]`, in `default_account`, a prompt handler's `account` or `switch_to`. In a recipe, only when the recipe applies to the command, so one whose `when` doesn't match blocks nothing.
- a flag in `args` that Barn sets itself (see [Args](accounts.md#args)).
- a key under `[recipe."<name>"]` that the recipe doesn't declare.
- a `$BARN_VAR_<KEY>` that the config or recipe doesn't declare under `[vars]`.
- a `task.` or `barn.` event kind that Barn doesn't raise.
- `usage_every` under 5 minutes, unless `usage = "off"`.

The message names the key and the file, so a typo such as `taks_dir` shows. A name close to a known one gets a suggestion, as in `unknown step "opne" (did you mean "open"?)`. [Errors](../errors.md#config-and-recipe-problems-e005) has every message.

## In `barn doctor`

`barn doctor` fails on every mistake above, and on:

- a config file that other users can write.
- a handler whose script exists but isn't executable.
- an account missing from `[accounts]` in a listed recipe or one it includes, whatever its `when`.
- a required input with no value in a listed recipe or one it includes.

It warns about a likely mistake, in your config and every installed recipe unless noted:

- two accounts that share one sign-in folder, since they're one login.
- `on_limit`, or a handler on `harness.limit`, when no account's harness reads usage, in the config or a listed recipe and its includes.
- what looks like a secret in `args`: a flag such as `--api-key`, `--token` or `--password` with a value, or a value such as `sk-…`. A path, with a `/` in it or a `~` or `.` at its start, doesn't count.
- a recipe's `when` key that no `TASK.md` has and that is a typo away from one Barn reads, such as `repoo`.
- a message's `skill` that some Claude Code accounts have and others don't, once for each account without it. Barn looks in the account's `skills/` and `commands/` folders. When no account has it, doctor says nothing, since it may come with Claude Code, a plugin or the project.
- an account missing from `[accounts]`, in an installed recipe that isn't listed.
- a `[recipe."<name>"]` table for a recipe that isn't installed.
- `[watch] every` under 10 seconds.
- a task *in progress* with an `on_limit`, or a handler for `harness.limit`, `harness.reset` or `task.stopped`, from the config or its recipes, and no `barn watch` running.
- an event kind outside `task.` and `barn.` that no harness raises.
- a `config.schema.json` or `recipe.schema.json` next to the config that isn't the one this Barn writes, which `barn init` refreshes.
- a cookbook folder with a bad name, which is skipped.
- a cookbook with no `recipes/` folder, which gives no recipes.
- an input value or default that holds a `$BARN_` name, which isn't filled in.
- a `$BARN_` name in a shell command that nothing sets.
- a state or cache folder that others can read.
