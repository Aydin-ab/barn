# Run your first task

Run a task from beginning to end once Barn is [installed](install.md).

A task is a folder with a `TASK.md` that says what to do. An agent works on it in the background.

## 1. Initialize

```sh
barn init
```

Barn prints where it put [your config and your tasks folder](reference/files.md):

```text
Wrote /home/you/.config/barn/config.toml.
Tasks folder: /home/you/barn-tasks
```

## 2. Name your accounts

Open your config:

```sh
barn config --edit
```

An [account](concepts/accounts.md) is one sign-in to a [harness](reference/harnesses.md), the program an agent runs in.

`barn init` gave each harness it found a `default` account. Rename them, add your other accounts and pick a default:

```toml
default_account = "claude-code:work"

[accounts.claude-code]          # name = its config folder
work = "~/.claude"
personal = "~/.claude-personal"
```

Other harnesses use their own [name and folder](reference/harnesses.md).

Save the file and run `barn config` to print the accounts you listed.

## 3. Validate the setup

!!! note

    Claude Code starts only in a trusted folder, so [trust your tasks folder](install.md#trust-your-tasks-folder-in-claude-code) on each Claude Code account first.

Validate the setup:

```sh
barn doctor
```

```text
ok   config: /home/you/.config/barn/config.toml
ok   config not writable by others: /home/you/.config/barn/config.toml is mode 0600
ok   tasks_dir: /home/you/barn-tasks
fail account claude-code:personal: not signed in
ok   tasks valid: 0 tasks, 0 warnings
```

Fix each `fail`, then run `barn doctor` again until every line says `ok`.

## 4. Create a task

```sh
barn new fix-login "Fix the login redirect loop"
```

```text
Created fix-login.
```

Run `barn edit fix-login` to add detail to its `TASK.md`:

```markdown
# fix-login

Fix the login redirect loop
```

## 5. Start the task

```sh
barn start fix-login
```

```text
Started fix-login on claude-code:work in ~/barn-tasks/fix-login (session 46457969).
```

The agent's session opens in your terminal and keeps running when you detach.

## 6. Monitor the task

```sh
barn
```

The dashboard shows `fix-login` *in progress* with its account and running time. `barn attach` opens its session again:

```sh
barn attach fix-login
```

## 7. Finish the task

```sh
barn finish fix-login
```

```text
Finished fix-login. Session 46457969 stopped.
```

Run `barn` once more to see the task under *Done*.

## Next

- [Add an account](accounts.md): sign in to another account and run tasks on it.
- [Manage tasks](tasks.md): switch accounts, reopen a task, reset it.
- [Customize Barn](customize/index.md): replace Barn's defaults and react when something changes.
- [Write a recipe](recipes.md): bundle your own setup to reuse it across tasks.
- [Design principles](explanation/what-barn-is.md): the ideas behind the commands.
