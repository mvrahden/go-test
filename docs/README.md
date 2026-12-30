# Choosing a gotest workflow

A gotest suite is a Go struct whose methods run together in one process. A second suite gets another process. Pick a starting point by the problem you want to solve.

| Goal | First step | What to check |
|---|---|---|
| See a passing test lose its assertion | [Run the cart demo](../examples/cart/README.md) | Compare the diff with the two audit entries. |
| Share expensive setup | [Run the ledger example](../examples/sharedfixture/README.md) | Both packages reach one server. Decide how to keep their data separate. |
| Add one suite | [Install](getting-started.md#install) and [write a suite](getting-started.md#step-2-write-a-suite) | Find the named behavior in the spec report. |
| Keep ordinary tests | [Use the library directly](getting-started.md#step-1-use-the-library-in-the-tests-you-have) | Run them with plain Go. Suite audits and process isolation require suites. |
| Convert testify code | [Preview a migration](cli.md#migrate-from-testifysuite) | Review the diff, resolve migration markers and compare the results. |

## Before adopting it across a team

Try a repeat run on an unchanged package. Build caching can save compilation, but gotest executes selected suites every time. If developers rely on editor discovery, [check the VS Code workflow](../vscode-gotest/README.md) or plan how to debug generated tests. Review [the costs of switching back](getting-started.md#what-it-costs).

Keep ordinary tests in CI alongside the [suite step](github-action.md). For patch review, choose the correct base commit. A report that says a comparison changed cannot tell you whether it still reflects the intended behavior. Review agent edits using the same standard as a teammate’s patch.

## Look up a specific task

The guides use `gotest` as shorthand for `go tool gotest` in command examples.

- **Authoring** — [assertions](assertions.md#type-safe-assertions), [fixtures](isolation.md#fixtures), [parallelism](isolation.md#parallelism) and [selection](cli.md#test-selection).
- **Review** — [compare two suite runs](suite-review.md), [scenario verification](specification.md#scenarios-from-openspec), [coding agents](coding-agents.md) and [PR audits](github-action.md#audit-and-attestation).
- **Operations** — [command list](cli.md#commands), [stopping a run](stopping-a-run.md), [benchmark gates](benchmarks-and-fuzzing.md#benchmarking) and [fuzzing](fuzzing.md).
- **VS Code** — [editor workflows](../vscode-gotest/docs/workflows.md), [commands and settings](../vscode-gotest/docs/reference.md).
- **Maintenance** — [upgrade notes](../skills/writing-gotest-tests/reference/versions.md), [behavioral specifications](../specs/README.md) and [architecture](../ARCHITECTURE.md).
