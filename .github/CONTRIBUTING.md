# Contributing to Barn

Thanks for helping! Small fixes can go straight to a pull request. For anything bigger, open an issue first so we can agree on the approach.

## Build and test

You need the Go version in [`go.mod`](../go.mod), plus `python3` for `scripts/try.sh`.

```sh
make build               # builds bin/barn
make install             # builds ~/.local/bin/barn
make check               # format check, vet and tests
scripts/try.sh --check   # builds barn, then runs and checks the main commands on the fake harness
```

Run `make check` and `try.sh --check` before you push (CI runs them on Linux and macOS). Without `--check`, `try.sh` sets up a throwaway Barn to play with, separate from your real tasks and config.

- Bug fixes should come with a regression test.
- Tests must never run a real harness (Claude Code, Codex, Grok Build). Use recorded output instead.
- End-to-end tests live in `test/e2e`.
- Please avoid new dependencies. If you really need one, explain why in the PR.

## Docs

The docs site is built from `docs/` with [Zensical](https://zensical.org). Preview it at <http://localhost:8000> with:

```sh
uvx zensical serve -f docs/mkdocs.yml
```

To re-record the README's GIF, run `make demo` (needs [VHS](https://github.com/charmbracelet/vhs)).

## Commits and pull requests

- We follow [Conventional Commits](https://www.conventionalcommits.org/).
- Sign off your commits (`git commit -s`) as per the [DCO](https://developercertificate.org/).
- Add a line under Unreleased in `CHANGELOG.md` for anything users will notice.
- New packages go under `internal/`.

## Barn stays general

Barn organizes, launches and watches agent tasks, but it doesn't encode anyone's way of working. Personal workflows, like how you name tasks, what runs when a session starts or where notes go, belong in recipes, not in Barn's code. If a recipe can't express yours, open an issue to discuss the missing primitive instead of sending a PR that hard-codes it.

## Coding agents

Agents working in this repo should read [AGENTS.md](../AGENTS.md).
