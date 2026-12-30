---
title: "When is a separate Go test runner worth it?"
date: 2026-07-05
description: "When to add a suite runner to Go tests, how shared fixtures work, and what you give up when you adopt gotest."
desk: "Inside gotest"
topic: "Tools and migration"
tags: ["Philosophy"]
keywords: ["go test suite", "go testing package", "testify suite alternative", "go test setup and teardown", "go test framework"]
aliases: ["/blog/why-gotest.html"]
---

Imagine two packages that use the same ledger. One opens accounts and the other transfers money. You want a fresh set of package variables for each suite, a single server for the whole run and a way to review changes to the checks.

These decisions belong together. The runner needs to know which suites use the ledger before it starts them. A reviewer needs to know which checks the suites declared before interpreting a passing result.

## Start with the simplest setup that works

A helper and `t.Cleanup` work well for a resource owned by a single ordinary Go test. Subtests group related examples. A package can manage a longer-lived service in `TestMain`. If that covers your needs, you can keep your current runner.

The trade-off changes when several packages need the same service. Each package has its own test binary. You can start the server outside the tests and pass its address through the environment, or give a runner responsibility for its lifetime.

## Follow one service across two packages

Try the [ledger example](https://github.com/mvrahden/go-test/tree/main/examples/sharedfixture) from the repository root with Go 1.26+.

```sh
go run ./cmd/gotest spec ./examples/sharedfixture/...
```

Open `ledger/fixture.go` beside the accounts and transfers suites. The fixture starts one HTTP server. Each suite gets its own client in its own process. Both clients talk to the same ledger, so the suites still need distinct account data. Process isolation protects Go memory. It cannot isolate rows stored in a shared database.

[Shared fixtures]({{< ref "/blog/shared-fixtures" >}}) cover the details of passing connection information across processes.

## What the runner knows before a test starts

gotest reads the suite structs and generates a Go test function for each. The compiler sees these functions through a build overlay. The runner starts each suite separately. Discovery and method dispatch use the source and generated calls. Assertions can still use reflection to compare values.

Knowing the structure also makes a different kind of review possible. A passing run tells you how the current tests behaved. Comparing the declarations with a previous revision can reveal a deleted test or a lower assertion count. In the [cart experiment]({{< ref "/blog/review-a-passing-change" >}}), one weakened check gets flagged and another needs a reviewer to read the diff.

## What to try before migrating

Pick one package with expensive setup or an awkward lifecycle. [Write one suite]({{< ref "/blog/zero-to-suite" >}}) or [preview a testify migration]({{< ref "/blog/testify-migration-guide" >}}). Add both commands to the local workflow and CI while the module contains both kinds of tests.

```sh
go test ./...
go tool gotest ./...
```

Measure how often setup runs and how long a second, unchanged run takes. gotest reuses builds but executes every selected suite. Check your editor workflow too. The [VS Code extension]({{< ref "/blog/your-editor-knows-your-tests" >}}) discovers suites. Other editors may see plain methods.

Leaving requires writing entry points and replacing fixture orchestration. Review [the full costs](https://github.com/mvrahden/go-test/blob/main/docs/getting-started.md#what-it-costs) before converting the next package.
