#!/bin/sh
# Regenerates results/: every claim in README.md is backed by one of these files. Each file starts with the command
# that produced it and the machine it ran on. Usage: hack/results.sh [fuzztime]   (default 60s per target)
set -eu
cd "$(dirname "$0")/.."
fuzztime=${1:-60s}
out=results
mkdir -p "$out"

header() {
	printf '$ %s\n# %s, %s, %s\n\n' "$1" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$(uname -sm)" "$(go version)"
}

run() { # run <file> <command...>
	f=$out/$1
	shift
	header "$*" >"$f"
	"$@" >>"$f" 2>&1
}

lint() {
	unformatted=$(gofmt -l .)
	[ -z "$unformatted" ] || { echo "gofmt: $unformatted"; return 1; }
	echo "gofmt: clean"
	go vet ./... && (cd compare && go vet ./...) && echo "go vet: clean"
	shellcheck hack/*.sh && echo "shellcheck: clean"
	hack/docs-lint.sh && echo "docs-lint: clean"
}
run lint.txt lint
run test.txt go test -race -count=1 -v ./...
run coverage.txt go test -count=1 -cover ./...
run fuzz.txt sh -c "go test -run '^\$' -fuzz '^FuzzCheck\$' -fuzztime $fuzztime . && go test -run '^\$' -fuzz '^FuzzResolve\$' -fuzztime $fuzztime . && go test -run '^\$' -fuzz '^FuzzParseQuery\$' -fuzztime $fuzztime ./internal/dnstest"
# connection benchmarks are capped at 2000 iterations: each one is a loopback connection
run bench.txt sh -c "go test -run '^\$' -bench 'Check|InterfacePrefixes|Resolve' -benchmem -count 5 . && go test -run '^\$' -bench 'Dial|HTTPGet' -benchtime 2000x -benchmem -count 5 ."
run compare-ssrf.txt sh -c "cd compare && go run ."
grep -c '^--- PASS' "$out/test.txt" | sed 's/^/passing tests: /'
grep -E '^(ok|FAIL)' "$out/test.txt" "$out/coverage.txt"
