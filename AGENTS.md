# Barn

- **Process** — checks, commits, the changelog and pull requests follow `.github/CONTRIBUTING.md`, and a pull request body fills in `.github/PULL_REQUEST_TEMPLATE.md`. A docs change also passes `uvx zensical build --strict -f docs/mkdocs.yml`.
- **The reference is the contract** — `docs/pages/reference/` defines everything a user or script sees: commands, flags, config keys, output text, JSON keys and their order, error and exit codes, event kinds, `BARN_*` variables and file formats. Change the page in the same pull request as the behavior. A public name it lacks, or a gap or contradiction in it, goes under Questions in the pull request.
- **Real data** — never run `barn` against the real `~/Tasks`, `~/.config/barn`, `~/.local/state/barn` or `~/.cache/barn`, or a harness's own config. `scripts/try.sh` builds a scratch Barn to try things on.
- **Real harnesses** — never run Claude Code, Codex or Grok Build, in tests or otherwise, and never set `BARN_CONTRACT_REAL`. Adapters live in `internal/harness/`, listed in its `registry`, and are tested with `run.ScriptedRunner` and recorded output, each passing the shared cases in `internal/harness/contract`.
- **Barn stays general** — a user's workflow belongs in their recipes, not in Barn's code.
- **Errors** — return `errs.New(code, args…)` with a code from the catalog in `internal/errs`. The args fill the message's `{fields}` in order, and a new code is a new public name.
- **Time and subprocesses** — read the time only through `clock.Now()` (tests fix it with `clock.Set`), and start processes only through a `run.Runner`.
- **JSON** — ordered objects are `*model.Dict`, written with `model.Dumps` and read with `model.Loads`. An absent string is `""` and an absent time the zero time.
- **Files** — write `TASK.md`, the sidecar and the config with `frontmatter.WriteAtomic`. A task's folder never moves: its status changes in the sidecar under the folder's lock, and only `barn rm` deletes a task folder.
- **Test isolation** — a test that touches Barn's folders calls `testutil.Isolated(t)`, which gives it a scratch home and a fixed clock, so it can't run in parallel. Other files go in `t.TempDir()`.
