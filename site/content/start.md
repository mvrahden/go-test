---
title: "Start with one Go suite"
description: "Try a gotest suite, add the module tool, preview a testify migration and run both kinds of Go tests in CI."
layout: guide
---

Run a suite in a fresh directory with Go 1.26+. If you have an existing project, [check your module first](#install-in-your-own-module).

## 1. Create a module

```sh
mkdir gotest-demo
cd gotest-demo
go mod init example.com/gotest-demo
go get -tool github.com/mvrahden/go-test/cmd/gotest@latest
```

## 2. Add a suite

Save this as **settings_test.go**. The test checks what happens when the value itself contains an equals sign.

```go
package settings

import (
    "strings"

    "github.com/mvrahden/go-test/pkg/gotest"
)

type SettingsTestSuite struct{}

func (s *SettingsTestSuite) TestParse(t *gotest.T) {
    t.When("the value contains an equals sign", func(w *gotest.T) {
        key, value, _ := strings.Cut("query=a=b", "=")

        w.It("reads the key", func(it *gotest.T) {
            gotest.Equal(it, "query", key)
        })
        w.It("keeps the complete value", func(it *gotest.T) {
            gotest.Equal(it, "a=b", value)
        })
    })
}
```

## 3. Read the result

```sh
go tool gotest spec ./...
```

Look for these two behaviors in the report.

```text
when the value contains an equals sign
  ✓ reads the key
  ✓ keeps the complete value
```

Change the expected value from `"a=b"` to `"a"` and run the same command. Only the second behavior should fail. Restore the expectation before continuing.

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

## Adopt it in an existing project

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
