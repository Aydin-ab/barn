# Accounts and harnesses

A harness is the program an agent runs in: [Claude Code, Codex or Grok Build](../reference/harnesses.md). An account is one sign-in to a harness, named `<harness>:<name>`, such as `claude-code:work`.

Several accounts keep tasks running when one hits its [usage limit](usage-and-limits.md). They also keep work and personal tasks apart.

## Where an account lives

Each account has its own config folder, which holds its sign-in and its sessions. Barn sets the harness's sign-in variable, such as `CLAUDE_CONFIG_DIR`, to that folder for each session. So two accounts on one harness stay signed in side by side.

Your [config](../reference/config/index.md#accountsharness) lists your accounts, in one table per harness:

```toml
[accounts.claude-code]
work = "~/.claude"
personal = "~/.claude-personal"
```

An account whose folder is empty shows as signed out. `barn init` adds a `default` account for each harness it finds, and the `default_account` [setting](../reference/config/index.md#top-level-keys) names the account `barn start` uses.

## Harness arguments

Barn adds a session's arguments in this order:

1. Your config's `args` for the [harness](../reference/config/index.md#harnessharness)
2. Each recipe's `args`, in the order the recipes apply. Only a task's own session gets them
3. The command's `-- <args>`, or a message's own `args` for its session

Some flags belong to Barn, such as Claude Code's `--resume`, so `args` can't [set them](../reference/harnesses.md#commands).

[Set arguments](../arguments.md) for every session, in a recipe or for one launch.

## Next

- [Steps](steps.md): the decisions inside each command, and how to replace them.
