#!/usr/bin/env bash
# Rewrites .github/shards/timings-<os>.json from the platform jobs'
# test-events-<OS>-<shard> artifacts: per package the seconds it adds to its
# job's wall time, the largest across the runs read, rounded to 0.1s.
#
#   shard-timings.sh <Windows|macOS> [--dir <path>]... [run id]...
#
# A --dir holds artifacts already downloaded, one directory per artifact. No
# run id and no --dir reads the last three successful test.yml runs on main.
#
# A suite's time is its span: the last event naming it or a subtest less the
# first, never its Elapsed, which leaves out parallel children. Suites that
# start after the last moment two suites overlapped ran alone (the exclusive
# tail) and count in full; the rest share the runner's cores, as many as the
# job runs suite processes at once: four on Windows, three on macOS.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
os=${1:-}
case "$os" in
  Windows) cores=4 ;;
  macOS) cores=3 ;;
  *) echo "usage: $0 <Windows|macOS> [--dir <path>]... [run id]..." >&2; exit 2 ;;
esac
shift
dirs=() runs=()
while [ $# -gt 0 ]; do
  case "$1" in
    --dir) [ $# -ge 2 ] || { echo "--dir needs a path" >&2; exit 2; }; dirs+=("$2"); shift 2 ;;
    *) runs+=("$1"); shift ;;
  esac
done
if [ ${#runs[@]} -eq 0 ] && [ ${#dirs[@]} -eq 0 ]; then
  mapfile -t runs < <(gh run list --workflow test.yml --branch main --status success \
    --limit 3 --json databaseId --jq '.[].databaseId')
  [ ${#runs[@]} -gt 0 ] || { echo "no runs to read" >&2; exit 1; }
fi
work=$(mktemp -d "${TMPDIR:-/tmp}/gotest-shard-timings-XXXXXX")
trap 'rm -rf "$work"' EXIT
for run in "${runs[@]}"; do
  gh run download "$run" --pattern "test-events-$os-*" --dir "$work/$run" >/dev/null
  dirs+=("$work/$run")
done
# Old runs named the shards cli and core; the go-<version> cells are no shards.
mapfile -t files < <(find "${dirs[@]}" -name test-events.json \
  | grep -E "/test-events-$os-(cli|core|[0-9]+)/test-events.json$" | sort)
[ ${#files[@]} -gt 0 ] || { echo "no test-events-$os-* streams in ${dirs[*]}" >&2; exit 1; }
out="$root/.github/shards/timings-$(echo "$os" | tr '[:upper:]' '[:lower:]').json"
for f in "${files[@]}"; do
  jq -R -n --argjson cores "$cores" '
    def secs: capture("^(?<s>[^.Z]+)(?<f>\\.[0-9]+)?Z$")
      | (.s + "Z" | fromdateiso8601) + ("0" + (.f // "") | tonumber);
    [inputs | fromjson? | select(type == "object" and .Package != null and .RunLevel == null)] as $ev
    | ($ev | map({key: .Package, value: 0}) | from_entries) as $seen
    | [$ev[] | select(.Test != null and .Time != null)
        | {p: .Package, s: (.Test | split("/")[0]), t: (.Time | secs)}]
    | group_by([.p, .s]) | map({p: .[0].p, start: (map(.t) | min), end: (map(.t) | max)})
    | sort_by(.start)
    | (reduce .[] as $x ({last: 0, end: 0};
        (if $x.start < .end then .last = ([.last, ([$x.end, .end] | min)] | max) else . end)
        | .end = ([.end, $x.end] | max))).last as $last
    | map({key: .p, value: ((.end - .start) / (if .start >= $last then 1 else $cores end))})
    | reduce .[] as $e ($seen; .[$e.key] += $e.value)
  ' "$f"
done | jq -s -S '
  reduce (.[] | to_entries[]) as $e ({}; .[$e.key] = ([.[$e.key] // 0, $e.value] | max))
  | map_values([(. * 10 | round) / 10, 0.1] | max)
' >"$out"
echo "${out#"$root"/}: $(jq length "$out") packages from ${#files[@]} streams"
