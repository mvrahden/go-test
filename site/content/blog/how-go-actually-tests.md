---
title: "How Go actually tests"
date: 2026-07-24
description: "We parsed 720,118 test functions across the 1,000 most-starred Go repos. What the data says about parallelism, sleeps, golden files, and containers."
desk: "Research"
topic: "Research"
tags: ["Research"]
keywords: ["go testing statistics", "state of go testing", "go test parallel adoption", "testify vs ginkgo usage", "go testing survey"]
faq:
  - q: "How many Go tests run in parallel?"
    a: "Across the 1,000 most-starred Go repositories, 11.2% of test functions call t.Parallel() themselves. 46% of repos use it somewhere — adoption is broad, but shallow."
  - q: "What testing framework do most Go projects use?"
    a: "56% of the top Go repos import testify's assert or require packages. Only 10% use testify/suite and 8% use ginkgo. The stdlib's httptest appears in 60% — more than any third-party framework."
  - q: "How much do Go tests sleep?"
    a: "We found 27,453 time.Sleep calls in test code. Constant arguments sum to 251 hours. Execution time depends on which calls run and how often."
---

We found **27,453 calls to `time.Sleep`** in Go test code. The durations we could read from source add up to 251 hours. Some calls sit inside loops. Others may never run. To find out how long CI actually waits, we would need to execute the tests.

We measured this because we couldn't find anyone who had. There is no shortage of opinions about how Go tests should be written. There is very little data about how they are written. So we parsed them.

## What we measured

