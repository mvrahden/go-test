#!/usr/bin/env bash
# Records the outputs the website shows, into site/assets/evidence/. Every
# command runs for real, against the gotest version go.mod pins. Timings and
# the scratch path vary between runs; the cart recording keeps the diff and audit excerpts.
set -uo pipefail
cd "$(dirname "$0")" || exit
here=$PWD out=$PWD/../assets/evidence
export GOWORK=off GOTEST_AGENT=0
unset GOFLAGS CI GITHUB_ACTIONS AI_AGENT CLAUDECODE
mkdir -p "$out"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp -R ./* "$work"
cd "$work" || exit 1

# record <name> <command...>: what the command prints and how it exits.
record() {
	local name=$1
	shift
	{
		"$@" 2>&1
		echo "[exit $?]"
	} | sed "s|$work/||g" >"$out/$name.txt"
	echo "recorded $name"
}

record empty-testify go test ./empty/testify
record empty-gotest go tool gotest --ci ./empty/gotest
record parallel-testify go test -count=1 ./parallel/testify
record parallel-gotest go tool gotest ./parallel/gotest
# How often the server starts for four packages, one way and the other.
starts() {
	DB_LOG=$work/starts "$@" >/dev/null && wc -l <"$work/starts" | tr -d ' '
	rm -f "$work/starts"
}
testmain=$(starts go test -count=1 ./shared/testmain/...)
fixture=$(starts go tool gotest ./shared/gotest/...)
[ "$testmain" ] && [ "$fixture" ] || exit 1
record settings go tool gotest spec ./settings
record settings-go-test go test ./settings
sed -i.bak 's/"a=b", value/"a", value/' settings/settings_test.go
record settings-broken go tool gotest spec ./settings
mv settings/settings_test.go.bak settings/settings_test.go

git init -q . && git add -A
git -c user.name=evidence -c user.email=evidence@example.com commit -qm base
patch -sp1 <dropped/testify/change.patch
record dropped-testify go test ./dropped/testify
git checkout -q .
patch -sp1 <dropped/gotest/change.patch
record dropped-gotest-run go tool gotest ./dropped/gotest
# What the plugin's hook hands an agent that is about to end its turn.
turn_ends() {
	printf '{"hook_event_name":"Stop","session_id":"evidence","cwd":"%s"}' "$PWD" |
		go tool gotest hook stop | jq -r .reason
}
record dropped-gotest turn_ends
git checkout -q .
patch -sp1 <shared/orders.patch
record agent-run env -u GOTEST_AGENT AI_AGENT=evidence go tool gotest ./shared/gotest/...
record agent-rerun env -u GOTEST_AGENT AI_AGENT=evidence go tool gotest --failed
git checkout -q .
patch -sp1 <cart/change.patch
record weakened-run go tool gotest ./cart
record weakened-audit go tool gotest audit --base=HEAD --run ./cart
git checkout -q .
patch -sp1 <shipping/change.patch
record survived-run go tool gotest -cover ./shipping
record survived-audit go tool gotest audit --base=HEAD --mutate ./shipping
git checkout -q .
record migrate go tool gotest migrate --dry-run ./migrate

# The repository's cart example is a larger suite than the two-check cart
# in this module. Record it with the CLI from the same release as the demos.
tag=$(go list -m -f '{{.Version}}' github.com/mvrahden/go-test) || exit 1
git -C "$here" clone --quiet --local --branch "$tag" --single-branch -c advice.detachedHead=false ../.. "$work/release" || exit 1
git -C "$work/release" switch -qc demo || exit 1
(cd "$work/release" && unset GOWORK && sh examples/cart/review.sh) >"$work/cart.log" 2>&1 || {
	cat "$work/cart.log" >&2
	exit 1
}
# Keep the package totals, edited assertions and audit lines, without the
# unchanged diff context or individual results from the other suites.
grep -E '^([0-9]+ suites,|[+-][[:space:]]+gotest[.]|gotest: |  assertions |  changed |gotest audit: )' \
	"$work/cart.log" >"$out/cart-review.txt" || exit 1

# The figures the website states about gotest's own tests, counted in the tree.
root=$here/../..
cat >"$here/../data/figures.json" <<JSON
{
  "requirements": $(grep -rh '^### Requirement' "$root"/specs/*/spec.md | wc -l | tr -d ' '),
  "scenarios": $(grep -rh '^#### Scenario' "$root"/specs/*/spec.md | wc -l | tr -d ' '),
  "starts": { "testmain": $testmain, "fixture": $fixture },
  "mutants": $(find "$root/tests/drill/mutants" -type f -name '*.patch' | wc -l | tr -d ' ')
}
JSON
