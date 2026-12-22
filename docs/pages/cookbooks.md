# Cookbooks

A cookbook is a set of [recipes](recipes.md) someone shares, usually as a git repo. You clone it into [your cookbooks folder](install.md#where-barn-keeps-things), as `<name>/`, and its recipes are named `<name>/<recipe>`, such as `alice/daily`. Your own recipes keep their plain names.

Barn never fetches, updates or installs anything: git fetches and updates, and you install what the cookbook needs.

The community cookbook, [barn-cookbook](https://github.com/Aydin-ab/barn-cookbook), has starter recipes: a git worktree per task, a tmux window per session, a switch at a usage limit and a summary when a task finishes.

```sh
git clone https://github.com/Aydin-ab/barn-cookbook ~/.config/barn/cookbooks/community
```

## The layout

```text
barn-cookbook/            # cloned as <name>/, in your cookbooks folder
  README.md               # what each recipe does and needs, with install steps
  install.sh              # optional: the user reads it, then runs it
  LICENSE                 # if it's public
  daily/                  # recipe.toml with includes = [...]
  worktree/               # recipe.toml, setup.sh, check.sh (a queue-step check)
  work-on-task/           # recipe.toml, prompt.md (the prompt text, kept in a file)
  auto-switch/            # recipe.toml with [inputs]
```

Each subfolder holding a `recipe.toml` is a recipe, one level deep. Barn ignores everything else, so the README, `install.sh` and `LICENSE` are for people to read. A cookbook's folder name is lowercase letters, digits and `-`. `barn doctor` warns about any other folder and skips it.

Cookbook recipe names work everywhere a recipe name does: in `recipes`, `--recipe`, `--no-recipe`, `includes` and `[recipe."<name>"]`.

## Who does what

- **The author** writes the recipes, documents every dependency, and gives defaults only for values right for everyone.
- **You**, the user, read the README, install what's needed in your own places (tools, and anything the harness needs on every account a task may run on), set the inputs, and pick or list the recipes.
- **Barn** finds cookbooks, prefixes their names, applies includes and inputs, shows what a recipe runs, and runs the handlers.

## Try someone's setup

Say a teammate, Alice, shares her setup as a cookbook.

**1. Clone it.**

```sh
git clone <her repo> ~/.config/barn/cookbooks/alice
```

**2. Read its README and install what it lists.** Barn won't do this for you.

**3. See what a recipe would run, before it runs anything.**

```sh
barn recipe show alice/daily
```

```text
Recipe    alice/daily
About     Alice's daily setup
Folder    ~/.config/barn/cookbooks/alice/daily
When      always
Includes  alice/worktree
          alice/auto-switch
```

This prints the recipe's description, folder and `when`, its includes as a tree in the order they apply, each input with its value and where it comes from (`yours`, `default` or `missing`), its `[harness.<h>] args` as written, one line per harness, its prompts, messages, `account` and `switch_to` with `$BARN_RECIPE` and the inputs filled in, and its shell commands as written. It runs nothing. Run it on each included recipe too:

```sh
barn recipe show alice/auto-switch
```

```text
Recipe    alice/auto-switch
About     Move tasks to another account at a limit
Folder    ~/.config/barn/cookbooks/alice/auto-switch
When      always
Inputs    to (missing): the account to move tasks to at a limit
Steps     on_limit = { switch_to = "$BARN_INPUT_TO" }
```

`--json` gives the same as JSON, with the args under `args`, `{}` when there are none.

**4. Try it on one task.**

```sh
barn start fix-login --recipe alice/daily
```

If a recipe needs an input you haven't set, Barn refuses and says how to fix it:

```text
barn: E005 config: alice/auto-switch needs input "to" (the account to move tasks to at a limit): add  to = "…"  under [recipe."alice/auto-switch"] in your config (in ~/.config/barn/config.toml)
```

**5. Keep it.** List it in your config and set its inputs:

```toml
recipes = ["alice/daily"]

[recipe."alice/auto-switch"]
to = "claude-code:personal"
```

To stop using it, take it out of `recipes`. `--no-recipe alice/daily` drops it for one task, with everything it includes. `git pull` in its folder updates it.

## Includes

`includes = ["worktree", "auto-switch"]` in a `recipe.toml` puts a whole setup under one name. A bare name means a recipe in the same place: the same cookbook for a cookbook recipe, your own recipes for yours. `alice/worktree` means that cookbook.

- The included recipes apply first, in order and recursively, then the recipe itself, so it can override them.
- Each recipe applies once, at its first position, however often it's reached.
- An included recipe keeps its own `when`, so `worktree` still skips a task without a repo. Picking a recipe bypasses only its own `when`, and a recipe that doesn't apply brings none of its includes.
- `--no-recipe X` removes `X` wherever it comes from, a default, a pick or an include at any depth, with its own includes.
- A cycle, or a name that doesn't exist, is `E005` naming the chain.

`barn show <task>` gives an included recipe the reason `included by <name>`.

## Inputs

A recipe declares the values it needs under `[inputs]`:

```toml
[inputs]
to = { description = "the account to move tasks to at a limit" }
window = { description = "the tmux window name", default = "barn" }
```

- An input name is lowercase letters, digits and `_`, and every input needs a `description`.
- An input without a `default` is required.
- Users set inputs in their config, one `[recipe."<name>"]` table per recipe, as strings. A value starting with `~/` means their home folder.
- A recipe's shell commands, prompts, messages, `args`, `account` and `switch_to` use them as `$BARN_INPUT_<NAME>`. Using an input it doesn't declare is `E005` when the recipe loads.
- Inputs belong to their recipe: setting one for `alice/daily` doesn't set it for what `alice/daily` includes.

`barn doctor` reports a required input with no value in any listed recipe and its includes, fails a recipe whose table sets an input it doesn't declare, and warns about a table for a recipe that doesn't exist, or a value or default holding a name such as `$BARN_TASK`, which isn't filled in.

## Writing a cookbook

- **Defaults are for everyone.** Give a default only for a value right for everyone. Never put your own account names, paths or profiles in a default: make them required inputs.
- **Document every dependency.** List everything a recipe needs in the README, with install steps: command-line tools, and anything the harness itself needs, such as plugins or MCP servers. There's no `requires` key.
- **Keep install optional.** An `install.sh` is optional. Your users read it, then run it themselves.
- **Fail early.** Check a dependency in the recipe's `queue` step, such as `queue = { shell = '"$BARN_RECIPE/check.sh"' }`, so a task is refused before anything changes, with a clear message on stderr.
- **Ship prompts as files.** Put a prompt in a file such as `prompt.md`, with `prompt = { file = "$BARN_RECIPE/prompt.md" }`, rather than relying on something only your own setup has.
- **Use `BARN_RECIPE`.** Refer to your scripts as `"$BARN_RECIPE/setup.sh"`, never by an absolute path.
- **Check before you share.** Run `barn recipe show` on each recipe, and `barn doctor`, with a scratch config that sets only the inputs.

A complete small recipe, for reference:

```toml
# auto-switch/recipe.toml
description = "Move tasks to another account at a limit"

[inputs]
to = { description = "the account to move tasks to at a limit" }

[steps]
on_limit = { switch_to = "$BARN_INPUT_TO" }
```