We started with 1,000 highly starred Go repositories on GitHub, pinned each to a commit and [deduplicated related forks](#methodology-and-limitations). We found test files in **917 repositories**. The scanner counted **720,118 test functions** and recorded another 69,619 Ginkgo specs separately.

The scanner, the corpus with commit SHAs, and the full per-repo dataset are [on GitHub](https://github.com/mvrahden/go-test/tree/research/test-census), so every number below is reproducible.

A note on how to read this post: we build a test framework, and this census exists because we wanted to know whether the problems gotest targets are real at ecosystem scale. The numbers are reported straight. The interpretation is ours, and we say so where it matters.

## Where tests call `t.Parallel()`

Across the repositories with tests, 46% contain a call to `t.Parallel()`. Across individual test functions, **11.2% call it directly**. In the top 100 repositories those figures are 67% and 9.1%.

![Grouped bar chart: share of repos using t.Parallel() anywhere (46% full corpus, 67% top 100, 41% long tail) versus share of tests that actually run in parallel (11.2%, 9.1%, 9.1%).](../../census/parallel.svg)

A repository needs only one call to count in the first group. A function may also reach `t.Parallel()` through a helper. To decide where concurrency is safe, inspect [the state your tests share]({{< ref "/blog/go-testing-at-scale" >}}).

## Where sleeps appear

68% of repositories contain `time.Sleep` in test code. The sum above excludes durations the parser could not resolve.

A sleep is a guess about how long the async thing takes. Guess short and the test flakes. Guess long and the suite crawls. Polling assertions like gotest's `Eventually` and `Consistently` replace the guess with a deadline and a check interval — that argument, and the migration path, is in [Testing Async Code in Go Without time.Sleep]({{< ref "/blog/testing-async-go" >}}).

## What the ecosystem imports

![Horizontal bar chart of framework adoption as share of 917 repos: httptest 60%, testify assert/require 56%, go-cmp 21%, testify/mock 14%, testify/suite 10%, gomock 9%, gomega 8%, ginkgo 8%, testing/quick 5%, testcontainers-go 3%.](../../census/frameworks.svg)

In the same corpus, 56% of repositories import testify assertions and 10% import its suite package. An import shows that a dependency is present. It cannot tell us why a team chose it or how much code relies on it.

## Recognizing golden files

43% of repositories reference `testdata/`. We found an update flag in 7%. These are imperfect signals. Test data can hold inputs as well as expected outputs, and an update command may live outside Go. See [snapshot testing]({{< ref "/blog/snapshot-testing-in-go" >}}) for a concrete example.

## Which services appear in container tests?

7% of repos start real containers in their tests, via testcontainers-go, dockertest, or compose files wired into test orchestration. What do they run?

![Horizontal bar chart of container images used in tests, by repo count: postgres 82, redis 46, mysql 45, prometheus 36, grafana 28, nginx 25, minio 25, jaeger 24, mongo 21, clickhouse 20.](../../census/containers.svg)

The image scan found Postgres in 82 repositories. Treat image references and container startup code as separate signals.

In **26 repositories** we found container setup in `TestMain` across multiple packages. That suggests a useful question for the maintainers. Which services could the packages share, and which depend on fresh state?

## Comparing repositories by popularity

We measured four markers across the corpus and compared the top 100 repos by stars with the bottom 400:

![Grouped bar chart comparing top 100 repos vs the long tail: TestMain 61% vs 38%, native fuzz tests 31% vs 15%, t.Cleanup 74% vs 45%, t.Helper 81% vs 56%.](../../census/maturity.svg)

All four markers appear more often in the top 100. Larger test suites have more opportunities to contain a given call. These counts alone cannot establish how much work maintainers spend on setup or cleanup.

## Which flags are visible in GitHub Actions?

87% of repos have GitHub Actions workflows. 51% invoke `go test` (or gotestsum) directly in a workflow step, and another 32% run tests behind a `make`, `task`, or script target — where the flags live outside the workflow and we cannot read them. Combined, at least 70% test in Actions.

For the 51% whose test invocations we can read, the flags on those lines say:

- **42% use `-race`.**
- **39% collect coverage** (a coverage flag on the test line, or a codecov/coveralls upload).
- **11% use `-count=1`** and **3% use `-shuffle`**.
- **4% include retries** through gotestsum or a retry action.

These numbers are attributed line-by-line to direct test invocations, so they are honest for the repos we can read — but the 32% testing through indirection are absent from them, and other CI systems entirely so. A fuller pipeline — failure summaries, coverage gates, annotations — is the subject of [Go Tests in GitHub Actions]({{< ref "/blog/gotest-in-ci" >}}).

## A closer look at test functions

| Claim you've heard | What the data says |
|---|---|
| "Go tests are table-driven" | 21.8% of test functions are |
| "Everyone nests subtests" | 21.9% of test functions contain a subtest; 38% of repos nest ≥2 deep somewhere |
| "Scenario names use underscores" | 36.7% of test names do |
| "The top repos are well-tested" | 76 of the 993 repositories after deduplication have **zero** test files |
| "Popular means maintained" | 19% of the top 1,000 hadn't pushed in 6 months |

The table-driven and subtest numbers deserve a note: 21.8% of tests are table-driven and 21.9% contain a subtest, and the near-equality is coincidence, not identity. 15.7% of test functions are both; 6.1% are tables without subtests (the classic loop over cases with `t.Errorf`); 6.2% are subtests without tables. 71.9% are neither.

An underscore can separate conditions in a test name or simply follow a team convention. The name alone tells us little about the motivation.

## Methodology and limitations

Full details ship with [the dataset](https://github.com/mvrahden/go-test/tree/research/test-census); the short version:

- **Corpus**: top 1,000 GitHub repositories by stars with `language:Go`, `archived:false`, `fork:false`, fetched 2026-07-24, each pinned to a commit SHA. Hard forks that share code lineage (terraform/opentofu, vault/openbao, gogs/gitea, and four others) were deduplicated by a documented rule — keep the actively maintained member, tie-break by stars — so no codebase is counted twice.
- **Parsing**: `go/parser` over every `_test.go` file, skipping `vendor/`, `testdata/` code, and files carrying Go's standard `Code generated … DO NOT EDIT` header. No type checking. Heuristics (table-driven detection, golden-workflow detection, container reachability across package imports) are documented in the scanner source and err toward undercounting.
- **Known biases**: stars select for infrastructure and libraries over applications; repo-level percentages weight kubernetes and a 5k-star library equally; the sleep total counts only compile-time-constant durations (resolved across each package's files). Static counts cannot establish how long a run takes.
- **CI metrics** read GitHub Actions workflow files only, with flags attributed line-by-line to direct test invocations (continuations and GOFLAGS included). Indirect test steps (make/task/scripts) are counted but their flags are invisible; other CI systems are not read.
- **Ginkgo repos** are counted as a separate stratum (`It`/`Specify` specs), since their tests aren't `func TestX` and would otherwise distort per-test rates.

The scanner is built on the same AST discovery that powers [gotest's code generation]({{< ref "/blog/code-generation-not-reflection" >}}).

## Questions the data leaves open

The scanner can find a container startup in multiple packages. Only a team running those packages knows whether the extra isolation pays for the repeated setup. A [shared fixture]({{< ref "/blog/shared-fixtures" >}}) makes sense when that cost is high and the tests can separate their data.

To repeat the analysis or check how a pattern was counted, start with the [scanner and dataset](https://github.com/mvrahden/go-test/tree/research/test-census).
