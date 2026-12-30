---
title: "What should a behavior name tell you?"
date: 2026-07-13
description: "Read a money transfer test as a reviewer. Which two promises does it make, and what happens to the balances after a rejection?"
desk: "Engineering"
topic: "Writing tests"
tags: ["Philosophy"]
keywords: ["bdd golang", "go bdd framework", "ginkgo alternative", "behavior driven development go"]
---

A payment fails. What should happen to the order?

A test named `TestPaymentError` gives you the topic. A report that says “when the payment fails, the order stays open” gives you a decision someone on the team can disagree with. That disagreement is useful before you write the assertion.

## One operation, two promises

Consider a transfer of 200 units from an account that starts with 300. Here is an excerpt from the [ledger example](https://github.com/mvrahden/go-test/tree/main/examples/sharedfixture), with timing removed.

```text
Transfers
  Move
    when the source holds enough
      ✓ takes the amount from the source
      ✓ gives it to the target
    when the source holds too little
      ✓ returns ErrInsufficient
```

Read the successful case as a reviewer. A bug that debits the source and forgets to credit the target breaks the second promise. A single check on the source balance would miss it. The two labels give the reviewer a place to look for both checks.

## Ask what the report leaves out

The failure case names an error. It says nothing about either balance. If the product requires both accounts to stay unchanged after a rejected transfer, look for those assertions in the test. A correct error value alone cannot settle the question.

This is where behavior-driven development earns the extra words. Ask the person defining the transfer, “Can the service charge a fee on rejection?” The answer decides which examples to add and what balances to expect.

## Choose a useful boundary

Keep one operation in a method when multiple checks describe its result. The ledger executes the transfer once, then checks two balances inside separate `It` blocks. Moving the transfer into each block would perform it twice.

Give an independent scenario a fresh setup. In gotest, `BeforeEach` runs for a method. Two `When` blocks in one method can still see the same data. The [ledger suite](https://github.com/mvrahden/go-test/blob/main/examples/sharedfixture/transfers/suite_test.go) uses distinct account IDs.

## Check the labels against the code

An accurate name can outlive its assertion. In the [cart experiment]({{< ref "/blog/review-a-passing-change" >}}), “sums the total across items” still appears after its price check disappears. Read the report for the intent and inspect the assertion for the evidence.

For syntax and nesting, see [readable Go subtests]({{< ref "/blog/readable-tests-with-bdd" >}}). For projects that keep requirements in OpenSpec, [scenario verification](https://github.com/mvrahden/go-test/blob/main/docs/specification.md#scenarios-from-openspec) links written clauses to those labels.
