# gotest for VS Code

![The Change panel flags a missing case and offers a rerun. Stylized preview.](static/review.png)

**See what a passing run missed.** Review the change, open the relevant test and rerun its method in VS Code.

## Install

Open a module that uses [gotest](https://github.com/mvrahden/go-test). The extension follows the CLI version your module selects.

```sh
code --install-extension mvrahden.gotest
```

[Marketplace](https://marketplace.visualstudio.com/items?itemName=mvrahden.gotest) · [Open VSX](https://open-vsx.org/extension/mvrahden/gotest) · [First Go suite](https://mvrahden.github.io/go-test/start/)

Use VS Code 1.123+, Go 1.26+ and [gotest CLI v1.43.0 or newer](docs/reference.md#requirements). Install [Delve](https://github.com/go-delve/delve) for debugging.

## Find the missing case

A shipping suite passed on both revisions. On the branch, it stopped testing parcels weighing exactly 1001 grams, the first weight in the next price band.

This walkthrough uses development builds of the extension, CLI and runtime with automatic baseline support.

1. In **Testing**, run all suites on the clean base commit. Make your edit in the same checkout and run them again.
2. Open **Go Test: Show Panel (Change)** from the Command Palette.
3. Expand **Observed case changes**. The missing row is `TestShippingFees/1001g`. Use **Rerun** to run its method after restoring the case.

![VS Code screenshot of the sample shipping project. The Change view shows eight passing cases on the base, seven in the working version and the missing 1001g row.](static/observed-row.png)

If your files have changed since the run, choose **Test this change**. If the base run is missing, you can still inspect source edits. [How comparison works](https://github.com/mvrahden/go-test/blob/main/docs/suite-review.md)

## Run or debug one test

Open **Testing**, expand a package and choose **Run** next to a suite or method. Set a breakpoint and choose **Debug** to inspect a failure. The **Now** tab shows the latest results. **Runs** lets you revisit an earlier run.

Use **Go Test: Run Changed Packages** to limit the next run to changed packages. For continuous feedback, select **Go Test: Start Watch**.

## More workflows

- Open [**Scenarios**](docs/workflows.md#scenarios) to follow a failed OpenSpec clause to the test that covers it.
- Run a suite with [coverage](docs/workflows.md#coverage) to inspect the executed lines in the editor.
- Explore the [panel](docs/workflows.md#the-panel), [command list](docs/reference.md#commands) or [settings](docs/reference.md#settings) for the full reference.

[Project](https://github.com/mvrahden/go-test) · [Report an issue](https://github.com/mvrahden/go-test/issues) · [MIT license](https://github.com/mvrahden/go-test/blob/main/LICENSE)
