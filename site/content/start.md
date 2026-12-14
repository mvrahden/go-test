---
title: "Start with one Go suite"
description: "Try a gotest suite, add the module tool, preview a testify migration and run both kinds of Go tests in CI."
layout: guide
---

Choose a path. [Try the examples](#try-it-without-changing-your-project) in a disposable checkout, [install the tool](#install-in-your-own-module) in a module, or [write a first suite]({{< ref "/blog/zero-to-suite" >}}) in a new project.

## Try it without changing your project

With Git, Go 1.26+ and a POSIX shell, run the [cart experiment]({{< ref "/blog/review-a-passing-change" >}}) or follow one HTTP server across two packages in the [ledger example](https://github.com/mvrahden/go-test/tree/main/examples/sharedfixture).

```sh
git clone --depth=1 https://github.com/mvrahden/go-test.git
cd go-test
sh examples/cart/review.sh
go run ./cmd/gotest spec ./examples/sharedfixture/...
```

The cart script edits a temporary clone. The ledger uses a loopback port. Neither example requires a database or Docker.

## Install in your own module

Switch back to your module. For a first installation on Go 1.26+, run

```sh
go get -tool github.com/mvrahden/go-test/cmd/gotest@latest
go tool gotest version
```

Review the module diff. The tool directive pins the CLI and runtime together. If your module already requires gotest, keep its version in place of `@latest` to avoid an unintended upgrade. Check [compatibility](https://github.com/mvrahden/go-test#compatibility-and-upgrades) before changing that pin.

## Choose a first test

- **New suite.** [Build a small counter]({{< ref "/blog/zero-to-suite" >}}) with fresh state for each method.
- **Existing testify suite.** Run `go tool gotest migrate --dry-run ./pkg/user` with your own package path. [Review the conversion]({{< ref "/blog/testify-migration-guide" >}}) before writing files.
- **Ordinary Go tests.** [Use the library directly](https://github.com/mvrahden/go-test#step-1-use-the-library-in-the-tests-you-have) for assertions and nested examples. This path keeps the standard runner and leaves the tests outside the suite audit.

## Run both kinds of tests

```sh
go test ./...
go tool gotest ./...
go tool gotest spec ./...
```

The first command runs ordinary tests. The second runs suites. The optional third command runs suites again to print a behavior tree. Look for an expected behavior by name before relying on the result.

## Review a patch

With uncommitted changes to a suite, run `go tool gotest audit --base=HEAD --run`. Check what disappeared and read the changed comparisons. The audit can flag a lower assertion count while missing a weaker comparison.

In CI, keep the ordinary test step. Add [the GitHub Action](https://github.com/mvrahden/go-test/blob/main/docs/github-action.md) or run `go tool gotest --ci ./...` to reject empty checks. Compare setup cost and repeat run time before migrating another package.
