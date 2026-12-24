# How Barn works

Barn keeps track of agent tasks and starts their sessions. It leaves the agent's work to the harness, and your way of working to your own files.

## Tasks are folders

A task is a folder with a `TASK.md`, and Barn keeps its status next to it, in `.barn.json`. The folder stays where it is for the task's whole life, so the harness's sessions and any path that names the folder keep working. You and your agents can read and edit a task with any tool, and there's no database to keep in step.

Only a `barn` command changes a task's status. A session that ends or crashes leaves its task *in progress*, because Barn can't tell a finished job from an interrupted one. The cost is that you say when a task is done. After a reboot or a crash, `barn restore` resumes the sessions that stopped.

## Barn starts sessions, and the harness runs them

A session is the harness's own background session, started with the harness's own command. Barn records its id, and later asks the harness to open, stop or resume it.

This keeps Barn small, and a session works as it would without Barn. It also means Barn can do only what each harness allows. A handler that needs to copy a session fails on a harness that can't. [Supported harnesses](reference/harnesses.md) lists what each one allows.

Barn runs each harness command with the account's own config folder. That's how two accounts of one harness stay signed in side by side.

## Why a switch starts a fresh session

A session lives in one account's config folder, and another account can't open it. So `barn switch` starts a new session on the other account and hands the task over.

The handoff is a prompt that points to `TASK.md` and says to continue where the last session stopped. The new session sees the task folder and the working folder, but none of the old conversation. Notes in the task folder are what carries over, which is a good reason to have agents write them.

`barn reopen` stays on the same account, so it can resume the last session with its history.

## Steps, handlers, recipes and cookbooks

People disagree on how to name a task, where a session should start or what to do at a limit. Barn makes each such decision a step, with a plain default, and lets you replace it.

A handler is what replaces a step: a shell command or a prompt. The same handlers can also act on events, after something has happened.

A recipe is a folder of handlers with a name, so you can turn a way of working on and off per task. A cookbook is a git repo of recipes. Barn finds cookbooks and runs what you picked, but git fetches them and you install what they need. Nothing from someone else runs before you choose it.

### Steps that answer and steps that act

`intake`, `choose`, `setup`, `prompt`, `handoff` and `on_limit` answer a question, such as which folder to start in. There can be only one answer, so each takes one handler.

`launch`, `open` and `finish` act. Several actions can follow each other, so each takes a list.

A prompt starts a background session and returns no answer or exit status. That's why the steps that need one refuse a prompt: `choose`, `setup`, `prompt`, `handoff`, `launch` and `finish`. To wrap up a task with a prompt, use the `task.finished` event.

### Which recipes a task gets

The `recipes` list in your config holds the defaults. A default with a `when` applies only to tasks whose `TASK.md` matches it, and one without applies to every task. `barn new` has no `TASK.md` to match yet, so a default with a `when` doesn't apply to `intake`.

`--recipe` picks a recipe for one task, whatever its `when` says, and `--no-recipe` drops one. A choice made on `barn new` or `barn start` describes the task, so Barn remembers it until the task is done. On `switch`, `reopen`, `finish` and `reset`, it holds for that command only. A `--no-recipe` on a later command drops an earlier pick.

`barn show <task>` gives each recipe's reason: `default`, `when: repo`, `picked`, `dropped` or `included by <name>`.

### How layers combine

The config comes first, then each default that applies, in order, then each pick. The later a layer comes, the more specific it is to the task, so it wins.

- For a step that answers, the last layer that sets it wins. An empty answer falls back to the layer before it, down to Barn's default. A recipe can then handle the cases it knows and leave the others.
- For a step that acts, every layer's handlers run, in order.
- Event handlers all run.

`false` on a step means Barn's own default. For a step that answers, it ignores every layer before it. For `open`, it drops the earlier handlers, so the session opens in this terminal.

### How includes apply

A recipe can include others, which puts a whole setup under one name. The included recipes apply first, recursively, then the recipe itself, so it can override them. Each applies once, at its first position, however often it's reached.

An included recipe keeps its own `when`, so a worktree recipe still skips a task without a repo. Picking a recipe bypasses only its own `when`, and a recipe that doesn't apply brings none of its includes.

`--no-recipe X` removes `X` and its own includes, wherever it comes from: a default, a pick or an include at any depth. A cycle, or a name that doesn't exist, is an error that names the chain.

Inputs belong to the recipe that declares them. Setting one for `alice/daily` doesn't set it for what `alice/daily` includes.

## How usage is read

Each harness reports usage in its own way, as [Supported harnesses](reference/harnesses.md) lists. Claude Code gives its limits only as part of a model reply, so Barn makes the smallest one it can, asking Haiku to reply "ok". Each of those reads costs a little of the account's own usage.

Because a read can cost something, the dashboard, `barn accounts` and `barn watch` share one per account and reuse it for 15 minutes (`usage_every`). You can't set less than 5 minutes, so reads never come more often than that, except near a limit.

A fixed 15 minutes would miss a limit that's close. When a window would reach its limit within 30 minutes at its pace, a read is reused for only 2 minutes. The pace is the faster of two: its rise since the last read, which catches a sudden burst, and its average since the window started, which catches a steady climb.

## The background watcher

`barn watch` checks usage and sessions while you're away, so a limit or a stopped session doesn't go unseen. It costs reads, so Barn runs it only while it can matter.

When a command leaves a task *in progress* and a task *in progress* has an `on_limit`, or a handler for `harness.limit`, `harness.reset` or `task.stopped`, Barn starts a watcher if none runs. It stops once no task *in progress* has one, even if other tasks are. A watcher you start yourself runs until you stop it.

Only one runs at a time, so a limit is never handled twice at once. Every 60 seconds it checks whether a read is due, and it picks up a read that the dashboard just made.

A watcher keeps the config it started with. A change waits for the next one.

## What happens at a limit

The watcher logs one `harness.limit` event for the account. Then each task *in progress* on it runs its own `on_limit`, from your config or any recipe it gets. A task with none stays where it is.

Running it per task lets tasks on one account go different ways: urgent ones to a paid account, the others left to wait for the reset. A recipe picked for one task sets that task's `on_limit` and no other's.

Something to do once per limit, such as a notification, belongs in an `[events]` handler on `harness.limit` instead.
