# Choosing a gotest workflow

A gotest suite is a Go struct whose methods run together in one process. A second suite gets another process. Pick a starting point by the problem you want to solve.

| Goal | First step | What to check |
|---|---|---|
| See a passing test lose its assertion | [Run the cart demo](../examples/cart/README.md) | Compare the diff with the two audit entries. |
| Share expensive setup | [Run the ledger example](../examples/sharedfixture/README.md) | Both packages reach one server. Decide how to keep their data separate. |
| Add one suite | [Install](../README.md#install) and [write a suite](../README.md#step-2-write-a-suite) | Find the named behavior in the spec report. |
| Keep ordinary tests | [Use the library directly](../README.md#step-1-use-the-library-in-the-tests-you-have) | Run them with plain Go. Suite audits and process isolation require suites. |
| Convert testify code | [Preview a migration](../README.md#migrate-from-testifysuite) | Review the diff, resolve migration markers and compare the results. |

## Before adopting it across a team

Try a repeat run on an unchanged package. Build caching can save compilation, but gotest executes selected suites every time. If developers rely on editor discovery, [check the VS Code workflow](../vscode-gotest/README.md) or plan how to debug generated tests. Review [the costs of switching back](../README.md#what-it-costs).

Keep ordinary tests in CI alongside the [suite step](github-action.md). For patch review, choose the correct base commit. A report that says a comparison changed cannot tell you whether it still reflects the intended behavior. Review agent edits using the same standard as a teammate’s patch.

## Look up a specific task

- **Authoring** — [assertions](../README.md#type-safe-assertions), [fixtures](../README.md#fixtures), [parallelism](../README.md#parallelism) and [selection](../README.md#test-selection).
- **Review** — [compare two suite runs](suite-review.md), [scenario verification](../README.md#scenarios-from-openspec), [coding agents](../README.md#coding-agents) and [PR audits](github-action.md#audit-and-attestation).
- **Operations** — [command list](../README.md#commands), [stopping a run](stopping-a-run.md), [benchmark gates](../README.md#benchmarking) and [fuzzing](fuzzing.md).
- **Maintenance** — [upgrade notes](../skills/writing-gotest-tests/reference/versions.md), [behavioral specifications](../specs/README.md) and [architecture](../ARCHITECTURE.md).
