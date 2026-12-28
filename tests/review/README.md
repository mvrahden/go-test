# Reproduce suite review checks

Run these commands from the repository root with Go and Git. The [suite review guide](../../docs/suite-review.md) explains the reports.

## Replay historical changes

With a full Git history, Bash and tar, compare the last 20 first-parent commits touching `*suite_test.go` at a fixed revision.

```sh
bash tests/review/replay.sh ce7aada33 20 > /tmp/gotest-review.csv
```

Each CSV row compares a commit with its actual first parent. The script runs the current CLI against temporary source snapshots of the root module and examples. It removes the snapshots and records on exit. The output covers source changes only. Historical runs are unavailable.

## Time the same review with and without run evidence

Use a clean disposable checkout. Save both streams outside it.

```sh
out=$(mktemp -d)
export GORACE=atexit_sleep_ms=0
pkg=./tests/conformance/discovery
go run ./cmd/gotest --ci -json -race "$pkg" > "$out/base.jsonl"
```

In [checkShape](../conformance/discovery/shapes_suite_test.go), delete only the `gotest.Equal` call comparing `sh.exit` with `run.Exit`. Leave the edit uncommitted.

```sh
go run ./cmd/gotest --ci -json -race "$pkg" > "$out/head.jsonl"
GOMAXPROCS=2 go run ./tests/review measure "$out"
```

The command checks that both runs passed 101 behaviors and one helper edit accounts for 52 callers with 56 fewer assertion executions. It stops if the example has drifted.

For each source scope the command warms up both modes, alternates their order for six pairs and prints the median times in seconds. Timing includes launching the in-tree CLI, reading both revisions and writing JSON. It excludes collecting the runs. Both scopes use the same discovery streams.
