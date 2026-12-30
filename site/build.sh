#!/usr/bin/env bash
# CI supplies GitHub's latest published version. Offline, use the newest
# stable module tag reachable from the checkout (ignore v1 and plugin tags).
set -euo pipefail
cd "$(dirname "$0")/.."
export LC_ALL=C
stable='^v[0-9]+[.][0-9]+[.][0-9]+$'
if [[ -z ${SITE_RELEASE:-} ]]; then
  SITE_RELEASE=$(git tag --merged HEAD --sort=-v:refname | awk -v re="$stable" '$0 ~ re && !seen++')
fi
if [[ ! $SITE_RELEASE =~ $stable ]]; then
  echo "Expected a stable gotest release tag such as v1.44.0" >&2
  exit 1
fi

# Compare the names checked by SurfaceContractTestSuite, ignoring flag value
# placeholders. A new flag or Action input loses its badge on its first release.
options() {
  sed -nE '/^### Flags$/,/^##/s/^\| `(--[a-z-]+).*/\1/p' "$1"
  sed -nE '/^inputs:$/,/^outputs:$/s/^  ([a-z0-9-]+):$/\1/p' "$2"
}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
git show "refs/tags/$SITE_RELEASE:docs/design/spec.md" > "$tmp/spec"
git show "refs/tags/$SITE_RELEASE:action.yml" > "$tmp/action"
options "$tmp/spec" "$tmp/action" | sort -u > "$tmp/released"
options docs/design/spec.md action.yml | sort -u > "$tmp/current"
for list in "$tmp/released" "$tmp/current"; do
  grep -qx -- '--ci' "$list" && grep -qx 'packages' "$list" || {
    echo 'Could not read the CLI flags and Action inputs' >&2
    exit 1
  }
done

export HUGO_PARAMS_VERSION="$SITE_RELEASE"
HUGO_PARAMS_UNRELEASED=$(comm -13 "$tmp/released" "$tmp/current" | paste -sd ' ' -)
export HUGO_PARAMS_UNRELEASED
echo "Release $SITE_RELEASE. Unreleased options: ${HUGO_PARAMS_UNRELEASED:-none}."
if [[ ${1:-} != --check ]]; then
  hugo --source site "$@"
  exit
fi

hugo --source site --minify --panicOnWarning
# Check the rendered artifact, including the independent evidence pin. Avoid
# changing the entry names used by ?entry= links when a badge is added.
cd site/public
recorded=$(awk '$1 == "github.com/mvrahden/go-test" {print $2}' ../evidence/go.mod)
for page in index.html start/index.html reference/index.html; do
  grep -Fq "/releases/tag/$SITE_RELEASE" "$page"
done
for page in index.html start/index.html llms.txt; do
  grep -Fq "gotest@$SITE_RELEASE" "$page"
done
test -n "$recorded"
grep -Fq "Recorded on gotest $recorded" index.html
grep -Fq '✗ keeps the complete value' index.html
grep -Fq 'gotest audit: PASS' index.html
test -s images/observed-row.png
jq -e --arg pending "$HUGO_PARAMS_UNRELEASED" '
  ([.[] | select(.pending) | .t | split("=")[0]] | sort) == ($pending | split(" ") | sort)
  and any(.[]; .t == "audit" and (.d | length) > 10)
' search.json >/dev/null
# One reference badge per pending option, even when the new release clears all of them.
badges=$(awk -F 'class="?unreleased' 'NF { n += NF-1 } END { print n+0 }' reference/index.html)
[[ "$badges" == "$(jq '[.[] | select(.pending)] | length' search.json)" ]]
echo "Verified release links, install commands, recordings and $badges unreleased options."
