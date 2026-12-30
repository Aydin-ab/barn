# Accounts and harnesses

A harness is the program an agent runs in: [Claude Code, Codex or Grok Build](../reference/harnesses.md). An account is one sign-in to a harness, named `<harness>:<name>`, such as `claude-code:work`.

[Several accounts](../accounts.md) keep tasks running when one hits its [usage limit](usage-and-limits.md). They also keep work and personal tasks apart.

## Config folders

Each account has its own config folder, which holds its sign-in and its sessions. Barn points each session at that folder through the harness's sign-in variable, such as `CLAUDE_CONFIG_DIR`. Two accounts on one harness then stay signed in side by side.

Barn takes each session's folder from your config, never from the task's `.barn.json`. Removing an account, or changing its folder, puts its running sessions out of reach: Barn warns instead of stopping them, and won't start another session beside one. Stop them before the change, or put the folder back in your config to reach them again.

Your [config](../reference/configuration.md#accountsharness) lists your accounts, in one table per harness:

```toml
[accounts.claude-code]
work = "~/.claude"
personal = "~/.claude-personal"
```

An account whose folder is empty shows as signed out. `barn init` adds a `default` account for each harness it finds, and the `default_account` [setting](../reference/configuration.md#top-level-keys) names the account `barn start` uses.

## Harness arguments

Barn adds a session's arguments in this order:

1. Your config's `args` for the [harness](../reference/configuration.md#harnessharness)
2. Each recipe's `args`, in the order the recipes apply. Only a task's own session gets them
3. The command's `-- <args>`, or a message's own `args` for its session

`args` can't [set the flags](../reference/harnesses.md#commands) that belong to Barn, such as Claude Code's `--resume`.

[Set arguments](../arguments.md) for every session, in a recipe or for one launch.

## Next

- [Tasks](tasks.md): what a task is, and the statuses it moves through.
