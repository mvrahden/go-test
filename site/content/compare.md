---
title: "When to choose gotest for Go tests"
description: "gotest compared with Go's testing package, testify/suite and Ginkgo: what each runs, shares and reports, and what gotest costs you."
lead: "gotest earns its place when suites share expensive setup, or when you need to know what a pass was worth. For many packages `go test` is enough."
page: compare
---

## Stay with what you have

Keep the `testing` package if your tests are functions and tables, each test makes what it needs, and the whole run takes a few seconds. A runner would only add a command.

Keep testify's `assert` and `require` if that is all you use of it. gotest has typed assertions, but swapping one library for another is rarely worth a migration.

Keep Ginkgo if your team likes writing specs as nested closures. It is mature, actively maintained, and ahead of gotest in ordering, labels and splitting one large suite over several processes.

Keep a database from Docker Compose if a long-running server with one template database per test already serves you. [pgtestdb](https://github.com/peterldowns/pgtestdb) does this well and needs no new runner.

<a id="move-in"></a>

## When a suite runner helps

**Your testify suites should run in parallel.** testify's `suite` [does not support parallel tests](https://github.com/stretchr/testify#suite-package). Its maintainer [says it will not be fixed in v1](https://github.com/stretchr/testify/issues/187#issuecomment-2114844911) and recommends building a parallel suite package elsewhere. In gotest you turn it on per suite, and `BeforeEach` gives each test its own context.

**Every package starts its own container.** `go test ./...` [runs one binary per package](https://pkg.go.dev/cmd/go#hdr-Test_packages), so `TestMain` can share a server inside a package and no further. A gotest shared fixture starts once and serves all of them.

**Tests pass together and fail alone.** Each suite begins in a new process, so it cannot lean on a variable an earlier suite set.

**You review tests you did not write.** `gotest audit` lists the tests a branch removed, renamed or weakened. OWASP [recommends such a check](https://cheatsheetseries.owasp.org/cheatsheets/Secure_Coding_with_AI_Cheat_Sheet.html) for changes made by coding agents. It covers gotest suites only, so it starts to help after you have some.

## Side by side

| Compared | gotest | testing | testify/suite | Ginkgo v2 |
|---|---|---|---|---|
| **Runs under `go test`** | suites: **once the harness is generated**, not with shared fixtures; assertions: yes | yes | yes | yes, its CLI is optional |
| **A test is** | a method, on a plain struct | a function | a method, on a struct that embeds `suite.Suite` | a closure |
| **Process isolation** | each suite | each package | each package | each package, or N workers with `-p` |
| **Parallel inside a suite** | opt-in; `BeforeEach` gives each test its own context | `t.Parallel` | not supported | across worker processes |
| **One resource for many packages** | shared fixture | nothing built in | nothing built in | not in its documentation |
| **Unchanged packages** | run again | cached result | cached result | cached result under `go test`; its CLI runs them again |
| **A pass without assertions** | reported, fails with `--ci` | `ok` | `ok` | `ok` |
| **Go version it asks for** | 1.26 | yours | 1.17 | 1.26 |

Checked in December 2026 against the documentation of [testing](https://pkg.go.dev/testing), [testify/suite](https://pkg.go.dev/github.com/stretchr/testify/suite) and [Ginkgo](https://onsi.github.io/ginkgo/). The Ginkgo column is v2.38.0, the testify column v1.12.1. [Tell us](https://github.com/mvrahden/go-test/issues) if a cell is wrong.

There are newer choices too. [Testo](https://github.com/ozontech/testo) has struct suites with parallel tests and runs under plain `go test`, with nothing to generate. If parallel methods are all you miss in testify, look at it first. A separate runner pays off when you also want a process per suite, fixtures across packages or the audit.

## What it costs

**A generated harness.** `go test` runs `func TestX`, and a suite gets its one from gotest. `go tool gotest` generates it for each run and leaves nothing in your tree. Without it `go test` finds no suites and still says `ok`. So while a module has both kinds of test you run `go test ./...` and `go tool gotest ./...`, locally, in hooks and in CI.

**Every suite runs every time.** Builds are cached, results are not. While you iterate, `go tool gotest --changed ./...` skips packages that passed and whose source and `testdata` are unchanged. From v1.44 it also notices when an environment variable or a file in the module that a test read has changed; v1.43 does not. No version sees a database, the network or files outside the module, so run everything before you merge.

**Processes take time to start.** {{< timing >}} Package initialization and `TestMain` run once per suite. Measure your own, especially where a virus scanner inspects new binaries.

**Editors.** VS Code has an extension. Elsewhere you run suites from the command line, and debug by generating the test functions first.

**One maintainer.** The project is MIT licensed, in development since January 2024, and small. Minor releases can tighten checks, so [read the notes](https://github.com/mvrahden/go-test/releases) when you upgrade.

## Getting out again

Run `gotest generate ./...` and commit the files it writes. `go test` then runs your suites without the tool, for as long as you keep the gotest library as a dependency. Three things change:

- The suites of a package share one process again.
- A suite that uses a shared fixture fails and says so. Move that setup into `TestMain` or Compose.
- The harness lists your test methods. Add one without updating the file and `go test` passes without running it.

To drop the library too, write the `TestX` functions yourself and replace the assertions. The generated file shows which hooks and methods to call.

## Decide with one package

1. Pick the package whose setup annoys you most.
2. Run `go tool gotest migrate --dry-run` on it, or write one new suite beside the old tests.
3. Run everything twice. Compare the time, then break a test and compare the failure.
4. Keep it if the second run told you something the old one did not.

[Get started](../start/)
