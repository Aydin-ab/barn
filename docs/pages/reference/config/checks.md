# What Barn checks


## When it loads

A mistake that is certain to break is `E005`, with what to write, before the command changes anything. A recipe is checked when a command uses it, with its inputs filled in. These are `E005`, besides wrong types, unknown keys and bad handlers:

- an account that isn't under `[accounts]`, in `default_account`, a prompt handler's `account` or `switch_to`. In a recipe, it's an error only when the recipe is in effect for the command, so one whose `when` doesn't match blocks nothing.
- a flag in `args` that Barn sets itself (see [Args](accounts.md#args)).
- a key under `[recipe."<name>"]` that the recipe doesn't declare.
- a `task.` or `barn.` event kind that Barn doesn't raise.

A wrong type for a key, an unknown step or harness, or an unknown top-level key gives `E005` with the key and the config's path, so a typo such as `taks_dir` shows. A name close to a known one gets a suggestion: `unknown step "opne" (did you mean "open"?)`. [Errors](../errors.md#config-and-recipe-problems-e005) has every message.

## In `barn doctor`

Every mistake above is a failure. So are:

- a config file that group or others can write.
- a handler whose script exists but isn't executable.
- an account that isn't under `[accounts]` in a listed recipe or one it includes, whatever its `when`.
- a required input with no value in a listed recipe or one it includes.

A likely mistake is a warning, for the config and every installed recipe unless it says otherwise:

- two accounts that share one sign-in folder, since they're one login.
- `on_limit`, or a handler on `harness.limit`, when no account's harness reads usage, in the config or a listed recipe and its includes.
- a flag such as `--api-key`, `--token` or `--password` with a value, or a value such as `sk-…`, in `args`. A value that looks like a path, with a `/` in it or a `~` or `.` at its start, isn't taken for a token.
- a recipe's `when` key that no `TASK.md` has and that is a typo away from one Barn reads, such as `repoo`.
- a message's `skill` that some Claude Code accounts have and others don't, for each account without it. Barn looks in the account's folder, for `skills/<folder>/SKILL.md` with that folder or `name`, and `commands/<name>.md`. When no account has it, doctor says nothing, since it may come with Claude Code, a plugin or the project.
- an account that isn't under `[accounts]`, in an installed recipe that isn't listed.
- a `[recipe."<name>"]` table for a recipe that isn't installed.
- `usage_every` under 1 minute, unless `usage = "off"`, or `[watch] every` under 10 seconds.
- a task *in progress* with an `on_limit`, from the config or its recipes, and no `barn watch` running.
- an event kind outside `task.` and `barn.` that no harness raises.
- a `config.schema.json` or `recipe.schema.json` next to the config that isn't the one this Barn writes. `barn init` refreshes it.
- a cookbook folder with a bad name, which is skipped.
- an input value or default that holds a `$BARN_` name, which isn't filled in.
- a `$BARN_` name in a shell command that nothing sets.
- a state or cache folder that others can read.
