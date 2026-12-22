# Contributing to Barn

Thanks for helping. Barn is a small Go program; this page covers how to build it, test it and send a change.

## Build

Barn needs Go 1.27 or newer. The `toolchain` line in `go.mod` makes the go command fetch the exact version it pins.

```sh
make build     # builds bin/barn
make install   # builds ~/.local/bin/barn
```

Barn depends on the standard library, `go.yaml.in/yaml/v3` and `github.com/BurntSushi/toml`; the tests also use `github.com/santhosh-tekuri/jsonschema/v6`, which is never in the binary. A change that adds a dependency needs a good reason in its pull request.

## Test

```sh
make check               # gofmt, go vet (with and without -tags e2e) and go test ./...
scripts/try.sh --check   # builds barn and walks the main commands on the fake harness
```

Both must pass before a pull request is merged; CI runs them on Linux and macOS. `scripts/try.sh` without `--check` sets up a scratch Barn you can try by hand; it needs `python3` and never touches your real tasks or config.

- Tests live next to the code as `foo_test.go`, with fixtures in `testdata/`. End-to-end tests are in `test/e2e` and build the binary with `-tags e2e`.
- Write the test first. A bug fix comes with a test that fails without it.
- Tests run in a scratch home: never point a test at your real tasks, config or harness folders.
- A change to what the config or a recipe takes changes its JSON Schema in `internal/config/schemas/` too; the tests fail when the schemas and the loader disagree.
- Never run a real harness (Claude Code, Codex, Grok Build) from a test. Adapters are tested with scripted runs and recorded output.

## Docs

The docs site is built from `mkdocs.yml` and `docs/` with [Zensical](https://zensical.org). Preview it at <http://localhost:8000> with:

```sh
uvx zensical serve
```

`make demo` renders the README's terminal recording, `docs/assets/demo.gif`, again from `docs/assets/demo.tape`; it needs [VHS](https://github.com/charmbracelet/vhs) and isn't part of `make check`.

## Conventions

- Format with `gofmt`. Every package lives under `internal/`.
- Commits follow [Conventional Commits](https://www.conventionalcommits.org/) and carry a sign-off ([Developer Certificate of Origin](https://developercertificate.org/)):

  ```sh
  git commit -s -m "fix(store): keep the sidecar when a move fails"
  ```

- A change anyone can see (a command, flag, config key, message, JSON key, exit code or file format) gets a line in `CHANGELOG.md` under Unreleased.

## Barn stays general

Barn organizes, launches and watches agent tasks; it doesn't encode anyone's way of working. A personal workflow, such as how you name tasks, what runs when a session starts or where notes go, belongs in a recipe, not in Barn's code. If Barn can't express your workflow as a recipe, open an issue about the missing building block rather than a pull request that adds the workflow itself.

## Pull requests

1. Open an issue first for anything larger than a small fix, so we can agree on the shape.
2. Work on a branch of your fork, keep the change focused, and make sure `make check` and `scripts/try.sh --check` pass.
3. Open the pull request against `main`. Its title is the commit subject; the template asks what changed, how it's tested and any open questions.
4. A maintainer reviews it; changes are squash-merged.

## Agents

If you're a coding agent working in this repo, read [AGENTS.md](AGENTS.md); it holds the rules for agents.
