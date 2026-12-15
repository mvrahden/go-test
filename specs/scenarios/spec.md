# Scenarios Specification

## Purpose
How `gotest scenarios` reads the scenarios of OpenSpec spec files, binds each to the labels of the groups (`When`) and behaviors (`It`) a module's suites declare, by their text alone, with no marker and no committed file, reports what is unbound or ambiguous, judges each bound scenario by a saved stream or a run of its own, marks a saved verdict the tree has moved past stale, writes the result as text, JSON and Markdown, and when it exits non-zero.

## Requirements

### Requirement: Reading the spec files
`gotest scenarios` SHALL read every `spec.md` under the module's `specs/` and `openspec/specs/`, or under the files and directories `--specs` or the `scenarios.specs` key names, the capability being its directory. Under a requirement each level-4 heading SHALL be a scenario and each GIVEN, WHEN, THEN or AND bullet a clause, bold, bold with a colon, underlined or bare in capitals; nothing inside a code fence and no REMOVED requirement SHALL be read.

#### Scenario: A module's default spec directories
- **WHEN** scenarios runs in a module with spec files under specs and openspec/specs and no --specs
- **THEN** reads the scenarios of both, each under the capability its directory names

#### Scenario: The clause forms OpenSpec writes
- **WHEN** a spec writes its clauses bold, bold with a colon, underlined, bare in capitals and wrapped onto a second line
- **THEN** reads the same clauses as from the plain bold form
- **AND** reads no heading or clause inside a code fence

#### Scenario: A change's delta specs
- **WHEN** --specs names a change's specs directory
- **THEN** reads its ADDED and MODIFIED requirements and none of its REMOVED ones

#### Scenario: The spec directories from the config
- **WHEN** .gotest.yml names a directory under scenarios.specs and no --specs is given
- **THEN** reads the spec files of that directory and no other

#### Scenario: No spec file to read
- **WHEN** scenarios finds no spec file
- **THEN** exits 2 naming the places it looked

### Requirement: Binding by text
A scenario SHALL bind when its GIVEN and WHEN texts, with their ANDs, equal in order the labels of a group and the groups directly around it, the last innermost, and each THEN and AND text after them equals the label of a behavior directly under it, read from source without running a test. Texts SHALL compare after whitespace is collapsed, backticks, `**` and `__` are dropped, trailing `.`, `,`, `;` or `:` is dropped and the first letter's case is folded.

#### Scenario: A scenario its suite states
- **WHEN** a scenario's texts equal the labels of a group and its behaviors, but for the first letter's case, backticks and a trailing period
- **THEN** binds the scenario, naming the file and line of each clause's behavior, and exits 0 without running a test

#### Scenario: A scenario with a GIVEN
- **WHEN** a scenario has a GIVEN
- **THEN** binds it only where its group sits directly in a group labelled with the GIVEN text

#### Scenario: A scenario no suite states
- **WHEN** a scenario's WHEN text labels no group, or a THEN text labels no behavior under it
- **THEN** lists the scenario as unbound, naming the clause that no group or no behavior states

#### Scenario: Texts outside ASCII
- **WHEN** two scenarios differ only in letters outside ASCII
- **THEN** binds each to the group that spells it and not to the other

#### Scenario: A behavior no clause can bind
- **WHEN** the only behavior with a clause's text is under an Each row and not a group, or in a suite X_ excludes
- **THEN** lists the scenario as unbound

### Requirement: Ambiguity
A clause whose text equals a behavior's label at more than one declaration, or a behavior the clauses of two scenarios bind, SHALL make each scenario involved ambiguous, naming every declaration, and none of them SHALL be judged; the rows of one table and the runs of one declaration SHALL be one behavior.

#### Scenario: One clause, two behaviors
- **WHEN** a clause's text equals behaviors declared at two places under groups with the scenario's text
- **THEN** lists the scenario as ambiguous, naming the file and line of both behaviors

