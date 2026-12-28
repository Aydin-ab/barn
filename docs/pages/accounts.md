# Add an account

An [account](concepts/accounts.md) is one sign-in to a harness, in a folder of its own. More accounts keep tasks running when one hits its limit, and keep work and personal tasks apart.

## Sign in

Sign in to the harness with its sign-in variable set to a new folder:

=== "Claude Code"

    ```sh
    CLAUDE_CONFIG_DIR=~/.claude-personal claude auth login
    ```

=== "Codex"

    ```sh
    CODEX_HOME=~/.codex-personal codex login
    ```

=== "Grok Build"

    ```sh
    GROK_HOME=~/.grok-personal grok login
    ```

Each account needs a folder of its own.

## Add it to your config

Open your config:

```sh
barn config --edit
```

List the account under its harness's [name](reference/harnesses.md), with its folder as the value:

```toml
[accounts.claude-code]
work = "~/.claude"
personal = "~/.claude-personal"
```

## Set the default account

`barn start` uses the default account unless the command names one with `--account`:

```toml
default_account = "claude-code:work"
```

## Trust your tasks folder

Claude Code starts only in a trusted folder, so [trust your tasks folder](install.md#trust-your-tasks-folder-in-claude-code) on each new Claude Code account.

## Check it

`barn doctor` checks that each account is installed and signed in, and `barn accounts` shows its usage:

```sh
barn doctor
barn accounts
```

## Start a task on it

```sh
barn start fix-login --account claude-code:personal
```

Move a running task to it:

```sh
barn switch fix-login claude-code:personal
```

## Next

- [Manage tasks](tasks.md): create, start, switch and finish tasks.
