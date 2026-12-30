# Review a suite refactor

A passing run can hide a change to what a test checks. Start with the short review at the top of the audit. It names the comparison base, the evidence available, and one place to investigate. The [full report](../specs/audit/spec.md#requirement-review-summary) includes the rest of the changes.

## Review the latest run

Run `go tool gotest ./...` on the base commit and again after your edit in the same checkout. Then try `go tool gotest audit --base=origin/main ./...`. If this checkout has a compatible run of that exact commit, the review shows the baseline commit and measured changes. For an uncommitted refactor use `--base=HEAD`.

[Automatic selection](../specs/audit/spec.md#requirement-automatic-baseline-selection) checks the latest applicable head against the working tree. A stale result means you need a fresh run. A missing base leaves the source review available. Use `--baseline=off` to skip discovery. An explicit `--base-evidence` stream takes precedence.

Plain runs use [compact case reports](../specs/audit/spec.md#requirement-retaining-review-baselines). Older runtimes and groups that call `t.T()` alongside `It`, `When` or `Each` can leave the runner unable to account for every case. If the review reports an incomplete case history, try `go tool gotest summary ./...` on both revisions with matching flags.

## Keep a compact baseline

For a later review on another machine, use `go tool gotest summary --save-baseline="$privateDir/base.baseline" ./...` on the clean base commit. Choose a new file outside the checkout. The [compact format](../specs/audit/spec.md#requirement-retaining-review-baselines) includes package and test names. Treat names derived from test data as private. Local copies expire with their run records. `go tool gotest clean --cache` clears the local history and unused test binaries across checkouts. Exported files remain where you saved them. Each checkout retains up to 32 MiB of these copies, with a limit of 8 MiB and 50,000 cases per run.

Pass `--baseline="$privateDir/base.baseline"` to the audit in the head checkout. You can also give `--evidence="$privateDir/head.jsonl"` to use a specific head stream. The file is checked against the Git base and the head run. Use files from trusted sources. A checksum detects accidental damage and cannot establish who produced the file.

## Compare two runs

Use the same gotest version, Go toolchain, build flags and package selection on both sides. Save each run outside the checkout. The following commands assume a module that declares the gotest tool. In this repository use `go run ./cmd/gotest` in its place.

In a clean checkout of the base commit, use a private directory that will also be accessible in the head checkout.

```sh
runs=$(mktemp -d)
base=$(git rev-parse HEAD)
go tool gotest --ci -json -race ./... > "$runs/base.jsonl"
```

With the same shell in the head checkout, collect one head stream and give both to the audit.

```sh
go tool gotest --ci -json -race ./... > "$runs/head.jsonl"
go tool gotest audit --base="$base" --base-evidence="$runs/base.jsonl" \
  --evidence="$runs/head.jsonl" -race ./...
```

Use `--format=md` to share a report, `--format=json` for the underlying document and `-v` for the full text lists. The JSON `review` object gives clients the same summary. `helperReviews` and `runtimeComparison` carry the detail. Keep streams and source records private. They can contain test output, source code and environment-specific file names.

## Read the result

- **One helper edit, many callers.** Open the [helper diff](../specs/audit/spec.md#requirement-same-package-test-helper-edits) and inspect the assertion's arguments. Changing equality to a looser comparison can leave the count unchanged. A possible caller comes from source analysis. A [measured drop](../specs/audit/spec.md#requirement-comparing-executed-assertions) comes from two runs. A branch or different data can also explain the drop.
- **A missing case.** Review [the old and new names](../specs/audit/spec.md#requirement-comparing-executed-rows) together. Rerun the containing method to see its current rows. If a data source changed, restore it before drawing conclusions. A source location on a move lets you check the new assertion.
- **Limited comparison.** Check the [suite scope](../specs/cli/spec.md#requirement-scope-of-a-suite-result) on each side. A selected row, a skipped suite, a stopped run and an old artifact can all leave gaps. Collect a new pair without filters, repetitions or stops. For source review alone, use `go tool gotest audit --base="$base" --baseline=off`.
- **A past pass.** Run `go tool gotest runs` or `go tool gotest summary --input="$runs/head.jsonl" --check-fresh`. Check the package's [reuse decision](../specs/cli/spec.md#requirement-reusing-a-historical-pass-locally) before relying on a source match. A local record can supply observations that an imported stream lacks. Neither tells you whether a remote service changed.

Helper edits and observed case differences are advisory. Existing policy checks can still fail for an independent weakening. If a changed production line remains in doubt, try a separate budgeted `audit --base="$base" --mutate --mutate-budget=2m` on a trusted checkout. This runs code again. The agent stop hook stays source-only.