#### Scenario: One behavior, two scenarios
- **WHEN** two capabilities hold a scenario with the same WHEN and THEN texts
- **THEN** lists both scenarios as ambiguous

#### Scenario: A clause under a table's rows
- **WHEN** a bound group sits under the rows of an Each table
- **THEN** binds each clause to one behavior, every row's run counting toward its verdict

### Requirement: Behaviors no clause states
With `--unstated`, the command SHALL list each behavior directly under a bound group whose label no clause states, with its file and line; without it, it SHALL list none.

#### Scenario: Asking for the unstated behaviors
- **WHEN** a bound group holds a behavior no clause states and --unstated is given
- **THEN** lists that behavior as unstated with its file and line

#### Scenario: Not asking for them
- **WHEN** a bound group holds a behavior no clause states and --unstated is not given
- **THEN** lists no unstated behavior

### Requirement: Tests this build leaves out
For an unbound scenario the command SHALL look in the test files a build constraint leaves out, reading each under the nearest settings that hold it: build tags, the platform, `-race` and its like, cgo or the toolchain. A scenario one states SHALL stay unbound and SHALL name the file, the line and what the build lacks; nothing of the file SHALL run. A left-out file that cannot be read SHALL be named with the reason and SHALL NOT change the exit code.

#### Scenario: A test behind a build tag
- **WHEN** a scenario's only test sits behind a build tag the build lacks
- **THEN** lists the scenario as unbound, naming the test's file and line and the tag
- **AND** names them too when the package holds no other file
- **AND** counts it as left out of this build in the summary and the closing line
- **AND** exits 1 under --fail-on=unbound, as for any unbound scenario

#### Scenario: A test the build's own tag leaves out
- **WHEN** a scenario's only test is in a file for builds without a tag, and the build has it
- **THEN** names the file and the tag as one that has to be off

#### Scenario: A test for another platform
- **WHEN** a scenario's only test is behind a build tag and for another platform
- **THEN** names the file, the tag and the platform

#### Scenario: A scenario the build binds and a left-out file states
- **WHEN** a behavior of the build and one in a left-out file state the same scenario
- **THEN** lists the scenario as bound, naming the build's behavior alone

#### Scenario: A left-out file that does not compile
- **WHEN** a left-out file does not compile under the settings it needs
- **THEN** names the file, what the build lacks and the error, and exits 0

#### Scenario: Left-out tests beside a run
- **WHEN** scenarios is given --verify in a module with a left-out test
- **THEN** runs nothing of the left-out file and still names it

### Requirement: Evidence
With `--input=<events file>`, or `--verify`, which runs the packages that hold a bound behavior and no other, a bound scenario SHALL be verified when each clause's behavior passed with an assertion or an `AssertsBy`, failing when one failed, not-run when one was skipped, guarded or not reported, and vacuous when one passed with no assertion, each row and run of a behavior counted; the stream's manifest and packages SHALL name the run judged.

#### Scenario: Judging by a saved stream
- **WHEN** scenarios is given a saved stream with --input
- **THEN** lists each bound scenario as verified, failing, not-run or vacuous as its behaviors ran
- **AND** names the stream's run, its version and arguments and the packages it ran, as the run judged

#### Scenario: A skipped behavior
- **WHEN** a clause's behavior was skipped or its suite's guard kept it from running
- **THEN** lists the scenario as not-run, not verified

#### Scenario: Running the bound packages
- **WHEN** scenarios is given --verify
- **THEN** runs the packages that hold a bound behavior and no other, and judges the scenarios by that run

### Requirement: Evidence older than the tree
With `--input` and `--check-fresh`, a bound scenario whose behaviors sit in a package whose inputs changed since the stream's run SHALL be stale, whatever that run said of it, and its clauses SHALL keep what the run said; a package the run stamped no input hash for SHALL leave its scenarios as the run judged them. `--check-fresh` without `--input` SHALL be refused with exit 2.

