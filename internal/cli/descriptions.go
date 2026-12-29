package cli

// descriptions holds what each command does, and each action under "<command> <action>": Markdown that
// barn <command> --help prints as plain text and the CLI reference prints as it is. Links are relative to
// docs/pages/reference/cli. A "### " heading starts a section, which --help prints after the options.
var descriptions = map[string]string{
	"new": "It makes `<name>/` in your [tasks folder](../files.md#tasks-folder), with a `TASK.md` holding the name " +
		"and the text.\n\n" +
		"Give only a sentence and Barn names the task after its first words. It adds `-2` when that name is taken.\n\n" +
		"`--set repo=web` writes a key in the header of its `TASK.md`, which a recipe can [match](../../concepts/recipes.md#matching). " +
		"It's repeatable, and each value is plain text.\n\n" +
		"`--start` also [starts the task](sessions.md#barn-start).",
	"list": "It sorts them by status, then oldest first.",
	"show": "It prints the task's status, account, folder and time since start, the recipes in effect with the reason " +
		"each applies, and its sessions. The task's `TASK.md` comes last.",
	"edit": "It uses `$EDITOR`, or `vi` when it's unset.\n\n" +
		"`--json` prints the command it would run instead of running it.",
	"cd": "Change to it with `cd \"$(barn cd fix-login)\"`, or add [a shell function](../../install.md#change-folder-with-barn-cd) " +
		"so that `barn cd` changes the folder itself.",
	"attach": "It opens the session in the folder it works in, and resumes it if it stopped. " +
		"It works on any started task, even a *done* one.\n\n" +
		"`--json` prints the command it would run and its folder instead of attaching.",
	"remove": "It deletes the task's folder. The task must be *to do* or *done*.",
	"start": "It moves the task from *to do* to *in progress*. It runs the [steps](../../concepts/steps.md#all-steps) " +
		"`choose_account`, `check_launch`, `setup_folder` and `start_message`, starts the session, then runs `open_session`.\n\n" +
		"`--account` skips `choose_account`, and `--work-dir` skips `setup_folder`.",
	"switch": "The task stays *in progress*. Barn runs `check_launch` and `continue_message`, stops the current session " +
		"if the harness can, and starts a new session on the other account in the same folder.\n\n" +
		"`setup_folder` picks a new folder first if that folder is gone.",
	"restart": "The task stays *in progress*. Barn runs `check_launch`, stops the session, then resumes it on the same account " +
		"with the `continue_message` message. The session then picks up a harness update, and new " +
		"[arguments](../../arguments.md) on a harness that [takes them on resume](../harnesses.md).\n\n" +
		"`--fresh` starts a new session instead, which gets the current arguments on every harness. `barn restart` refuses " +
		"`-- <args>` without it on a harness that can't take them on resume.\n\n" +
		"Barn also starts a new session when the harness can't resume the last one. " +
		"`setup_folder` picks a new folder first if the session's folder is gone.",
	"finish": "It moves the task from *in progress* to *done*. It runs `check_finish` first: a [handler](../../concepts/handlers.md) " +
		"that exits non-zero keeps the task *in progress* unless you add `--force`.\n\n" +
		"It then stops the session unless you add `--keep-session`, and prints whether the session " +
		"stopped or still runs. Barn warns you and still finishes the task when the harness can't stop sessions.",
	"reopen": "It moves the task from *done* back to *in progress*. It runs `check_launch`, then resumes the task's last " +
		"session with the `continue_message` message.\n\n" +
		"It starts a new session instead with `--fresh`, or when the harness can't resume the last one. " +
		"`setup_folder` picks a new folder first if the session's folder is gone.\n\n" +
		"A session you kept running at `barn finish` gets the message only on a harness that " +
		"[takes messages mid-run](../harnesses.md). `barn reopen` refuses while that session runs on any other harness: " +
		"try again once its turn ends, or add `--fresh`. It also refuses `-- <args>` without `--fresh` on a harness that " +
		"can't [take them on resume](../harnesses.md).",
	"restore": "Run it after a reboot or a crash. It resumes each task *in progress* whose session stopped, or only the tasks you name.\n\n" +
		"It runs `check_launch` for each one, and `setup_folder` too if the session's folder is gone. " +
		"It then resumes the session with the `continue_message` message, or starts a new one when the harness can't resume it.\n\n" +
		"The sessions stay in the background until you open them with `barn attach`. " +
		"Tasks on harnesses that [can't restore](../harnesses.md) are skipped unless you name them.\n\n" +
		"It prints a line for each task it restores, and `Nothing to restore.` when there's none. " +
		"A failed task prints its error and the others go on, then Barn exits 1.",
	"reset": "It moves the task from *in progress* back to *to do*. It stops the session unless you add `--keep-session`, " +
		"and prints whether it stopped or still runs.",
	"status": "It shows Barn's board, or the [view](../../concepts/views.md) that `--view` or `default_view` names. " +
		"The board has four sections:\n\n" +
		"- *In progress*: each task with its account, folder and running time, longest first. `(stopped)` marks a task whose session stopped.\n" +
		"- *To do*: each task, oldest first.\n" +
		"- *Done*: the last 5 tasks.\n" +
		"- *Accounts*: each account's sign-in state and [usage](#usage-columns). `Limit` shows `at limit` when the account is at one.\n\n" +
		"A table too wide for the terminal is cut with `…` in its Folder column. Piped output and `--json` are never cut.\n\n" +
		"`--json` prints Barn's own board, so it doesn't combine with `--view`, `--live` or `--interval`.",
	"accounts": "It prints whether each account is installed and signed in, its harness's version, and its usage and limits. " +
		"The `Note` column says why an account can't run tasks, such as `at limit` or `not signed in`.\n\n" +
		"### Usage columns\n\n" +
		"The dashboard's *Accounts* table and `barn accounts` have one column per [usage window](../../customize/limits.md) " +
		"the accounts report, such as `5-hour`, `Weekly` or `Spend limit`. A cell shows one of these:\n\n" +
		"- A percent and a time: how much is used, and when the window resets.\n" +
		"- `-`: the account reports usage, but not that window.\n" +
		"- `unknown`: its usage couldn't be read.\n\n" +
		"A single `Usage` column of `unknown` shows when no account reports a window. " +
		"Percentages round down, so only a window at its limit reads `100%`. `--json` keeps the exact number.",
	"events": "It prints [the event log](../../concepts/events.md), newest last. `--json --follow` prints one event per line.\n\n" +
		"[Filter](../../customize/index.md#read-the-event-log) the `--json` output to pick one kind or a time span.",
	"watch": "Barn [starts a watcher on its own](../../concepts/usage-and-limits.md#watcher) when a task needs one, so you rarely run it yourself. " +
		"It runs until you end it. It logs each event it sees and runs that event's handlers:\n\n" +
		"- An account hits a limit: it logs `harness.limit`, then runs `on_limit` for each task *in progress* on that account.\n" +
		"- A limit resets: it logs `harness.reset`.\n" +
		"- A task's session stops: it logs `task.stopped`.\n\n" +
		"Only one watcher runs at a time, even with `--once`. `--json` prints each event on its own line, or one object with `--once`.",
	"init": "Run it once after you install Barn. Each [supported harness](../harnesses.md) on your `PATH` gets a `default` " +
		"account at its usual folder, such as `claude-code:default` at `~/.claude`. The first one becomes your default account.\n\n" +
		"It also creates your tasks folder if it's missing. It keeps a config you already have and says so, unless you add `--force`.",
	"doctor": "It checks these:\n\n" +
		"- Your config, your tasks folder, and whether each account is installed and signed in.\n" +
		"- Your handlers' scripts and commands.\n" +
		"- Each recipe: its folder, `recipe.toml`, scripts and `match`, and each listed recipe's inputs, accounts and includes.\n" +
		"- Each view: its folder, `view.toml`, script and inputs.\n" +
		"- Every `TASK.md`.\n\n" +
		"It prints an `ok` or `fail` line for each check and exits 1 on any `fail`.\n\n" +
		"A `TASK.md` key that looks misspelled gets a warning, such as " +
		"`unknown key workdir (did you mean work_dir?)`. Barn ignores any other key you add.",
	"config": "It fills in Barn's defaults and prints TOML you could paste back. " +
		"Comments after it list every recipe with its description and `match`, then every view.",
	"recipe list": "It prints each recipe in your [recipes folder](../files.md#recipes-folder), then each cookbook's, with its " +
		"description. A cookbook's name narrows it to that cookbook's recipes. Your " +
		"[default recipes](../../concepts/recipes.md#default-recipes) say `(default)`, and a recipe that can't load says why.",
	"recipe new": "It makes the recipe's folder in your [recipes folder](../files.md#recipes-folder), or in `--dir`, with three files:\n\n" +
		"- `recipe.toml`, with a description to replace and a `check_launch` step that runs `check.sh`\n" +
		"- `check.sh`, which checks what the recipe needs before each launch\n" +
		"- `README.md`, with the sections a [shared recipe](../../cookbooks.md#write-the-readmes) has\n\n" +
		"The README names it `<cookbook>/<name>` in a cookbook's `recipes/` folder.",
	"recipe show": "It runs nothing. The name can be a cookbook's recipe, such as `alice/daily`.\n\n" +
		"It prints the recipe's description, folder, `match`, includes, inputs, args, steps and events. " +
		"Each input is marked `yours`, `default` or `missing` to show where its value comes from. " +
		"Includes show as a tree in the order they apply.",
	"cookbook add": "It clones the repo with your `git` into your [cookbooks folder](../files.md#cookbooks-folder). " +
		"The cookbook is named `<name>`, or after the repo. It prints the cookbook's recipes and views, and warns when the cookbook has " +
		"neither a `recipes/` nor a `views/` folder.\n\n" +
		"Nothing in it runs until you turn its recipes and views on.",
	"cookbook update": "It pulls every cookbook, or only the ones you name. It prints one line for each:\n\n" +
		"- `updated`, with the recipes and views that changed.\n" +
		"- `up to date` when there was nothing new.\n" +
		"- `skipped` for a cookbook you [linked in](../../cookbooks.md#write-a-cookbook), or that isn't a git repo.\n" +
		"- git's reason when git can't update it. The others still update.",
	"cookbook remove": "It refuses while one of the cookbook's recipes is in use or `default_view` names one of its views. " +
		"`-f` removes it anyway. A recipe is in use when your config lists it, another recipe includes it, or a task " +
		"*to do* or *in progress* picked it with `--recipe`.\n\n" +
		"It deletes the cookbook's folder with any edits you made in it. Barn deletes only the link for a cookbook you linked in.",
	"cookbook check": "It checks each recipe and view in a cookbook folder, the current one by default, as a new user's Barn " +
		"would load them. It installs nothing.\n\n" +
		"Each must load under a name Barn can use, its includes must resolve, and each handler's program must exist. " +
		"An include can name a recipe in one of your installed cookbooks. Your own recipes, views and inputs don't count, so a " +
		"required input left unset is fine.\n\n" +
		"The cookbook is named `<name>`, or after its folder. It prints a line for each check, as `barn doctor` does, and warns " +
		"about a recipe or view with no `README.md` or description. It exits 1 when a check fails.",
	"completion": "Put the script [where your shell looks](../../install.md#set-up-tab-completion). " +
		"It asks Barn for every completion, so you never need to regenerate it.",
}
