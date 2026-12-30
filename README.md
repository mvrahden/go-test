# gotest

![Go tests that read like specs.](site/static/gopher.png)

**Write your suite as a Go struct.** gotest runs each suite in its own process. Use `spec` to see which behaviors passed and `audit` to spot checks a change removed.

[Quickstart](https://mvrahden.github.io/go-test/start/) · [Guides](docs/README.md) · [Reference](https://mvrahden.github.io/go-test/reference/) · [VS Code](vscode-gotest/README.md)

## What should a parser keep?

Split `query=a=b` on the first equals sign. Two named checks tell you exactly which half of the result broke.

```text
Settings — 2 passed (<1ms)
  Parse (<1ms)
    when the value contains an equals sign
      ✓ reads the key
      ✓ keeps the complete value
```

## Run your first suite

Start in an empty directory with Go 1.26 or newer. [Adding a suite to an existing project?](docs/getting-started.md#install)

```sh
go mod init example.com/settings
go get -tool github.com/mvrahden/go-test/cmd/gotest@latest
```

<details>
<summary>Copy the complete suite into <code>settings_test.go</code></summary>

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

</details>

```sh
go tool gotest spec ./...
```

Change the expected value from `"a=b"` to `"a"` and rerun. Only **keeps the complete value** should fail.

gotest generates the suite harness for each run. Keep `go test ./...` for ordinary tests and use `go tool gotest ./...` for suites. Selected suites run even when compilation is cached.

## What can a passing run hide?

In the [cart demo](examples/cart/README.md), deleting the total price check leaves **20 tests passing across four suites**. gotest flags the test that made zero assertions. A second edit still makes one assertion but accepts a total of zero. The audit points you to the change. You decide whether the new rule is right.

![All 20 cart tests pass across four suites. The deleted total check goes from one assertion to zero. A looser comparison still makes one assertion.](docs/images/cart-review.png)

Run the demo from the root of a local clone with Git and a POSIX shell. It edits a temporary copy.

```sh
sh examples/cart/review.sh
```

Use [suite review](docs/suite-review.md) to compare a refactor, whether a developer or a coding agent wrote it. The default audit is advisory.

## Take it into a project

- [Share a server across packages](examples/sharedfixture/README.md) with a fixture and a client per suite.
- [Preview a migration from testify](https://mvrahden.github.io/go-test/blog/testify-migration-guide/) on one package.
- [Run suites on GitHub Actions](docs/github-action.md) or [review a change in VS Code](vscode-gotest/README.md).
- [Teach a coding agent the suite conventions](docs/coding-agents.md) and review the checks it edits.

[API](https://pkg.go.dev/github.com/mvrahden/go-test/pkg/gotest) · [Examples](examples/) · [Release notes](https://github.com/mvrahden/go-test/releases) · [MIT license](LICENSE)

[![Tests](https://github.com/mvrahden/go-test/actions/workflows/test.yml/badge.svg?branch=main)](https://github.com/mvrahden/go-test/actions/workflows/test.yml?query=branch%3Amain) [![Quality](https://github.com/mvrahden/go-test/actions/workflows/quality.yml/badge.svg?branch=main)](https://github.com/mvrahden/go-test/actions/workflows/quality.yml?query=branch%3Amain) [![Coverage](https://raw.githubusercontent.com/mvrahden/go-test/ci/badges/coverage.svg)](https://github.com/mvrahden/go-test/actions/workflows/test.yml?query=branch%3Amain)
