#!/bin/sh
# Statement coverage per package and in total, from go test -coverprofile, written to test/results/coverage.txt.
#
#   scripts/coverage.sh        (make coverage)
#
# The profile and the go test output go to fixed files under $TMPDIR, overwritten on each run.
set -eu

cd "$(dirname "$0")/.."
scratch="${TMPDIR:-/tmp}/barn-coverage"
mkdir -p "$scratch" test/results

if ! go test -count=1 -coverprofile="$scratch/cover.out" ./... >"$scratch/test.log" 2>&1; then
	cat "$scratch/test.log"
	exit 1
fi

{
	echo "# Statement coverage from go test -count=1 -coverprofile ./... (make coverage)."
	echo "# Each package counts its own tests' coverage of its own statements."
	echo "# test/e2e is not included: it runs a built barn as a subprocess, which go test does not measure."
	echo
	awk '/coverage:/ {
		pkg = ""
		for (i = 1; i <= NF; i++) if ($i ~ /^github\.com\//) pkg = $i
		sub(/^github\.com\/Aydin-ab\/barn\//, "", pkg)
		line = $0
		sub(/^.*coverage: /, "", line)
		printf "%-28s %s\n", pkg, line
	}' "$scratch/test.log"
	echo
	go tool cover -func="$scratch/cover.out" | awk 'END { printf "%-28s %s of statements\n", "total", $NF }'
} >test/results/coverage.txt

cat test/results/coverage.txt
