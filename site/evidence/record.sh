#!/usr/bin/env bash
# Records the outputs the website shows, into site/assets/evidence/. Every
# command runs for real, against the gotest version go.mod pins. Timings and
# the scratch path vary between runs; nothing else is edited.
set -uo pipefail
cd "$(dirname "$0")"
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

record never-testify go test ./never/testify
record never-gotest go tool gotest ./never/gotest
record empty-testify go test ./empty/testify
record empty-gotest go tool gotest --ci ./empty/gotest
record leftover-testify go test ./leftover/testify
record leftover-testify-alone go test ./leftover/testify -run TestInvoice
record leftover-gotest go tool gotest ./leftover/gotest
record settings go tool gotest spec ./settings
record settings-go-test go test ./settings
sed -i.bak 's/"a=b", value/"a", value/' settings/settings_test.go
record settings-broken go tool gotest spec ./settings
mv settings/settings_test.go.bak settings/settings_test.go

git init -q . && git add -A
git -c user.name=evidence -c user.email=evidence@example.com commit -qm base
patch -sp1 <cart/change.patch
record weakened-run go tool gotest ./cart
record weakened-audit go tool gotest audit --base=HEAD --run ./cart
git checkout -q .
patch -sp1 <shipping/change.patch
record survived-run go tool gotest -cover ./shipping
record survived-audit go tool gotest audit --base=HEAD --mutate ./shipping
git checkout -q .
record migrate go tool gotest migrate --dry-run ./migrate
record never-misnamed go tool gotest ./misnamed

# The figures the website states about gotest's own tests, counted in the tree.
root=$here/../..
cat >"$here/../data/figures.json" <<JSON
{
  "requirements": $(grep -rh '^### Requirement' "$root"/specs/*/spec.md | wc -l | tr -d ' '),
  "scenarios": $(grep -rh '^#### Scenario' "$root"/specs/*/spec.md | wc -l | tr -d ' '),
  "mutants": $(find "$root/tests/drill/mutants" -type f -name '*.patch' | wc -l | tr -d ' ')
}
JSON