#### Scenario: A test edited after the run
- **WHEN** a bound behavior's file changes after the saved run and scenarios judges that stream with --check-fresh
- **THEN** lists the scenario as stale, its clauses as the run judged them

#### Scenario: The same stream without the flag
- **WHEN** a bound behavior's file changes after the saved run and scenarios judges that stream without --check-fresh
- **THEN** lists the scenario as the run judged it

#### Scenario: A stream without input hashes
- **WHEN** scenarios judges with --check-fresh a stream whose packages carry no input hash
- **THEN** lists each scenario as the run judged it and none as stale

#### Scenario: Asking without a stream
- **WHEN** --check-fresh is given without --input
- **THEN** refuses it with exit 2, naming --input

### Requirement: A run of its own that fails
When the run `--verify` made exits non-zero, the command SHALL count it as a failing finding of its own, whatever the scenarios read: `failing` in `--fail-on`, the default with evidence included, SHALL then exit 1. The text format SHALL name the run on a `failing` line of its own, before the scenarios, and in the closing line's evidence segment, and the JSON document SHALL mark its `run` as `failed`.

#### Scenario: A hook that fails under --verify
- **WHEN** --verify runs bound packages whose BeforeAll fails
- **THEN** exits 1 under the default policy, the closing line naming FAIL and evidence: run, exited 1
- **AND** lists the run on a failing line of its own and marks it failed in the JSON document

#### Scenario: A run that passes under --verify
- **WHEN** --verify runs bound packages that pass
- **THEN** exits 0, the closing line naming evidence: run, and marks no run failed

### Requirement: The scenarios document
With `--format=json` the command SHALL print one document opening with `version` and `schema` that holds the evidence, the run, the spec files, a summary and each scenario with its clauses and the behaviors that state them, in file and line order, with module-relative paths. The text format SHALL list the scenarios not bound or verified first and end stdout with one `gotest scenarios:` closing line; `--format=md` SHALL write a table per capability.

#### Scenario: The document as JSON
- **WHEN** scenarios writes --format=json
- **THEN** prints one document opening with version and schema that holds evidence, run, specs, summary and scenarios, each with its clauses and their behaviors, with no absolute path
- **AND** the document's schema is 2

#### Scenario: The document as text
- **WHEN** scenarios writes the text format
- **THEN** lists the scenarios that are not bound or verified, each with the clause at fault, and ends stdout with a closing line naming the verdict, the exit code and the counts, with nothing on stderr

#### Scenario: The document as Markdown
- **WHEN** scenarios writes --format=md
- **THEN** writes a heading and a table of requirements and scenarios per capability

### Requirement: The policy exit
Without evidence the command SHALL exit 0 unless `--fail-on` names statuses, comma-separated, `all` for every one; with evidence `--fail-on` SHALL default to `failing,ambiguous`. It SHALL exit 1 when a scenario has a named status, and 2 for an unknown status, an evidence status without evidence, or a package that does not compile, unless the policy failed.

#### Scenario: Unbound scenarios without a policy
- **WHEN** scenarios finds unbound scenarios without evidence and without --fail-on
- **THEN** exits 0

#### Scenario: A failing scenario under the default policy
- **WHEN** the evidence holds a failing scenario and no --fail-on is given
- **THEN** exits 1 and the closing line names FAIL and the statuses failing and ambiguous

#### Scenario: A policy on the binding
- **WHEN** --fail-on=unbound is given and a scenario is unbound
- **THEN** exits 1

#### Scenario: A policy on stale
- **WHEN** --fail-on=stale is given with --input and --check-fresh and a scenario is stale
- **THEN** exits 1

#### Scenario: A status it does not know
- **WHEN** --fail-on names an unknown status
- **THEN** refuses it with exit 2, naming the statuses

#### Scenario: An evidence status without evidence
- **WHEN** --fail-on names failing without --input or --verify
- **THEN** refuses it with exit 2, naming --input and --verify

#### Scenario: A package that does not compile
- **WHEN** a package of the module does not compile
- **THEN** names it and exits 2
