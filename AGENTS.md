# Barn

Barn organizes, launches and watches agent tasks on any harness, account or org. Go module `github.com/Aydin-ab/barn`.

## Setup and commands

- **Toolchain** — Go 1.27 or newer; the `toolchain go1.27.5` line in `go.mod` makes the go command fetch 1.27.5 itself.
- **Dependencies** — the standard library, `go.yaml.in/yaml/v3` and `github.com/BurntSushi/toml`, nothing else; `github.com/santhosh-tekuri/jsonschema/v6` in tests only.
- **Check** — `make check`: `gofmt -l cmd internal test` empty, `go vet ./...` with and without `-tags e2e`, `go test ./...`. It must pass before any push.
- **Build** — `make build` builds `bin/barn`; `make install` builds `~/.local/bin/barn`.
- **Try** — `scripts/try.sh --check` walks the main commands on the fake harness.

## The reference

- **Source of truth** — `docs/reference/` (commands, config, events, errors) and the other pages in `docs/` say what Barn does. Read the page for the part you change, and update it in the same pull request.
- **Settled names** — keep the names and signatures in `internal/`; add unexported helpers freely.
- **No invented public names** — a command, flag, config key, event kind, error code, package, exported type or JSON key that `docs/reference/` lacks goes under Questions in the pull request; meanwhile use the closest settled name or an unexported helper.
- **Gaps** — a gap or a contradiction in the docs also goes under Questions; the maintainer settles it at review.

## Code rules

- **Barn stays general** — a user's personal workflow belongs in their recipes, never in Barn's code.
- **Layout** — `cmd/barn/main.go` runs `os.Exit(cli.Main(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))`; every package lives under `internal/`.
- **Adapters** — an adapter is a package under `internal/harness/` (`fake`, `claudecode`, `codex`, `grok`), listed in `internal/harness/registry`, and passes the contract tests. An unknown name is E006.
- **CLI parsing** — the standard library only; options may come before or after positionals, and `--json` before or after the command.
- **Errors** — a function that can fail returns an `error` last, holding a `*errs.Error` built with `errs.New(code, args...)`, which fills the catalog's `{fields}` in order. Use only the catalog's codes.
- **Output** — every command answers through the commands package's reply; human text is short, and `--json` prints one object with `api_version`. Anything a user or script sees (text, JSON keys and order, null versus missing, codes, messages, exit codes, file formats, event kinds, `BARN_*` variables, harness calls) changes only when the spec does.
- **Time** — only through `clock.Now()`; tests fix it with `clock.Set(…)` (`testutil.FixedNow`).
- **Subprocesses** — only through a `run.Runner`: `SubprocessRunner` in Barn, `ScriptedRunner` in tests.
- **JSON** — ordered objects are `*model.Dict`, written with `model.Dumps`/`model.DumpsIndent` and read with `model.Loads`; an optional string is `""` and an optional time the zero time.
- **Files** — TASK.md, the sidecar and the config are written atomically (`frontmatter.WriteAtomic`); moving a task is one `os.Rename`; only `barn rm` deletes a task folder.
- **Names** — exported names are CamelCase; a name no other package uses stays unexported.
- **Comments** — none that restate the code.
- **Public edition** — code, comments, tests, fixtures, `docs/` and the CHANGELOG cite no project-doc numbers (decisions, change requests, defects, tests) or doc pages, and name no person, employer, account or home path; describe the behavior instead.

## Tests

- **Where** — next to the code as `foo_test.go`, fixtures in `testdata/`; end-to-end tests in `test/e2e`, which builds the binary with `-tags e2e`, runs it on the fake harness in a scratch home, and runs `scripts/try.sh --check`.
- **Order** — tests first; every fix gets a test that fails without it.
- **Isolation** — every package's `TestMain` calls `testutil.Main`, which points HOME and the XDG folders at a scratch folder and fails if the real Barn folders change; use `testutil.Isolated(t)` and `t.TempDir()` for every file.
- **No real harness** — never run Claude Code, Codex or Grok Build. Adapters are tested with `ScriptedRunner` and recorded output; never set `BARN_CONTRACT_REAL`.

## Pull requests

- **Branch** — work only on the branch you were given, never on `main`.
- **Commits** — conventional commits with a sign-off: `git commit -s -m "feat(store): move tasks between status folders"`.
- **Opening** — push the branch to `origin` and open a pull request against `main` with `gh pr create`; the title is the commit subject, and the body follows this shape:

```
Items: <the issue, or what it changes>
Builds from: <docs/reference pages>

## What changed
## Tests
<test files and what they cover>
## make check
<pass, with its last lines>
## Shortcuts
<each shortcut and why, or none>
## Questions
<each, or none>
```

## Never

- **Shared history** — push to `main`, push tags, force-push in any form (`--force`, `--force-with-lease`, a `+refspec`), merge, close, or edit others' pull requests.
- **Outside the work** — touch any other repository, or anything outside your worktree and `$TMPDIR`.
- **Settings** — change a harness's settings, the laptop's settings, or git's global config.
- **Real data** — read or write `~/Tasks`, `~/.claude` or any other real harness config.
- **Secrets** — put a secret, a token, personal data or a transcript in code, tests, fixtures, logs or commits.
- **Outbound** — send anything to any service but this repository on GitHub, or send desktop notifications.

## Final report

When a brief asks for one, end with:

```
Items: <items, branch>
Pull request: <url, or none>
make check: <pass, or fail and why>
Done: <one line per change>
Shortcuts: <each and why, or none>
Questions: <each, or none>
```
