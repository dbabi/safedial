#!/bin/sh
# Regenerates results/, the raw logs behind docs/wiki/Testing-and-Gates.md. Each file starts with the command that
# produced it and the machine it ran on. Usage: hack/results.sh [fuzztime [dir]]   (defaults: 60s per target, results/)
set -eu
fuzztime=${1:-60s}
out=${2:-$(dirname "$0")/../results}
mkdir -p "$out"
out=$(CDPATH='' cd -- "$out" && pwd) # absolute, so the cd below doesn't change which directory it names
cd "$(dirname "$0")/.."

header() {
	printf '$ %s\n# %s, %s, %s\n\n' "$1" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$(uname -sm)" "$(go version)"
}

run() { # run <file> <command...>
	f=$out/$1
	shift
	header "$*" >"$f"
	"$@" >>"$f" 2>&1
}

# set -e ignores a failure before && or ||, so each check returns on its own failure
lint() {
	unformatted=$(gofmt -l .)
	[ -z "$unformatted" ] || { echo "gofmt: $unformatted"; return 1; }
	echo "gofmt: clean"
	go vet ./... || return 1
	(cd compare && go vet ./...) || return 1
	echo "go vet: clean"
	shellcheck hack/*.sh || return 1
	echo "shellcheck: clean"
	hack/docs-lint.sh || return 1
	echo "docs-lint: clean"
}

median() { # median <file in the output directory>
	awk -f hack/bench-median.awk "$out/$1"
}
run lint.txt lint
run test.txt go test -race -count=1 -v ./...
run coverage.txt go test -count=1 -cover ./...
run fuzz.txt sh -c "go test -run '^\$' -fuzz '^FuzzCheck\$' -fuzztime $fuzztime . && go test -run '^\$' -fuzz '^FuzzResolve\$' -fuzztime $fuzztime . && go test -run '^\$' -fuzz '^FuzzParseQuery\$' -fuzztime $fuzztime ./internal/dnstest"
# connection benchmarks are capped at 2000 iterations: each one is a loopback connection
run bench.txt sh -c "go test -run '^\$' -bench 'Check|InterfacePrefixes|Resolve' -benchmem -count 5 . && go test -run '^\$' -bench 'Dial|HTTPGet' -benchtime 2000x -benchmem -count 5 ."
run bench-summary.txt median bench.txt
run compare-ssrf.txt sh -c "cd compare && go run ."
cd "$out" # bare file names in the summary: the full path can name the user's home directory
grep -c '^--- PASS' test.txt | sed 's/^/passing tests: /'
grep -E '^(ok|FAIL)' test.txt coverage.txt
