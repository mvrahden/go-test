---
title: "Review changed tests in VS Code"
date: 2026-07-23
description: "Review changed Go suites, debug failures and follow written scenarios to their tests in the gotest VS Code panel."
desk: "Guides"
topic: "Change review"
floor: 4
short: "Run, debug and compare suites from the VS Code panel."
tags: ["Tooling"]
keywords: ["go test vscode extension", "vscode go test explorer", "gotest vscode"]
---

A branch removes a cart test and extends a timeout. The remaining tests pass. Before approving, you want to open the removed test, check why the timeout changed and find out whether the results even cover the latest edit.

## Open the comparison

Install [gotest for VS Code](https://marketplace.visualstudio.com/items?itemName=mvrahden.gotest) and open a workspace that already uses gotest suites. The extension follows the module’s CLI pin. Check the [requirements](https://github.com/mvrahden/go-test/blob/main/vscode-gotest/docs/reference.md#requirements) if the panel is missing.

Run **Go Test: Show Panel (Change)** from the command palette. Check the base revision. Open **Diff** on a removal and look for the behavior in the remaining tests. If the check moved, verify its new location before accepting the change.

Use **Test this change** when the panel has no matching run. A comparison can identify a removed test from source alone. It takes a run to see which assertions executed.

## Find a missing case

A shipping test covers both sides of a price boundary. Eight cases passed on the base commit. Seven pass on the branch. Which weight disappeared?

The screenshot uses development builds of the CLI, runtime and extension with automatic baseline support. Run all suites on the clean base commit and again after your edit in the same checkout.

[![The Change panel shows the missing TestShippingFees/1001g row under Observed case changes.](../../images/observed-row.png)](../../images/observed-row.png)

Expand **Observed case changes**. The first parcel in the new price band, `1001g`, never ran. Check whether it moved or was renamed. If it was removed by mistake, restore it in the test and choose **Rerun** to run its method. A rerun alone cannot bring back a deleted case.

## Debug the current failure

Open **Now** for the newest results. Jump to the failing behavior, set a breakpoint and debug its method in Test Explorer with Delve. With watch mode enabled, saving a fix reruns affected packages. Check the freshness notice after editing files or switching branches.

**Runs** keeps the history. A plain text CLI run can appear there without supplying a behavior tree to Now. Use a recorded event stream when you need the details of a terminal run.

## Follow a written requirement

In a project with OpenSpec scenarios, open **Scenarios**. A failed payment might be expected to leave the order open. Open the clause and its matching test side by side. A failing assertion, an ambiguous match and a missing test each call for a different fix.

See the [panel walkthrough](https://github.com/mvrahden/go-test/blob/main/vscode-gotest/docs/workflows.md#the-panel) or [try a passing change in the terminal]({{< ref "/blog/review-a-passing-change" >}}).
