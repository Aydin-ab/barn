# Contributing to Barn

Thanks for helping. Small fixes can go straight to a pull request. For anything bigger, open an issue first so we can agree on the shape.

## Build and test

You need Go 1.27 or newer, and `python3` for `scripts/try.sh`.

```sh
make build               # builds bin/barn
make install             # builds ~/.local/bin/barn
make check               # format check, vet and tests
scripts/try.sh --check   # builds barn, then runs and checks the main commands on the fake harness
```

Run `make check` and `scripts/try.sh --check` before you push. CI runs them on Linux and macOS. Without `--check`, `try.sh` sets up a throwaway Barn for you to try by hand. It never touches your real tasks or config.

- A bug fix comes with a regression test, one that fails without the fix.
- Never run a real harness (Claude Code, Codex, Grok Build) from a test. Adapters are tested against recorded output.
- End-to-end tests live in `test/e2e`.
- Barn keeps its dependencies few. A pull request that adds one says why.

## Docs

The docs site is built from `docs/` with [Zensical](https://zensical.org). Preview it at <http://localhost:8000> with:

```sh
uvx zensical serve
```

`make demo` re-records the README's GIF from `docs/assets/demo.tape`. It needs [VHS](https://github.com/charmbracelet/vhs).

## Commits and pull requests

- Pull requests are squash-merged, so the title becomes the commit subject. Write it as a [Conventional Commit](https://www.conventionalcommits.org/), such as `fix(store): keep the sidecar when a move fails`.
- Sign off your commits with `git commit -s`, per the [Developer Certificate of Origin](https://developercertificate.org/).
- A change users can see (a command, flag, config key, message or output) gets a line under Unreleased in `CHANGELOG.md`.
- New packages go under `internal/`.

## Barn stays general

Barn organizes, launches and watches agent tasks, but it doesn't encode anyone's way of working. A personal workflow, such as how you name tasks, what runs when a session starts or where notes go, belongs in a recipe, not in Barn's code. If a recipe can't do what you need, open an issue about the missing piece rather than a pull request that builds your workflow into Barn.

## Coding agents

Agents working in this repo follow [AGENTS.md](AGENTS.md).
