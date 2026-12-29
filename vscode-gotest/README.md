# gotest for VS Code

<p align="center">
  <img src="https://raw.githubusercontent.com/mvrahden/go-test/main/site/static/gopher-vscode.png" alt="gotest for VS Code: run, debug and review your suites. The gotest gopher presses the Run Tests button in its control room." width="720" />
</p>

Run and debug [gotest](https://github.com/mvrahden/go-test) suites and inspect changes to the tests themselves. The extension follows the CLI version pinned by your Go module.

[Install and run](#getting-started) · [Panel guide](#the-panel) · [Commands](#commands) · [Settings](#settings)

## Review a change

A branch removes a cart test and extends a timeout. The remaining tests pass. Use **Go Test: Show Panel (Change)** to compare the branch with its base, open the removed test in **Diff** and check whether another test covers the same behavior.

Choose **Test this change** if the last run predates your edits. A changed assertion count can flag a missing check. Read the diff to see whether a new comparison also accepts invalid values.

![Change panel with a removed cart test and a changed time budget](static/change.png)

For projects with OpenSpec scenarios, **Scenarios** connects written expectations to suite results. Jump from a failed clause to its test or specification.

![Scenarios panel showing a failed payment example](static/scenarios.png)

*Both screenshots show the extension webview with sample data.*

Use **Now** for current failures and **Runs** for earlier results. Test Explorer, CodeLens, coverage and watch mode let you investigate a failure without leaving the editor.

New to suites? [Try a passing change that loses a check](https://github.com/mvrahden/go-test/tree/main/examples/cart) before adding gotest to your module. Continue running ordinary Go tests with the Go extension or `go test`.

## Getting started

### Prerequisites

- **Go** (1.26+)
- **VS Code** (1.123+)
- **[Delve](https://github.com/go-delve/delve)** (for debugging only)

The extension invokes the gotest CLI automatically — no separate install needed.
It runs the CLI your `go.mod` selects: `go tool` when the tool directive is declared, otherwise `go run` at the pinned version.
The CLI must be **v1.43.0 or newer**. A release candidate or a commit before that release (`v1.43.0-rc.1`, `v1.42.1-0.<time>-<commit>`) is older than it; a commit after it (`v1.43.1-0.<time>-<commit>`) is newer. A binary or a `go.mod` pin is checked at activation; a CLI reached through `go run` or `go tool` is checked from the `version` that opens every document it writes, so an older one is refused at discovery rather than trusted.

### Install

Search **"gotest"** in the Extensions panel, or install from the command line:

```
code --install-extension mvrahden.gotest
```

Also available on [Open VSX](https://open-vsx.org/extension/mvrahden/gotest) for VS Code forks.

### First run

1. Open a Go project that uses [gotest](https://github.com/mvrahden/go-test) suites.
2. The extension discovers test suites automatically on activation.
3. Open the **Testing** sidebar to see your suites organized by package.
4. Click the **Run** or **Debug** button next to any suite or method.

The extension works in a workspace folder only when a go.mod there uses gotest: the module is gotest itself, or it declares the CLI as a tool, replaces the module, or requires it directly (a require marked `// indirect` alone does not count). With a go.work in the folder, its use modules are read instead of the folder's go.mod, and one such module is enough. Elsewhere the extension discovers nothing, runs no CLI, writes no git setting and shows no panel button.
A change to go.mod or go.work is followed within a second: the CLI is resolved again and the folder rediscovered, so an upgrade, a new tool directive or a first require shows without a reload.

## Features

### Test Explorer

Tests appear in a structured tree: **Package > Suite > Method > Subtest**.
Run or debug at any level — a single method, an entire suite, or all tests in a package.
Multi-select is fully supported.
Test results persist across sessions, so you see pass/fail state immediately after reopening the editor.
The tree itself is restored from disk on startup, so suites are browsable straight away instead of waiting for the Go toolchain to finish discovery.
A run the CLI failed is never green: when it exits non-zero and no test or package carries a failing verdict, the packages (for a fuzz or bench run, the selected targets) are marked errored with what the CLI said and its exit code.
A test that started and got no verdict because its process died — a test timeout, a panic on a goroutine — is marked errored with what it printed, and its package's message names it. The panel shows such a test as NOT RUN until the CLI reports it otherwise.
When a Go file of a package changes, the verdicts shown for that package are marked outdated (VS Code dims them) until it runs again. Packages that import the changed one are not marked here: the extension does not know the import graph. The panel asks the CLI instead, which does (see *Stale verdicts* below).
**Live results**: test runs, coverage runs and Run Changed have the CLI write each suite's events as they happen (`GOTEST_LIVE=1`), so each test's result shows when it finishes, not when its suite's process ends. `gotest.liveResults` turns this off per folder; a CLI that predates it ignores the variable. Watch mode streams each cycle as before.
The **Run Changed** profile (and **Go Test: Run Changed Packages**) runs `gotest --changed` in a folder: only the packages whose source or `testdata` changed since the last run record, and those that failed or never ran. From gotest v1.44 it also runs those whose tests read an environment variable or a file in the module that changed, start a program or bind a shared fixture; older versions do not notice these. Its run is named *changed packages only*, its output says how many packages it ran and how many it left out, and a package it left out keeps the verdict it had; it is not a full run.

### CodeLens

**Run** and **Debug** buttons appear inline above every suite and test method in `_test.go` files.
Click to execute immediately.
An **↻ Update Snapshots** lens additionally appears above methods that call `MatchSnapshot` (and their suite), re-running them with `--update-snapshots`.
Benchmark methods get **Bench**, **5×**, and a persistent result annotation (see [Benchmarks](#benchmarks)); fuzz methods get **Fuzz** and **Debug Seeds** (see [Fuzzing](#fuzzing)).

Package-level and file-level actions appear on the `package` declaration line:

- **Run Package** — run all suites in the package
- **Run File** — run all suites defined in the current file (shown when the file contains multiple suites)

### Coverage

Use the **Coverage** run profile in Test Explorer to run tests with `go test -coverprofile`.
Results appear as native VS Code coverage gutters.
Coverage data persists across sessions and accumulates across packages.
Source file edits automatically invalidate stale coverage for the affected package.

Copy a tabular coverage summary to the clipboard via the **Go Test: Copy Coverage Summary** command.

### Watch mode

Start continuous testing with **Go Test: Start Watch**.
The extension spawns a `gotest watch` process that re-runs tests on file changes.
Results stream into Test Explorer in real-time; each cycle's run ends, and the panel's Now tab refreshes, when the CLI reports the cycle over.
A watch cycle the CLI failed for a reason no test carries (a shared fixture that did not tear down) marks the packages the cycle reported as errored and says why in the run's output; a watch process that dies during a cycle ends that cycle the same way.
A status bar item shows active watcher count and lets you stop all watchers with a click.

### The panel

**Go Test: Show Panel (Now)** opens the panel; **(Change)**, **(Scenarios)** and **(Runs)** open it on those tabs. It has four tabs, each with one primary action and the rest under **More actions** (⋯):

- **Now** — what the newest verdicts say of the working tree. Primary: **Run changed packages**
- **Change** — what the working tree did to the tests against a base. Primary: **Test this change**
- **Scenarios** — which written scenarios hold on the working tree. Primary: **Run scenario tests**
- **Runs** — the folder's run records, and what runs now. Primary: **Import a CI run**

A tab's label carries a count when it needs attention: Now the failures, Change the open decisions, Scenarios those failing or matched unclearly.

Every tab follows what happens to the folder, whichever tab is on show:

- **A run from this editor** — Now takes its verdicts as it ends; Change, Scenarios and Runs read again
- **A run from a terminal, an agent or another window** — the extension watches the folder's run records from the start, so Runs lists it as it is written and Change takes it when it is the newest that matches the files. Now, and Scenarios with it, take its verdicts in from the stream its record keeps, merged as an editor run's are: a run narrowed with `-run` replaces the tests it reports and leaves the package's others. The CLI keeps that stream for an agent's run, a `-json` run, `spec` and `summary` since v1.43.0, and for any run given `--events-file`. A plain text run writes no stream: it is listed in Runs only, as is a run of an older CLI and a stream over 64 MB. On opening a folder, the records newer than the newest run Now keeps are taken in; with nothing kept, none
- **Edits** — once a burst of changes to Go files, `go.mod`/`go.work` or testdata settles, Now marks what went out of date, Change compares again, Scenarios asks again and Runs reads what its records say of the files now
- **A branch switched, a commit made** — the branch on show, the base and the records' commit are read again
- **A run chosen or dropped in Runs**, or a newer run that matches the files — Change compares again with it
- **By hand** — each tab has a refresh under **More actions**

While the panel is hidden nothing is fetched; what changed meanwhile is fetched when it is seen again. Switching tabs is immediate: each tab shows what it last had, with a small *Updating…* mark while the extension fetches newer. The panel reopens on the tab it was left on, with the packages that were open, the search and the scroll of each tab. Its page is set once; after that the extension sends each tab small updates, a package's rows only when it is opened and a test's whole output only when asked, and nothing while the panel is hidden.

The tabs share their parts. A row that opens has an arrow at its left and opens at a click anywhere on it, whether it is a package in Now, a capability in Scenarios or a line such as *3 accepted* in Change; an open package or capability stays at the top while its rows scroll. A row's actions are icons at its right end, shown while it is hovered or focused, each named in its tooltip. A card's actions are words: a button for what runs something, links for what goes somewhere.

### Now

The verdicts of everything that ran, newest first where it matters.

- **The context** — the branch and commit, whether the verdicts on show still belong to the tree, and one sentence on the run they come from: when it finished, who started it (this editor, an agent, a terminal, an imported file) and how `--changed` narrowed it
- **Filters** — **Failed**, **Out of date**, **No assertion**, **Not run**, **Skipped** and **Passed**, each with its count, the two whose words need it saying what they mean on hover; pressing one or more narrows the rows below to those, and **Copy as Markdown** hides the statuses the filters leave out (the CLI's `--hide`)
- **Needs attention** — a card per failed behavior (and per package that failed outside any test), out-of-date package and behavior that passed without an assertion: where it sits, its name, the failure's first lines and the `file:line` it names, and **Rerun**, **Debug**, **Open test** and **Full output**. When the folder's run records say how the failed test did on other runs of the same inputs, the card says so: *Passed in 4 of 6 other runs on this same tree. Likely flaky.* Packages without suites are counted in one line
- **All behaviors** — a tree of the packages' directories, per module (a second module, such as `examples`, is a directory of its own), a chain of directories holding one directory each shown as one row (`gotest/internal`), and each package named from the directory above it. Directories and packages carry their counts; within a directory the ones holding a failed or out-of-date package come first, the rest follow in path order. Directories start open, packages closed. A package opens to its suites, one line each with its counts; a suite opens to its whole outline at once: its methods (each can be closed), its Whens as headings and its Its, each with its status as a word (*pass*, *FAIL*, *skip*, *not run*), the CLI's marks (*SKIPPED* with its reason, *MORE AT RUN TIME* for a method that names behaviors only while running, *NO ASSERTION* for a pass that asserted nothing, *ASSERTS BY*, assertions, *RUN 2 OF 2*, *FUZZ · n seeds*, *EXTERNAL PKG* where a package has suites in both its test packages) and its time. A failed row shows what it printed, its `file:line` tokens opening the source
- **Gestures** — a click on a row opens or closes it, one level; **Alt**-click opens everything below a directory or package, or closes it again (closing leaves the row open at its own rows). Each row's actions sit at its right end while it is hovered or focused: *Open everything below* (directory, package), *Copy as Markdown* (directory, package, suite, method), *Run*, *Debug* and *Open source* (suite and below). Right-click, **Shift+F10** or the menu key shows the same actions as a menu, with *Close everything below* on an open suite
- **Keyboard** — the list is one tab stop. **↑**/**↓** move over the rows that show, **Home**/**End** to the first and last; **→** opens a row or goes to its first row, **←** closes it or goes to its parent; **Shift+→**/**Shift+←** open or close everything below; **Enter** opens a row, or a behavior's source; **Ctrl+C** (**⌘C**) copies the focused branch as Markdown when no text is selected
- **Copy as Markdown** — of a directory, a package, a suite or a method, besides the whole list under **More actions**. The CLI writes it (`gotest spec --format=md`): for a directory or package from a stream holding those packages only and from their own source, for a suite or method that one row (`--only`); the filters and the search narrow it as they narrow the whole list. A line at the panel's foot says what was copied, how many behaviors, and that filters apply when a filter or the search narrowed it
- **Pinned rows** — while a package's rows scroll, its row stays at the top of the panel, and the open suite's row under it
- **Open the whole list to** — **Packages**, **Suites** or **Behaviors** opens the whole list to that level once; rows opened or closed afterwards stay as they are put. A package's rows load when it scrolls into view or is opened, so a deep look at a large tree asks only for what is on screen
- **Show in list** — on a card, opens the way to its behavior's row (loading its package's rows if they are not here yet), scrolls it into view and focuses it. **Go Test: Show in Panel** in the Test Explorer's context menu does the same for the item clicked, opening the panel on Now when it is closed
- **Search** — opens what it finds: the matching behaviors, with their package, suite, method and When above them, drawn as the list draws them and with its actions, the rest hidden. A suite or When that matches brings all of its rows. The answer is bounded (the first 300 rows, at most 150 KB) and says how many matches there are in all; clearing the search returns the list as it was. The filters narrow what a search finds too
- The rows opened, the focused row, the search and each tab's scroll are kept across a reload
- **The newest verdict of everything that ran** — every package the panel has seen stays, each test with the verdict of the newest run that reported it, whichever of a run, a coverage run or a watch cycle that was; rerunning one method leaves its siblings as they were. A suite or method that was deleted or renamed leaves at the next discovery of its package
- **The specification under the runs** — the CLI lays a folder's runs over what its source declares (`gotest spec --declared`), so a behavior no run reported is *not run*, and a folder nothing ran in shows its packages as *declared, not run yet*
- **Out-of-date results** — after a render, and once a burst of edits to Go files, `go.mod`/`go.work` or testdata settles, the panel asks the folder's CLI which verdicts still belong to the tree (`gotest spec --check-fresh`, by input hash, importers included). A package whose source or `testdata` changed since its run is marked *out of date*, it gets a card, and the context counts them; a package whose run recorded no hash *may be out of date*. A CLI without run records (before v1.42.0) marks nothing
- **A run in progress** — its packages' rows count what its events said so far and its failures appear as cards at once, without rendering through the CLI; the run's end renders once, through the CLI, and replaces them
- **More actions** — **Run all tests**, **Rerun failed** (the narrowest failed rows; a behavior the Test Explorer does not list runs as its method), then **Refresh**, **Copy as Markdown** (what the tab shows, the search as the CLI's `--match`) and **Clear results**
- **A render that failed** — the tab keeps what it showed and says so at its top, with the reason and **Retry**
- **Saved runs** — **Go Test: Open Saved Test Results (go test -json)…**, or **Open results** on a record in Runs, shows a `go test -json` stream as a source of its own beside the workspace's runs (a picker in the context), and replays it into the Test Explorer as a run named `Imported: <file>`

### Change

With a CLI that supports [automatic baselines](../docs/suite-review.md#review-the-latest-run), the Change tab compares your head run with a compatible local run at the selected base commit. It shows the revision used or explains why a comparison is unavailable. Use **Disable automatic baseline** to opt out for this folder in the current session.

**Choose base run…** overrides discovery with a saved event stream or a compact `.baseline` file. **Remove base run** resumes automatic selection. Choose the head run in **Runs**. The review links to the helper diff, relevant scenarios and a rerun where available. **Full audit** opens the exact JSON behind the view. Expand the case lists to inspect individual missing names and assertion counts. These observations need no acceptance and do not affect the decision badge.

The audit of a change: what the working tree did to the tests against a base, as `gotest audit --base=<ref> --format=json` reports it. The extension lays the document out and judges nothing itself; the terminal (`gotest audit`) and a pull request (`--format=md`) show the same facts.

- **The context** — the branch, **compared with** the base (by default the merge-base of `HEAD` with the remote default branch; the button picks another: the merge-base again, a branch or tag, or any ref typed in, kept per folder), and the evidence in use: the runs chosen in Runs, else the newest run record whose packages all match the tree, passed as `--evidence=<events file>`. When that run kept a coverage profile, it goes too (`--coverage=<profile>`), and the sentence says its coverage is used. Without a run it says plainly that nothing has been tested yet and offers **Test this change**
- **The sentence** — how many changes need your decision, how many more are routine, the behaviors added, removed and changed, and how the judged behaviors fared
- **Decisions** — every weakening that is not routine, and every evidence row the document says needs a decision: its kind, subject, fact and place, **Diff** (the file as the base had it beside the working tree's; an evidence row opens where the head declares it) and **Accept**. The first six show; the rest are counted by kind behind **Show all**
- **Routine, accept as a group** — new AssertsBy declarations, new nolint comments that give a reason, and nolint comments that only changed their reason, each a group with **Review** and **Accept all**. Which findings are routine is one table in `src/changeView.ts`
- **Accept** — a note for yourself, kept per finding in the workspace's state, never sent anywhere, and forgotten when the head commit changes
- **Behaviors by package** — a row per package with its added, removed and changed counts; opened, its behaviors with their marks, and at a row's right *Run* where the head has the test and *Open source* where it is declared
- **Changed lines no test ran** — with a coverage profile in use, how many of the changed production lines no test executed, then per file its line ranges, each opening the file at those lines, and **Open**; a row counts the changed files the run did not cover (their packages did not run in it) and offers **Test this change**. Without a profile the section says so in one line, with the same offer. A run from this editor keeps its profile beside its events file in the extension's storage (`<run>.cover.out`) while `gotest.coverOnRun` is on, and loses it with that file: the newest 50, none older than 30 days. Per-file percentages and gutters stay in VS Code's Test Coverage view
- **Information, not compared, notes** — the document's other lists, when it has them
- **Test this change** — `gotest audit --run`: the CLI runs the packages of the changed behaviors, with coverage of the changed production packages, and takes that run as evidence. **Stop** sends the stop to the CLI's standard input, the run's fixtures are torn down, and the document it still writes shows the run as stopped. **Compare again, without a test run** (More actions) is the fast audit
- **An older CLI** — before it audits, the tab asks the folder's CLI what it can do (`gotest version --json`); one without `audit` gets the `go get` that upgrades to v1.42.0, with **Upgrade** when `go.mod` pins the CLI; one that writes a newer schema asks for a newer extension

### Scenarios

The scenarios a repository writes in `specs/` or `openspec/specs/`, bound to its suites by text, as `gotest scenarios --format=json` reports them ([Scenarios from OpenSpec](https://github.com/mvrahden/go-test#scenarios-from-openspec)). The CLI binds and judges; the extension lays the document out and judges nothing itself. The verdicts are the newest ones the Now tab keeps, piped to the CLI with `--check-fresh`, so a clause and its behavior read the same in both tabs, and a scenario whose tests changed since their run is *out of date*.

- **The sentence** — how many scenarios fail or are matched unclearly, and whether the verdicts come from the Now tab or from source alone
- **Filters** — each with its count and, on hover, what its status means: **Failing**, **Unclear match** (the CLI's *ambiguous*: a clause matches more than one test, or one test several clauses), **No test** (*unbound*), **Not in this build** (*unbound*, with its test in a file this build leaves out), **Out of date** (*stale*), **No assertion** (*vacuous*), **Not run** and **Verified**; pressing one or more narrows the cards and the capabilities to those
- **Needs attention** — a card per scenario that is failing, matched unclearly, without a test or with its test outside this build, the first six: its capability and requirement, its title, each GIVEN, WHEN, THEN and AND as written with a mark for what its behavior did, the CLI's reason when it gives one, and **Run**, **Open spec**, **Open test** and **Show in Now**. The rest are counted by status
- **Capabilities** — a row per spec with its requirements and its scenarios counted by status, those with something to look at first. A capability's scenarios load when it is opened, each requirement a line above its own, each status a word (*FAILING*, *unclear match*, *no test*, *out of date*, *no assertion*, *not run*, *verified*). A scenario opens to its GIVEN, WHEN, THEN and AND, a failing one by itself, and stays as it was left while the tab redraws
- **Not in this build** — a scenario whose test sits behind a build tag, for another platform or behind a flag such as `-race` says what the build lacks (*behind rehearsal, Linux only*) and opens the test with **Open test**. It offers no **Run**: reading the file runs nothing, so a tag that keeps tests away from a cluster still does. To work with a tag's tests, set `gotest.buildTags`; runs then take them in too
- **Open spec** — on a scenario's row or a card, opens the spec at the scenario
- **Open test** — on a clause, a scenario's row or a card, opens the file where the behavior is declared, at its line
- **Show in Now** — on a clause, a scenario's row or a card, reveals the behavior's row in the Now tab, as **Go Test: Show in Panel** does, through the Test Explorer item discovery holds at that line; a place discovery does not know opens the file at the line instead
- **Run scenario tests** — runs the packages that hold a bound behavior, the way **Run all tests** runs, so the verdicts land in Now and Scenarios alike. While a run is on its way the tab shows it, with **Stop**, as the Runs tab does, and the button stays off until it ends. It is also off while nothing is bound
- **When it asks again** — after a run ends, whoever made it, and once a burst of edits to Go files, `go.mod`, testdata, a `spec.md` or `.gotest.yml` settles, while the panel is on show; never while a run from this editor is in progress. **Refresh** under More actions asks at once. A folder without spec files says so with a link to how scenarios are written, and is asked again only when a `spec.md` or `.gotest.yml` changes
- **An older CLI** — one without `scenarios`, or whose document cannot mark a scenario stale, gets the `go get` that upgrades to v1.43.0, with **Upgrade** when `go.mod` pins the CLI; one that writes a newer schema asks for a newer extension
- The opened capabilities, the filters and the scroll are kept across a reload

### Runs

The source indicator describes the files in the checkout. Read the suite scope and local reuse reason below it before relying on a saved result. A filtered run can match every source file it saw. Select historical evidence explicitly to include it in a review.

- **Running now** — each CLI session of this window at the top while it runs: test and coverage runs with their counts so far, `--changed` runs, watchers, bench and fuzz sessions, audits and the `prepare` behind a debug session, with how long ago it started and **Stop**, which stops that session alone the way its own cancel does (a run gets its stop and its fixtures' teardown, then force after `gotest.forceKillTimeout`)
- **The records of the head commit** — a sentence on whether a run still covers the tree, then a card per record, newest first: its time, what it ran in words (*Everything*, packages, *only* a `-run` filter, *Run changed …*), who ran it, its test counts (*no test counts kept* for a run that kept none), its verdict and what it says of the tree now (*95 packages, current*). Consecutive runs of one command, commit and source fold into one card (*6 runs in a row · 4 passed · 2 failed*)
- **On a card** — **Open results** shows the run's events file in Now, **Use in Change** takes it for the Change tab (*Used in Change* marks the run it uses), **Command** reveals the command line
- **Earlier commits** — the records of other commits, folded
- **Import a CI run** — picks an events file (a CI run you downloaded) and keeps its run among the folder's records (`gotest runs --import`)
- Every gotest run leaves a record, from a terminal, an agent or this editor alike, and the list follows them as they are written; the editor's own runs save their stream with `--events-file` under the extension's storage, so they can be opened and used as evidence too. The CLI keeps the newest 50, none longer than 30 days

### Language model tool

The extension contributes the `gotest_audit` tool (`#gotestAudit` in chat) to agents in the editor. It returns the active folder's audit as `gotest audit --format=md` writes it, so an agent reads the document the Change tab shows, through the same one audit per folder. Its input: `base`, a ref to audit against (the folder's chosen base when left out), and `run`, which runs the tests of the changed behaviors as evidence and asks you to confirm first. A CLI without `audit` gets a plain explanation of the release it needs. The tool needs VS Code's language model tools API; an editor without it goes without the tool.

### Lint

Saving a `_test.go` file runs `gotest lint -json` on its package and shows the findings as problems over the code each is about, with the rule as their code: an integrity rule's finding is an error, any other a warning, as `gotest lint -rules -json` tiers them. A finding the CLI can fix offers its fix as a Quick Fix; when the file changed since the lint read it, the fix lints again first. **Go Test: Fix lint findings in package** applies every fix through `gotest lint -fix`, and **Go Test: Lint Workspace** lints each folder. Which rules run is `.gotest.yml`'s `lint.skip`, read by the CLI itself.

### Focus and Exclude

Place your cursor on a suite or method definition and use the **Quick Fix** menu (Ctrl+. / Cmd+.) to:

- **Focus** a test (`F_` prefix) — only focused tests run
- **Exclude** a test (`X_` prefix) — test is skipped
- **Unfocus / Include** — remove the prefix

A status bar warning and inline diagnostics alert you when focused tests exist, preventing CI failures from `gotest --ci`.

### Benchmarks

A benchmark answers with a number, and a number is meaningless in isolation.
Every surface here exists to close the loop between "I changed this code" and
"what happened to the number" — powered by `gotest bench --json`; all
statistics (Welch's t-test significance, deltas, the gate rule) are computed
by the CLI, never re-derived in the extension:

- **▶ Bench** CodeLens on every `Benchmark*` method — runs exactly that
  method (go test's sub-benchmark scoping). **▶ Bench Suite** on the suite
  runs them all; **5×** runs with `-count=5` for a trustworthy mean ± spread.
- **Result annotations** — the last measured numbers render right above the
  method (`1.24µs/op · 480 B/op · 3 allocs/op — 2m ago`) and survive editor
  reloads. Results are keyed per goos/goarch: a number measured on another
  platform is a different number and is never shown on this host.
- **Trend on hover** — hovering a benchmark shows its run-over-run sparkline
  with the endpoints spelled out, from a bounded local history (last 50 runs).
- **Baselines** — *Go Test: Save Bench Baseline* and *Go Test: Compare vs
  Baseline* wrap `--save`/`--against`, defaulting to `bench.baseline` from
  `.gotest.yml`. After a compare, significant deltas render inline
  (`+12.3% vs baseline`); deltas the CLI did not mark significant display
  nothing — the UI never dresses up noise.
- **Gate warnings** — when `bench.gate` is configured and a run breaches it,
  the offending methods get warning diagnostics at their definitions.
- **Test Explorer** — benchmarks appear under their suites with a dedicated
  **Bench** run profile. They never run as part of a normal test run: timing
  numbers taken while tests hammer the machine are noise.
- **Profiling** — *Go Test: Profile Benchmark (CPU/Mem)* runs one benchmark
  with `-cpuprofile`/`-memprofile` and opens `go tool pprof -http` on the
  result.

Benchmarks are deliberate acts: there is no bench-on-save and watch mode
never benchmarks.
Cancelling a bench run stops the CLI through its stdin, as a test run is
stopped; a cancelled run records no numbers.
A benchmark that fails is failed on its item with what it printed. A bench
run that exits non-zero for another reason — a suite's teardown, a gate with
nothing to compare — marks the selected benchmarks errored with the CLI's
words; a breached gate is shown by its diagnostics and leaves the benchmarks
passed.

### Fuzzing

Fuzz methods on suites get their own surfaces, built on the `gotest fuzz` CLI and its exit contract:

- **Fuzz run profile** in the Test Explorer's run dropdown, beside Bench — offered where fuzz targets are selected, it searches every selected target for the `gotest.fuzz.for` budget (the CLI's minute by default): one session per package when all of its targets are selected, one per target otherwise. A target passes with the session line, fails with its new crasher files named, and a cancelled search is skipped, not failed; a session that ends non-zero without a crasher or a failing seed (the CLI could not be built, was killed, refused its arguments) marks its targets errored with the CLI's words. Targets a cancel never reached are skipped.
- **▶ Run** CodeLens on every `Fuzz*` method replays its seeds as an ordinary test run, like a test method's Run.
- **▶ Fuzz** CodeLens on every `Fuzz*` method — pick a budget (30s, 5m, 30m, until stopped, or any Go duration) and the target fuzzes in a cancellable background session with live `execs/sec` progress. Nothing found ends quietly; time exhaustion is not a failure.
- **Crasher notifications** — when the session finds a new crasher, choose **Show Decoded Input** (triage prints the typed Go literal, not corpus bytes), **Promote to Seed** (splices a typed `f.Add(...)` into the fuzz method and reveals the edit), or **Debug Crasher** (replays exactly that corpus entry under the debugger, suite lifecycle included).
- **⚠ Promote N crashers** CodeLens — the crashers the latest fuzz session wrote surface right on the target until promoted; older corpus files are not counted, since promote leaves them in place.
- **Debug Seeds** CodeLens — replay a target's whole seed corpus under the debugger.
- **Test Explorer and the panel** — fuzz targets appear under their suite in both, the panel as a property row beside the suite's examples, marked `FUZZ` with its seed count and counted as fuzz targets in the trailer; running one replays its seeds as ordinary subtests. Searching for *new* inputs is deliberate: the Fuzz run profile or a **▶ Fuzz** CodeLens, never a side effect of an ordinary test run, because fuzzing burns CPU on demand.
- **Suite runs replay seeds** — running a whole suite from the explorer includes its fuzz-seed replay, matching what `gotest ./...` does on the CLI.

Watch mode deliberately never fuzzes: watch is fast, deterministic feedback; fuzzing is a budgeted stochastic search.

### Scaffold

Generate test suite skeletons from existing code:

- **Code action on a type declaration** — "Generate test suite for TypeName"
- **Code action on any Go file** — "Generate test suite for this file"
- **Command palette** — "Go Test: Scaffold Suite" for manual target entry

The generated file opens automatically and discovery refreshes.
The "Generate test suite for …" code actions are offered only in a folder that uses gotest; the palette command works everywhere.

### Copilot Chat skill

The extension ships the `writing-gotest-tests` [agent skill](https://github.com/mvrahden/go-test/tree/main/skills/writing-gotest-tests) to Copilot Chat in workspaces where gotest is active.
Copilot loads it when a chat request is about writing, fixing or migrating gotest suites, so the agent follows gotest's lifecycle, assertion and CLI rules instead of stdlib or testify habits.

### Multi-root workspaces

Fully supported.
Each workspace folder is discovered independently.
Commands resolve the correct workspace folder from the active editor, and file watchers trigger per-folder discovery.
Per-project settings like `cliPath`, `testFlags`, and `buildTags` can be configured per folder via `.vscode/settings.json`.
Projects using `go.work` are also supported.

## Commands

The palette offers these. Commands that act on one test, benchmark or fuzz target (Run, Debug, Run File, Fuzz Target, …) need that target and are reached through CodeLens, the Test Explorer and code actions.

| Command | Description |
|---------|-------------|
| Go Test: Refresh | Re-run test discovery for all workspace folders |
| Go Test: Show Focused Tests | List all focused tests and navigate to them |
| Go Test: Show Panel (Now) | Open the panel on Now: the newest verdicts and what needs attention |
| Go Test: Show Panel (Change) | Open the panel on Change: the audit of the working tree against its base |
| Go Test: Show Panel (Scenarios) | Open the panel on Scenarios: which written scenarios hold on the working tree |
| Go Test: Show Panel (Runs) | Open the panel on Runs: the run records and the sessions running now |
| Go Test: Show in Panel | From the Test Explorer's context menu: the item's row in the Now tab, opened to and focused |
| Go Test: Run Changed Packages | Run `--changed` in the active folder: only the packages whose source or `testdata` changed since the last run record, and those that failed |
| Go Test: Open Saved Test Results (go test -json)… | Open a saved `go test -json` stream in the panel and the Test Explorer |
| Go Test: Fix lint findings in package | Apply every suggested lint fix in a package and show what is left |
| Go Test: Lint Workspace | Run `gotest lint` on every workspace folder |
| Go Test: Start Watch | Start continuous testing for a package scope |
| Go Test: Stop Watch | Stop all active watch processes |
| Go Test: Save Bench Baseline | Save the workspace's benchmark results as a baseline |
| Go Test: Compare vs Baseline | Compare current numbers against a saved baseline |
| Go Test: Profile Benchmark (CPU/Mem) | Profile one benchmark and open `go tool pprof` |
| Go Test: Scaffold Suite | Generate a test suite from a target |
| Go Test: Update Snapshots | Re-run tests with `--update-snapshots` to rewrite `MatchSnapshot` baselines (also a run profile and a CodeLens on snapshot tests) |
| Go Test: Copy Coverage Summary | Copy coverage table to clipboard |
| Go Test: Copy Test Results | Copy test results to clipboard (also available as context menu on test items) |
| Go Test: Clear Results | Forget stored results, coverage and spec output, so a window reload does not restore them. The Test Explorer's own "Clear all results" only empties VS Code's in-memory view; clearing the icons in the tree is still its job, because no stable API lets an extension retract them. |

## Settings

### Per-project settings (resource scope)

These can be set in `.vscode/settings.json` per workspace folder:

| Setting | Default | Description |
|---------|---------|-------------|
| `gotest.cliPath` | `""` | Path to a gotest binary (overrides all other resolution) |
| `gotest.modulePath` | `github.com/mvrahden/go-test/cmd/gotest` | Package path of the gotest CLI |
| `gotest.suggestToolDirective` | `true` | Offer once per folder to declare the pinned CLI as a tool in `go.mod` |
| `gotest.buildTags` | `""` | Comma-separated Go build tags (e.g. `integration,e2e`), for discovery, runs and debugging |
| `gotest.testFlags` | `[]` | Additional flags passed to gotest (`--` prefixed) and `go test` (`-` prefixed) |
| `gotest.buildFlags` | `[]` | Additional build flags passed to Delve |
| `gotest.discoverOnSave` | `true` | Re-discover tests when `_test.go` files change |
| `gotest.coverOnRun` | `true` | Collect coverage data alongside normal test runs |
| `gotest.liveResults` | `true` | Show each test's result as it happens: runs stream every suite's events live (`GOTEST_LIVE=1`) |
| `gotest.coverOnSave` | `false` | Re-run package coverage when a `.go` file is saved |
| `gotest.lintOnSave` | `true` | Lint the package of a saved `_test.go` file and show its findings as problems |
| `gotest.coverTestOnlyPackages` | `false` | Enable cross-package coverage instrumentation for test-only packages |
| `gotest.debug.prepareTimeout` | `60` | Seconds to wait for debug preparation before timing out |
| `gotest.discoveryTimeout` | `120` | Seconds to wait for test discovery before giving up (raise it for a very large workspace) |
| `gotest.forceKillTimeout` | `360` | Seconds a cancelled run, watch or debug session gets to tear down. Cancelling writes `stop` to the CLI's standard input (it runs with `--control=stdin`, so the stop is graceful on Windows too), which starts the fixtures' teardown, and the CLI allows that up to 5m30s, so this must outlast it. At the timeout the CLI is sent `force`, a second Ctrl-C that releases the fixtures at once, and what still runs five seconds later is killed |
| `gotest.fuzz.for` | `""` | Budget for fuzz sessions started from the Test Explorer's Fuzz profile (a Go duration; empty uses the CLI's default of one minute) |
| `gotest.watch.scope` | `./...` | Default package scope for watch mode |

### Global settings (window scope)

| Setting | Default | Description |
|---------|---------|-------------|
| `gotest.showCodeLens` | `true` | Show Run/Debug CodeLens above suites and methods |
| `gotest.showFocusWarnings` | `true` | Show diagnostics for `F_` prefixed (focused) tests |
| `gotest.panel.autoRefresh` | `true` | Render new runs in the panel's Now tab as they finish; when off, they are kept and shown on Refresh. It was `gotest.specView.autoRefresh` before; the old key is no longer read |
| `gotest.watch.autoRestart` | `true` | Auto-restart watch process on crash |

### Example `.vscode/settings.json`

```jsonc
{
  // Use a local gotest binary instead of go run
  "gotest.cliPath": "./bin/gotest",

  // Pass build tags to discovery and test runs
  "gotest.buildTags": "integration,e2e",

  // Extra flags for go test (e.g. timeout, verbose)
  "gotest.testFlags": ["-timeout=120s", "-v"],

  // Control parallelism:
  //   --parallel=N  total concurrent tests across all suites (gotest flag)
  //   -parallel=N   concurrent tests within each suite (go test flag)
  // "gotest.testFlags": ["--parallel=12", "-parallel=4"],

  // Extra build flags for Delve debug sessions
  "gotest.buildFlags": ["-gcflags=all=-N -l"]
}
```

### Gotest CLI resolution

The extension runs whatever `go.mod` selects, in this order:

1. **`gotest.cliPath`** — Explicit path to a binary. Highest priority; version-validated against the minimum required version.
2. **Workspace is gotest module** — If the workspace's `go.mod` declares the gotest module itself (development or `go.work` overlap), uses `go run ./cmd/gotest`.
3. **Tool directive** — If `go.mod` declares the CLI as a tool (`go get -tool github.com/mvrahden/go-test/cmd/gotest@<version>`), uses `go tool <modulePath>`.
4. **`go.mod` + replace directive** — If `go.mod` has a `replace` directive for the gotest module, uses `go run modulePath` (no version, respects replace resolution).
5. **`go.mod` pinned version** — If `go.mod` requires gotest at v1.43.0 or newer, uses `go run modulePath@version`, and offers once to declare the tool at that version (`gotest.suggestToolDirective`; never in a vendored module).
6. **Pinned below v1.43.0** — Refused with an **Upgrade** action; a newer CLI generates code the pinned runtime cannot compile. **Upgrade** moves each pinning module to the newest release whose `go` line does not exceed the module's, so the module's Go version stays put. A `go 1.N` line takes a release that needs `go 1.N.0`: the same language version, which `go get` only spells out. When even v1.43.0 needs a newer Go, it changes nothing and names the `go` line required; raising it is your call. The release lookup runs in a private temporary module, so your `go.mod`, a `go.work` and `-mod`/`-modfile` in `GOFLAGS` do not affect it, while proxy settings do; it shows progress and can be cancelled, and releases the proxy cannot serve are skipped. A floor hit while an upgrade runs does not start a second one.
7. **No pin** — When no module requires gotest the extension runs no CLI: there is no version to run, and it never substitutes `@latest`. **Scaffold Suite** then offers to add gotest first (`go get -tool <module>@latest` in the module of the target) and scaffolds once go.mod pins it. A `gotest.modulePath` that carries its own `@version` is run as written.

In a `go.work` root every `use` module is read: a tool declared by any of them counts, and the pin is the highest across modules, which is what the workspace builds.

### Go binary resolution

The extension finds one `go` and leaves the toolchain to Go: `go run` and `go tool` honour the module's `go` directive and pass their own `go` to the CLI.

1. **`GOROOT`** — `$GOROOT/bin/go` if set.
2. **Login shell** — Runs `bash -lc 'command -v go'` to find Go on the user's full PATH.
3. **Common paths** — `/usr/local/go/bin/go`, `~/go/bin/go`, `/usr/bin/go`, `~/sdk/go*/bin/go`.

## Requirements

- VS Code 1.123 or later
- Go 1.26 or later
- A Go project using [gotest](https://github.com/mvrahden/go-test) suites
- [Delve](https://github.com/go-delve/delve) for debug support

## License

MIT
