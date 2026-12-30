# Contributing to Barn

Thanks for helping!

Small fixes can go straight to a pull request. Open an issue first for anything bigger so we can agree on the approach.

## Build and test

Requires the Go version in [`go.mod`](../go.mod).

```sh
make build     # builds bin/barn
make install   # builds ~/.local/bin/barn
make check     # format check, vet and tests
```

Run `make check` before you push (CI runs it on Linux and macOS). `scripts/try.sh` sets up a throwaway Barn to play with, separate from your real tasks and config.

- Bug fixes should come with a regression test.
- Tests must never run a real harness (Claude Code, Codex, Grok Build). Use recorded output instead.
- Tests that need a harness use `fake`, which runs no agent.

  Only tests and a `barn` built with `-tags fake` have it, never a release.

  Its sessions go in `<cache>/harness/fake`, or in the folder that `[harness.fake] dir` or `BARN_FAKE_DIR` names. Its `installed` and `signed_out` settings act out a missing harness or a signed-out account.
- End-to-end tests live in `test/e2e`.
- Please avoid new dependencies. A PR that adds one should explain why.

## Docs

The docs site is built from `docs/` with [Zensical](https://zensical.org). Preview it at <http://localhost:8000> with:

```sh
uvx zensical serve -f docs/mkdocs.yml
```

The CLI reference with its sidebar entries, configuration keys and error codes are generated from the help in `internal/cli`, the JSON Schemas in `internal/config/schemas` and the catalog in `internal/errs`. Run `make docs` after you change one of them, or `make check` fails.

Run `make demo` to render the README's GIF and screenshot again (needs [VHS](https://github.com/charmbracelet/vhs)).

## Commits and pull requests

- We follow [Conventional Commits](https://www.conventionalcommits.org/).
- Sign off your commits (`git commit -s`) as per the [DCO](https://developercertificate.org/).
- Add a line under Unreleased in `CHANGELOG.md` for anything users will notice.
- New packages go under `internal/`.

## Barn stays general

Barn organizes, launches and watches agent tasks, but it doesn't encode anyone's way of working.

Personal workflows belong in recipes, not in Barn's code: how you name tasks, what runs when a session starts or where notes go.

Open an issue about the missing primitive when a recipe can't express yours. Please don't send a PR that hard-codes it.

## Coding agents

Agents working in this repo should read [AGENTS.md](../AGENTS.md).
