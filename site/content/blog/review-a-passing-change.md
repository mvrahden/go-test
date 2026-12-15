---
title: "Two weaker Go tests, twenty passes"
date: 2026-12-14
description: "Remove a cart price check, loosen another, and run gotest audit. See which change it flags and which one still needs a reviewer."
desk: "Guides"
topic: "Change review"
floor: 1
short: "Two checks get weaker, every test passes. Find both."
tags: ["Review", "CI"]
---

An apple costs $1.50. A loaf of bread costs $3. After a refactor, the cart still has a passing test named “sums the total across items.” Open the diff and the entire body of that check is gone.

The same patch changes a second test. Two apples used to cost exactly $3. Now any nonnegative total will do. If checkout charges nothing, both tests will pass.

## Run the experiment

With Git, Go 1.26+ and a POSIX shell, try the [cart example](https://github.com/mvrahden/go-test/tree/main/examples/cart). You can leave your own module untouched.

```sh
git clone --depth=1 https://github.com/mvrahden/go-test.git
cd go-test
sh examples/cart/review.sh
```

The [script](https://github.com/mvrahden/go-test/blob/main/examples/cart/review.sh) works in a temporary local clone. It runs the original suites, prints their behavior names, makes both edits and shows the diff. The second run reports

```text
tests: 20 passed, 0 failed, 0 skipped, 0 not run, 1 vacuous
```

**Vacuous** means a test passed without making an assertion. The name still promises to check the total. The body does nothing. A suite run with `--ci` would fail here.

## Read the two changes separately

The script runs `go run ./cmd/gotest audit --base=HEAD --run ./examples/cart/`. The audit compares the edited suites with the last commit and runs the changed tests. Look for these two entries, shortened here.

```text
changed    vacuous   … sums the total across items
changed    pass 1    … calculates the line total
```

The audit reports **one weakening**. The first test went from one assertion to zero. The second still makes one assertion. Only the diff tells you that the new comparison accepts a free cart.

The default audit can report findings and exit successfully. Use `--fail-on` to choose which findings should block a change. Even then, read the changed comparisons before approving.

## When no test notices the bug

A test can also be too far away from a bug to see it. Here delivery is free from 50, and the tests try 10 and 80. Move the limit to plant a bug.

{{< limit >}}

`gotest audit --mutate` does this to the lines a change touched and reports the bugs no test caught. It is experimental.

{{< evidence "survived-audit" "go tool gotest audit --base=HEAD --mutate ./shipping" "^mutation" "survived   " >}}

The test that is missing tries exactly 50.

## Reviewing your own changes

In a module with gotest suites, run `go tool gotest audit --base=HEAD --run` before committing a patch. For a branch review, choose the commit where the branch diverged. The audit covers gotest suites. Keep running `go test ./...` for ordinary Go tests.

If a [coding agent]({{< ref "/blog/teach-your-coding-agent-gotest" >}}) wrote the patch, ask it to explain each changed expectation in terms of the requirement. In this example, ask what price the customer should pay. That question catches the second edit.
