#!/usr/bin/env bash
# Replay source changes in this repository without updating the checkout
# or executing historical suites. Keep source records private in a temp dir.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cat > "$tmp/in-tree" <<'RUN'
#!/usr/bin/env bash
cd "$REPLAY_TREE" || exit 1
exec "$@"
RUN
chmod +x "$tmp/in-tree"
record() {
  local revision=$1
  if [[ -s "$tmp/$revision.json" ]]; then return; fi
  rm -rf "$tmp/tree"
  mkdir "$tmp/tree"
  git archive "$revision" | tar -xf - -C "$tmp/tree"
  REPLAY_TREE="$tmp/tree" go run -exec "$tmp/in-tree" ./cmd/gotest audit --record \
    --output="$tmp/$revision.json" ./... ./examples/...
}
echo 'base,head,added,removed,moved,reworded,changed,weakenings,helper_edits,incomplete'
git log --first-parent -n "${2:-20}" --format=%H "${1:-HEAD}" -- '*suite_test.go' > "$tmp/heads"
while read -r head; do
  base=$(git rev-parse "$head^1")
  echo "Comparing $head" >&2
  record "$head"
  record "$base"
  go run ./cmd/gotest audit --format=json --base-record="$tmp/$base.json" --head-record="$tmp/$head.json" |
    go run ./tests/review row "$base" "$head"
done < "$tmp/heads"
