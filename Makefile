# make check: format, vet and tests, the gate every pull request passes.
.PHONY: check lint test build install coverage demo
check: lint test
lint:
	test -z "$$(gofmt -l cmd internal test)"
	go vet ./...
	go vet -tags e2e ./...
test:
	go test ./...
build:
	go build -o bin/barn ./cmd/barn
install:
	go build -o $(HOME)/.local/bin/barn ./cmd/barn
coverage:
	sh scripts/coverage.sh
demo: build
	vhs docs/pages/assets/demo.tape
