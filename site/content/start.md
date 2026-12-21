---
title: "Get started"
description: "Write a Go test suite, run it and see it fail, in about five minutes. Then add gotest to a module you already have."
lead: "Write one suite, run it, then break it on purpose. You need Go 1.26 or newer and about five minutes."
page: start
---

Working in a module that already has tests? From the module root, run only the `go get` command in step 1, then continue with step 2. Read [add it to your own module](#add-it-to-your-own-module) before you commit.

<a id="1-create-a-module"></a><a id="try-it-without-changing-your-project"></a>

## 1. Add the tool

```sh
mkdir gotest-demo && cd gotest-demo
go mod init example.com/gotest-demo
go get -tool github.com/mvrahden/go-test/cmd/gotest@latest
```

This pins gotest in `go.mod`, so everybody who checks out the module runs the same version. There is no global binary to install.

<a id="2-add-a-suite"></a>

## 2. Write a suite

Save this as `settings_test.go`.

{{< evidence-source "settings/settings_test.go" "package settings" >}}

The struct's name ends in `TestSuite`, so it is a suite. Its method starts with `Test`, so it is a test. `When` names a condition and `It` names what should be true under it. Both are optional.

<a id="3-read-the-result"></a>

## 3. Run it

```sh
go tool gotest spec ./...
```

{{< evidence "settings" "What it prints" "^Settings" "^  Parse" "when the" "✓" "^1 suite" >}}

`spec` runs the suites and prints them as sentences. `go tool gotest ./...` runs the same suites and prints what `go test` would.

## 4. Break it

Change the last expectation from `"a=b"` to `"a"` and run the command again. One of the two lines turns into a failure and the other still passes:

{{< evidence "settings-broken" "What it prints" "^    when" "^ {6}[✓✗]" "^ {10}" >}}

Put the `"a=b"` back. That is the whole loop. [Build a suite with setup and fresh state]({{< ref "/blog/zero-to-suite" >}}) when you want to go on.

<a id="install-in-your-own-module"></a><a id="adopt-it-in-an-existing-project"></a><a id="run-both-kinds-of-tests"></a>

## Add it to your own module

```sh
go get -tool github.com/mvrahden/go-test/cmd/gotest@latest
go mod tidy
git diff go.mod
```

Look at the diff before you commit. The command adds indirect requirements and can raise the `go` line of your module. If the module already requires gotest, name that version instead of `@latest`.

From now on there are two commands. A suite needs a harness before `go test` can see it, and `go tool gotest` generates that for each run:

```sh
go test ./...          # ordinary tests
go tool gotest ./...   # suites
```

Put both in CI. A package that holds only suites reports `ok` and `[no tests to run]` under `go test`, so a forgotten second command looks like success. [The CI guide]({{< ref "/blog/gotest-in-ci" >}}) has workflows to copy.

<a id="review-a-patch"></a>

## Choose what to do first

**You have testify suites.** See what would change, without writing anything:

```sh
go tool gotest migrate --dry-run ./...
```

Then [migrate one package]({{< ref "/blog/testify-migration-guide" >}}). A good first candidate is one where tests fail when you run them alone.

**Several packages start the same container.** Write a [shared fixture]({{< ref "/blog/shared-fixtures" >}}). It starts once per run and serves suites in every package.

**You want to keep ordinary tests.** Use the [assertions](../reference/#assertions) in any `func TestX(t *testing.T)`. They need no runner.

**A coding agent writes your tests.** Install the [skill for your pinned version]({{< ref "/blog/teach-your-coding-agent-gotest" >}}), so it stops writing testify from memory.

**You are still deciding.** [Compare gotest with what you use now](../compare/), costs included.

## When something looks wrong

| You see | It means |
|---|---|
| `[no tests to run]` | You ran `go test` on a package of suites without their generated harness. Run `go tool gotest`. In a package that also has ordinary tests, `go test` says a plain `ok` and skips the suites without a word. |
| `is not a test suite (its name must end in TestSuite)` | The struct has gotest tests but the wrong name. Rename it. |
| `passed without an assertion` | A test ran and checked nothing. Assert something, or state how it checks with `t.AssertsBy`. |
| Your editor shows no run button | Only the [VS Code extension]({{< ref "/blog/your-editor-knows-your-tests" >}}) finds suites. Use the command line or [generate the test functions](../reference/#cli). |
