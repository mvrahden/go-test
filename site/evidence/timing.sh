#!/usr/bin/env bash
# Times five example packages with gotest and, with the same suites generated
# to disk, with go test. Warm builds, median of 15 runs, in milliseconds.
set -euo pipefail
cd "$(dirname "$0")"
root=$(cd ../.. && pwd) out=$PWD/../data/timing.json
export GOTEST_AGENT=0 GOWORK=off
quiet() { awk -v n="$(nproc)" '{exit $1 > n / 4}' /proc/loadavg; }
quiet || { echo "this machine is busy; a timing taken now means nothing" >&2; exit 1; }
unset GOFLAGS CI GITHUB_ACTIONS AI_AGENT CLAUDECODE
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
git -C "$root" archive HEAD | tar -x -C "$work"
cd "$work/examples"
go mod edit -tool github.com/mvrahden/go-test/cmd/gotest
go mod tidy 2>/dev/null
packages=(./auth ./cart ./notification ./repository ./search)

median() {
	"$@" >/dev/null 2>&1 # warms the caches, and stops the script when it fails
	for _ in $(seq 15); do
		local start
		start=$(date +%s%N)
		"$@" >/dev/null 2>&1
		echo $((($(date +%s%N) - start) / 1000000))
	done | sort -n | sed -n 8p
}

suites=$(median go tool gotest "${packages[@]}")
go tool gotest generate "${packages[@]}" >/dev/null
plain=$(median go test -count=1 "${packages[@]}")
printf '{"gotest": %d, "gotool": %d}\n' "$suites" "$plain" | tee "$out"
