# make check: format, vet and tests, the gate every pull request passes.
.PHONY: check lint test build install coverage demo docs
check: lint test
lint:
	test -z "$$(gofmt -l cmd internal test)"
	go vet ./...
	go vet -tags e2e,fake ./...
test:
	go test ./...
build:
	go build -o bin/barn ./cmd/barn
install:
	go build -o $(HOME)/.local/bin/barn ./cmd/barn
coverage:
	go test -count=1 -coverprofile="$${TMPDIR:-/tmp}/barn-cover.out" ./...
	go tool cover -func="$${TMPDIR:-/tmp}/barn-cover.out" | tail -1
docs:
	go test ./internal/cli ./internal/config ./internal/errs -run 'Reference' -count=1 -update
demo: build
	vhs docs/demo/demo.tape
	vhs docs/demo/status.tape
