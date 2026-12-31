# CLI Specification

## Purpose
How the `gotest` command line builds, scaffolds, reports and introduces itself, on the invocations a user gives it.

## Requirements

### Requirement: Build rules
gotest SHALL build a package under go test's rules, failing to build with exit 2 where go test refuses the build.

#### Scenario: A linkname the linker refuses
- **WHEN** a package references a runtime symbol through a linkname the linker refuses
- **THEN** fails to build with exit 2, as under go test

### Requirement: A module without gotest
gotest SHALL name the go get -tool command to run when a suite imports gotest in a module that does not require it.

#### Scenario: gotest is not required
- **WHEN** a suite imports gotest in a module that does not require it
- **THEN** names the go get -tool command to run

### Requirement: A vendored module
When a module's vendor directory lacks pkg/gotestruntime, which only the generated harness imports, the build failure of each suite package SHALL name the go get -tool declaration that makes go mod vendor copy it, and -mod=mod.

#### Scenario: A module vendored without the runtime
- **WHEN** a suite runs in a module whose vendor directory lacks pkg/gotestruntime
- **THEN** fails to build with exit 2, naming the tool declaration to add and -mod=mod

### Requirement: A module that only requires gotest
gotest SHALL run the suites of a module that requires gotest and declares no tool directive, with the go.mod and go.sum go mod tidy leaves it.

#### Scenario: A tidied module without the tool directive
- **WHEN** a tidied module requires gotest and declares no tool directive
- **THEN** runs its suites and exits 0

### Requirement: A broken config
When .gotest.yml does not parse, version and help SHALL still print, and a run SHALL report the config error with exit 2. The cases are the table in `tests/conformance/cli/newcomer_suite_test.go`. A value its flag would refuse, or a second YAML document that holds content, SHALL be reported the same way, naming the key and the value or the document's line; an empty one, such as a trailing ---, SHALL be read past.

#### Scenario: A config that does not parse
- **WHEN** .gotest.yml does not parse
- **THEN** still prints version and help, and a run reports the config error with exit 2

#### Scenario: A value its flag would refuse
- **WHEN** .gotest.yml sets parallel, compile-parallel or min-coverage to a value its flag refuses, or holds a second document
- **THEN** a run reports the key and the value with exit 2

### Requirement: Config defaults a command cannot take
A timeout or setup-timeout in .gotest.yml SHALL apply only to the commands that take --timeout or --setup-timeout. gotest fuzz, whose clock is --for, SHALL ignore both and SHALL still refuse --timeout given as a flag.

#### Scenario: A config timeout under gotest fuzz
- **WHEN** .gotest.yml sets timeout and setup-timeout and gotest fuzz runs
- **THEN** starts the session as without them
- **AND** still refuses --timeout given as a flag, with exit 2

### Requirement: Mistyped subcommands
gotest SHALL suggest the command meant when the first word is almost a subcommand or is the word test, and SHALL run any other word as a package pattern, a word the go command resolves to a package included. The cases are the table in `tests/conformance/cli/newcomer_suite_test.go`.

#### Scenario: A first word that is almost a command
- **WHEN** the first word is almost a subcommand or is a help topic
- **THEN** suggests the command meant, and runs any other word as a package pattern

### Requirement: Packages with only stdlib tests
gotest SHALL note on stderr, in every mode, that a package has only stdlib tests. The cases are the table in `tests/conformance/cli/newcomer_suite_test.go`. The Markdown summary and the GitHub step summary SHALL carry the note under their headline, and a summary with the note SHALL not say All.

#### Scenario: A package without suites
- **WHEN** a package has only stdlib tests
- **THEN** notes them on stderr in the plain, -json, summary and spec modes

#### Scenario: A suite package that also holds stdlib tests
- **WHEN** gotest summary writes Markdown for a package that holds a suite and a stdlib test
- **THEN** the note of the stdlib tests not run follows the headline
- **AND** the headline does not say All
- **AND** the GitHub step summary carries the note

### Requirement: A suite that ran no tests
In a text run given no -run, -skip, -list or -count=0, nor -test.run, -test.skip, -test.list, -test.bench or -test.count=0 after -args, a suite process whose binary reports that it ran no tests SHALL fail its package and the run with exit 2, naming the suite: the function gotest generated for it was not in the binary. A suite that is guarded, whose methods are all excluded, that focus leaves out or that the user's pattern does not match SHALL NOT fail this way.

#### Scenario: A suite whose binary runs none of its tests
- **WHEN** a suite's binary runs none of its tests in a text run without a pattern
- **THEN** fails the package and exits 2, naming the suite as one that ran no tests

#### Scenario: Suites that legitimately run nothing
- **WHEN** a text run covers a guarded suite, a suite whose methods are all excluded, a run narrowed by focus and a -run that matches nothing
- **THEN** passes the first three and exits 2 for the unmatched pattern

#### Scenario: The binary's own selection flags
- **WHEN** a text run gives the binary -test.count=0, -test.run, -test.skip, -test.list or -test.bench after -args
- **THEN** passes each, never naming a suite as one that ran no tests

### Requirement: A requested behavior
An ordinary positive -run SHALL record the pattern and decision and exit 2 on no complete match across the run, including replay. Failures, skips and interruptions stand. A -skip covering requested work in either package variant, focus, group filters, -list, ^$, zero count and binary flags after -args may leave no work. A successful wrapper, filtered group or prefix that only leads to a deeper selector SHALL count in raw Tests alone, marked Traversal.

#### Scenario: Fuzz inputs selected by name
- **WHEN** a positive pattern enters a fuzz target to select an input
- **THEN** a missing input earns no pass and a matching input earns one target verdict

#### Scenario: An unrelated exclusion
- **WHEN** a positive pattern misses beside an excluded suite or an unrelated skip pattern
- **THEN** unrelated exclusions cannot satisfy the request in any view

#### Scenario: Native child with a skip filter
- **WHEN** a native child is selected alongside a skip filter
- **THEN** text and JSON count the same surviving native child

#### Scenario: An unmatched nested request
- **WHEN** a positive pattern names a missing method, a missing outcome or a path below an actual leaf
- **THEN** all run views reject the match without crediting its ancestors
- **AND** replay preserves the unmet request and the raw Go verdicts

#### Scenario: A positive match beside an empty twin
- **WHEN** only one of two same-named suite wrappers contains a requested method
- **THEN** the successful wrapper without a matching child contributes no behavior in any view
- **AND** deliberate exclusions and zero repetitions still allow empty runs

### Requirement: Descendant selection and traversal
A shared method or fuzz target alone SHALL NOT establish overlap between different descendant selectors. For dynamic levels, accept identical expressions, catch-all patterns or a literal covered by the other expression. If overlap is unknown, an otherwise empty positive request exits 2. A synthesized suite left empty after traversal SHALL contribute no pass in any view.

#### Scenario: Disjoint descendants
- **WHEN** a request names a missing child and the skip names a sibling
- **THEN** the sibling cannot excuse the miss and a matching exclusion still permits emptiness

#### Scenario: Excluding a twin method
- **WHEN** a positive pattern explicitly excludes a method of the external twin
- **THEN** the external method and a duplicate with a Go suffix permit an empty selection

#### Scenario: A synthetic fuzz suite
- **WHEN** a missing fuzz input leaves a synthetic suite empty
- **THEN** live and replayed views count only real matches even beside a passing alternative

### Requirement: Exact behavior selection
--exact=<Go test path> SHALL select a literal leaf in one package on a test, spec or summary run. Repeat it to require every distinct path. Record each outcome, refuse absent or ambiguous passes with exit 2, and preserve failures. Another selection, repetition or replay is incompatible. Go names can change across edits. A pass proves execution. Exact paths SHALL stop at their last level. Use structural parentage when available. Traversal alone SHALL NOT count as a vacuous pass.

#### Scenario: Parallel slash siblings
- **WHEN** parallel siblings are named . and ./pkg
- **THEN** selecting the shorter leaf alone never starts the longer sibling
- **AND** selecting both credits each independently of completion order

#### Scenario: Missing native child under CI
- **WHEN** a CI selector reaches only the parent of a missing native child
- **THEN** traversal earns no vacuous pass and every view reports the unmet selection

#### Scenario: An exact set after a case disappears
- **WHEN** two literal paths are requested and only one runs
- **THEN** the successful member cannot satisfy the absent member
- **AND** selecting both existing paths records both passes

#### Scenario: A raw subtest
- **WHEN** a method delegates a check to a native Go subtest
- **THEN** text and JSON verify the same literal path and full-depth pattern

### Requirement: A warning a test prints
A suite process that reported a function gotest generated for it ran its tests: the testing package's warning that no tests ran, printed on stderr by a test, SHALL NOT fail the suite as one that ran no tests.

#### Scenario: A test that prints the binary's warning
- **WHEN** a passing test prints the testing package's warning that no tests ran on stderr in a text run without a pattern
- **THEN** passes with exit 0, never naming the suite as one that ran no tests

### Requirement: Exact execution evidence
An exact run SHALL require runtime support before dispatch. It and Each callbacks are terminal for exact selection and SHALL run only at requested Go names. Methods and When may discover children. A native subtest without observed leaf evidence SHALL be unverified, contribute no pass and leave the request incomplete. A gotest assertion on the native T can supply that evidence if it attempted no children. Ordinary patterns retain Go matching.

#### Scenario: Longer slash sibling
- **WHEN** a longer literal path shares a prefix with an It or a row
- **THEN** only the requested callback runs even if the shorter sibling would fail

#### Scenario: Native leaf evidence
- **WHEN** a native parent runs another native subtest
- **THEN** an exact parent request cannot claim the inner pass and an observed leaf can pass

### Requirement: Benchmarks a test run leaves out
A test run SHALL note on stderr, in every mode, how many benchmarks its packages declare that it did not run, and that gotest bench runs them. The cases are the table in `tests/conformance/cli/newcomer_suite_test.go`.

#### Scenario: A package that declares a benchmark
- **WHEN** a test run covers a package that declares a benchmark
- **THEN** notes on stderr that 1 benchmark was not run and gotest bench runs it, in the plain, -json, summary and spec modes

### Requirement: Packages with testify suites
gotest SHALL run the gotest suites of a package that holds a testify suite and SHALL leave the testify suite to go test, noting its runner as a stdlib test.

#### Scenario: A testify suite beside a gotest suite
- **WHEN** a package holds a testify suite beside a gotest suite
- **THEN** runs the gotest suite, notes the testify runner as a stdlib test go test runs, and exits 0

### Requirement: Boolean flags
Every boolean flag SHALL take --x, --x=true and --x=false, the last occurrence SHALL win, and any other value SHALL be a usage error. The cases are the table in `tests/conformance/cli/flags_suite_test.go`.

#### Scenario: Each spelling of a boolean flag
- **WHEN** a boolean flag is spelled in each accepted form
- **THEN** reads --x, --x=true and --x=false, lets the last occurrence win and refuses any other value

### Requirement: What turns CI mode on
CI mode SHALL be on under --ci, under GOTEST_CI set to a true spelling and, while GOTEST_CI is unset or empty, under the standard `CI` variable set to anything but a false spelling of strconv.ParseBool. GOTEST_CI set to a false spelling SHALL keep it off whatever `CI` says, --ci SHALL turn it on whatever either says, and `GITHUB_ACTIONS` alone SHALL NOT turn it on. Each gate a requirement states for --ci is CI mode's, however it was turned on.

#### Scenario: The CI variable without --ci
- **WHEN** a run without --ci holds a test that passed without an assertion
- **THEN** fails with exit 1 under CI=true, naming the test on stderr
- **AND** fails with exit 1 under GOTEST_CI=1
- **AND** exits 0 under CI=true beside GOTEST_CI=0
- **AND** exits 0 under GITHUB_ACTIONS=true alone

#### Scenario: A focused method under the CI variable
- **WHEN** a run without --ci holds a focused method under CI=true
- **THEN** fails with exit 1 before anything runs, naming the method where it is declared

#### Scenario: --ci beside GOTEST_CI=0
- **WHEN** --ci runs beside GOTEST_CI=0 a package holding a test that passed without an assertion
- **THEN** fails with exit 1, naming the test on stderr under the flag

### Requirement: The focus guard
With --ci, a run SHALL fail with exit 1 before anything runs when a suite or any of its test, benchmark or fuzz methods carries the F_ prefix, naming each where it is declared.

#### Scenario: A focused benchmark method
- **WHEN** --ci runs a package whose only focused method is a benchmark
- **THEN** fails with exit 1, naming the benchmark where it is declared

#### Scenario: A focused fuzz method
- **WHEN** --ci runs a package whose only focused method is a fuzz target
- **THEN** fails with exit 1, naming the fuzz target where it is declared

### Requirement: A focused run outside CI mode
Outside CI mode, a run, gotest spec or gotest summary that holds a focused suite or method SHALL say on stderr, before anything runs, that F_ narrows it, how many items carry the prefix and where the first is declared, and SHALL exit by what ran.

#### Scenario: A focused method outside CI mode
- **WHEN** a run outside CI mode holds a focused method
- **THEN** notes on stderr that F_ narrows the run, naming the method where it is declared, in the plain and -json modes
- **AND** exits 0 when what ran passed

#### Scenario: A focused method under spec and summary
- **WHEN** spec or summary runs, outside CI mode, a package holding a focused method
- **THEN** spec notes on stderr that F_ narrows the run, naming the method where it is declared, and exits 0
- **AND** summary notes on stderr that F_ narrows the run, naming the method where it is declared, and exits 0

### Requirement: Passes without an assertion under CI mode
With --ci, a run, gotest spec or gotest summary holding a test that passed without an assertion and declared no means SHALL fail with exit 1 when nothing else failed it, naming each such test on stderr, in every output mode, a text run with or without -v included. It is 1, not 2: the run completed and its verdicts can be believed; a test broke the run's policy, as a focused one breaks the focus guard. A test whose runtime reports no count is never such a test.

#### Scenario: A vacuous pass under CI mode
- **WHEN** --ci runs a package whose only problem is a test that passed without an assertion
- **THEN** fails with exit 1, naming the test on stderr, in the -json mode and under spec
- **AND** fails with exit 1, naming the test on stderr, in a text run with and without -v
- **AND** exits 0 for a package whose tests all assert or declare how

### Requirement: Passes without an assertion outside CI mode
Outside CI mode, a run, gotest spec or gotest summary holding a test that passed without an assertion SHALL say on stderr how many did and name them, in every output mode, and SHALL exit by what ran.

#### Scenario: A vacuous pass outside CI mode
- **WHEN** a run outside CI mode holds a test that passed without an assertion
- **THEN** notes on stderr how many passed without an assertion, naming the test, and exits 0
- **AND** a text run without -v notes so too

### Requirement: Value flags and unknown flags
Every command SHALL refuse with exit 2 a value flag given no value, a flag it does not know and a flag another command owns. The cases are the table in `tests/conformance/cli/flags_suite_test.go`.

#### Scenario: A flag a command cannot take
- **WHEN** a value flag or an unknown flag is given to a command
- **THEN** refuses a missing value, an unknown flag and another command's flag with exit 2

### Requirement: The control flag
--control SHALL take one value, stdin, on every command that stops on a SIGINT: a run, spec, summary, watch, bench, fuzz, fuzz triage, fuzz promote, prepare and audit with --run. Any other value SHALL be a usage error with exit 2 naming the flag and stdin, and so SHALL --control=stdin beside --input=-. The cases are the table in `tests/conformance/cli/control_suite_test.go`.

#### Scenario: A value other than stdin
- **WHEN** --control is given a value other than stdin
- **THEN** refuses it with exit 2, naming --control and stdin

#### Scenario: Every command that stops on a SIGINT
- **WHEN** --control=stdin is given to each command that stops on a SIGINT, its standard input at its end
- **THEN** takes the flag and ends, stopped by the input's end where it was still running

#### Scenario: Beside input from standard input
- **WHEN** --control=stdin is given beside --input=-
- **THEN** refuses it with exit 2: both read standard input

### Requirement: Test name patterns
A -run, -skip, -bench or -list pattern the testing package would reject SHALL be refused with exit 2 before anything runs: each alternative and each level of a -run, -skip or -bench pattern is compiled on its own, as the testing package splits the pattern, a -list pattern is compiled whole, as the testing package reads it, and a repeated flag is judged by its last value.

#### Scenario: An alternative that does not compile
- **WHEN** a -skip pattern compiles whole but one of its alternatives does not
- **THEN** is refused with exit 2 before anything runs, naming that alternative as go test does

#### Scenario: A -list pattern that does not compile
- **WHEN** a -list pattern does not compile
- **THEN** is refused with exit 2 before anything runs, naming the pattern as go test does

### Requirement: A -run pattern in each suite process
Each suite process SHALL run only its own suite under a -run pattern: for every alternative whose first level matches the suite's Test function or one of its fuzz wrappers, the process SHALL get that alternative with its first level replaced by the function's exact name, the later levels as written. A suite SHALL so run once however many suites the first level matches, an Exclusive suite only in its own slot, a suite binding a shared fixture only where its state is.

#### Scenario: A subtest pattern whose first level matches two suites
- **WHEN** -run names a method under a first level that matches two suites of a package
- **THEN** runs each suite's hooks and the method once, each suite in its own process

#### Scenario: A subtest pattern beside a suite that binds a shared fixture
- **WHEN** -run /TestState runs a package holding a suite that binds a shared fixture beside one that binds none
- **THEN** passes, the fixture's suite running only in the process given its state

#### Scenario: A pattern naming only a suite's Test function
- **WHEN** -run names only the Test function of a suite that also has a fuzz method
- **THEN** runs the test methods and replays no fuzz seed, as go test does

### Requirement: Go test flags gotest implements
A go test flag gotest implements itself SHALL keep the meaning go test gives it, or SHALL be refused with a reason. The cases are the table in `tests/conformance/cli/goflags_suite_test.go`. A -n the go command reads from GOFLAGS, set in the environment or in go's env file, SHALL be refused with exit 2 as the argument is, by every command that builds test binaries; -n=false is no dry run and is accepted.

#### Scenario: A go test flag gotest takes over
- **WHEN** a go test flag gotest implements itself is given
- **THEN** keeps the meaning go test gives the flag, or refuses it with a reason

#### Scenario: A user overlay
- **WHEN** -overlay is given to a run
- **THEN** refuses it with exit 2 before anything is built, saying gotest compiles its harness through an overlay of its own
- **AND** still compiles its harness when GOFLAGS carries an -overlay

#### Scenario: A build-only mode or the fuzz engine
- **WHEN** -c, -n or -fuzz is given to a run
- **THEN** refuses each with exit 2, naming what does that job instead

#### Scenario: A dry run asked for through GOFLAGS
- **WHEN** GOFLAGS carries -n for a run after a test file changed since a passing run
- **THEN** refuses the run with exit 2 before anything is built, naming GOFLAGS, and prints nothing on stdout
- **AND** refuses it the same when go's env file sets GOFLAGS

#### Scenario: A profile flag over several suite processes
- **WHEN** -cpuprofile, -memprofile, -blockprofile, -mutexprofile or -trace is given to a run that starts two suite processes
- **THEN** refuses it with exit 2, naming the flag and how many processes would write its file
- **AND** a run of one suite writes the profile

#### Scenario: Listing a package's tests
- **WHEN** -list is given a pattern over a package with two suites, one binding a shared fixture
- **THEN** prints each matching name once and exits 0
- **AND** starts no suite and no shared fixture

### Requirement: Test binary flags follow the testing package
gotest SHALL take as a go test flag every flag the testing package it was built with gives a test binary for its user to set, with the value the testing package gives it, and SHALL refuse a single-dash flag ahead of -- and -args that is neither such a flag nor a build flag of go test, nor a flag gotest implements itself, with exit 2 before anything is built. A gotest built with a newer Go than the one that builds the test binary can take a flag that binary does not declare.

#### Scenario: A flag the testing package declares
- **WHEN** -artifacts and -mutexprofilefraction=5 are given to a run
- **THEN** takes both, and the run passes with exit 0

#### Scenario: A flag the testing package does not declare
- **WHEN** -mutexprofilerate=5 is given to a run
- **THEN** refuses it with exit 2 as an unknown flag, before anything is built

### Requirement: Flags for the test binary
A flag only the test binary declares SHALL reach the binary after -- or -args. Every word after -args SHALL reach the binary as written: gotest reads none of them as a flag of its own, as a go test flag or as a package. After a bare -- gotest SHALL read no flag of its own, while go test flags and packages still count. The cases are the table in `tests/conformance/cli/passthrough_suite_test.go`.

#### Scenario: A flag gotest does not know
- **WHEN** a flag only the test binary declares is passed
- **THEN** reaches the test binary after -- or -args, and the binary fails its check without it

#### Scenario: Words after -args that gotest also knows
- **WHEN** -json, --spec, -o or -h follows -args
- **THEN** each reaches the test binary, which refuses it as a flag it does not define, and gotest keeps its text mode

### Requirement: Coverage profile spellings
gotest SHALL find a coverage profile in every spelling go test accepts, for the run's --min gate and for summary. The cases are the table in `tests/conformance/cli/coverage_suite_test.go`.

#### Scenario: A profile in each spelling
- **WHEN** a fully covered package runs with a minimum and a profile
- **THEN** finds the profile in every spelling go test accepts, for the --min gate and for summary

### Requirement: Merged coverage counts
A -coverprofile under -covermode=count or atomic SHALL hold, for each block, the sum of the counts of the package's suite processes that ran it: a block a test runs is counted as go test's one process counts it, but code that runs at package initialisation is counted once per suite process. Under set a block any process ran SHALL read 1.

#### Scenario: A block two suites run
- **WHEN** two suites of a package each run a block once under -covermode=count
- **THEN** the profile counts the block twice

### Requirement: Scaffold paths
The scaffold subcommand SHALL write the scaffold beside the source file it is given, or into the directory of the package a type or function target names, by a relative or an absolute path, even when the path runs through a symlinked directory and when the working directory is outside the module. The relative and absolute cases are the tables in `tests/conformance/cli/scaffold_suite_test.go`.

#### Scenario: A relative or an absolute path
- **WHEN** a source file is named by path
- **THEN** scaffolds beside the file, by a relative or an absolute path

#### Scenario: A path through a symlinked directory
- **WHEN** a source file is named by an absolute path through a symlinked directory
- **THEN** scaffolds beside the file

#### Scenario: A package named by an absolute path
- **WHEN** a type or a function is named by an absolute package path from outside its module
- **THEN** scaffolds into the package's directory

#### Scenario: A package path through a symlinked directory
- **WHEN** a type is named by an absolute package path through a symlinked directory
- **THEN** scaffolds into the package's directory

#### Scenario: A symlinked working directory
- **WHEN** a type is named by a relative package path from a symlinked working directory
- **THEN** scaffolds into the package's directory, named relative to the working directory

### Requirement: Scaffolds that compile
The scaffold subcommand SHALL write only code that compiles. It SHALL refuse with exit 1 a generic type, a generic function and a method of a generic type, a suite name the package already declares in any of its files or its external test package's, and a type without an exported method or a file without an exported function, whose suite would declare no case, writing nothing. The target shapes are the tables in `tests/conformance/cli/scaffold_compiles_suite_test.go`.

#### Scenario: A generic target
- **WHEN** a generic type, a generic function or a method of a generic type is scaffolded
- **THEN** refuses it on stderr with exit 1 and writes nothing

#### Scenario: A suite name the package declares
- **WHEN** the package already declares the suite name scaffold would write
- **THEN** refuses it on stderr with exit 1, naming the declaration and its file, and writes nothing

#### Scenario: A target without a case
- **WHEN** a type without an exported method or a file without an exported function is scaffolded
- **THEN** refuses it on stderr with exit 1, saying its suite would declare no case, and writes nothing

#### Scenario: Each target shape
- **WHEN** each target shape is scaffolded
- **THEN** writes a file go vet passes

### Requirement: The go test -json stream
The go test -json stream SHALL hold JSON lines only, inside GitHub Actions too. Every event of a package the run books for itself rather than for an import path (`gotest run`, `shared fixtures`, `interrupted`, `global --timeout`, `go build`) SHALL carry `"RunLevel":true`, its start line included, and no event of another package SHALL carry it; spec's JSON document SHALL mark such a package `"runLevel":true`. A consumer decoding the events into go test's own event type ignores the field.

#### Scenario: Asking for the stream
- **WHEN** the go test -json stream is asked for
- **THEN** holds JSON lines only, inside GitHub Actions too

#### Scenario: A package the run books for itself
- **WHEN** a -json run's shared fixture does not come up
- **THEN** marks every event of the shared fixtures package RunLevel, its start line included, and no event of another package
- **AND** spec's JSON document of that stream marks the shared fixtures package runLevel, and no other

### Requirement: A package an interrupt cut off
In a -json run an interrupt stopped, the verdict event of each package the interrupt cut off SHALL carry `"Interrupted":true`: a package with a suite whose process the stop ended, and one with a suite the stop kept from starting. The mark says the verdict, `pass` or `fail`, is not of a package that ran to its end. No other event SHALL carry the field, and a run its --timeout ended SHALL mark none: its packages failed by the deadline.

#### Scenario: A package whose suite the stop ended and one whose suite had not started
- **WHEN** a -json run is interrupted while one package's suite holds, another package has ended and a third's suite has not started
- **THEN** marks the verdict of the package whose suite it stopped Interrupted
- **AND** marks the verdict of the package whose suite had not started Interrupted
- **AND** marks no other event Interrupted, the ended package's verdict included

#### Scenario: A run its --timeout ended
- **WHEN** --timeout expires in a -json run while one package's suite waits and another's has not started
- **THEN** marks no event Interrupted

### Requirement: Where a test event's test sits
A test event of a suite process in the go test -json stream SHALL carry an object `"Gotest"` before its final `}` when one of its fields applies: `Subtest`, the own level as reported, on every `run`; `Repeat`, the NN of testing's `#NN`, on a run that has it; `Instance` on every event of the second or later run of a top-level name, the 1-based run. A field that does not apply is left out, and an event none applies to carries no object. Every other byte SHALL be go test's.

#### Scenario: Where a subtest sits
- **WHEN** gotest -json runs a subtest
- **THEN** its run event carries its own level in Gotest.Subtest
- **AND** every field go test wrote is kept as go test wrote it

#### Scenario: A suite of both test packages in the stream
- **WHEN** gotest -json runs a suite of both test packages
- **THEN** every event of the external suite carries Gotest.Instance 2

### Requirement: Stamping a saved stream
`gotest spec --input=<file> --stamp` SHALL write the stream back with the object `"Gotest"` added to each test event that carries none, as gotest -json adds it, placed by the stream's own order, every other byte kept. It SHALL exit 0, and 2 when the input cannot be read or --input is missing.

#### Scenario: A stream saved without its stamps
- **WHEN** a stream saved without its stamps is passed through spec --stamp
- **THEN** comes back as gotest -json wrote it

### Requirement: JSON documents
A JSON document gotest is asked for SHALL be one document on stdout, with no color codes and no annotations, inside GitHub Actions too. The cases are the table in `tests/conformance/cli/streams_suite_test.go`.

#### Scenario: Asking for a document
- **WHEN** a JSON document is asked for
- **THEN** prints one JSON document with no color codes or annotations, inside GitHub Actions too

### Requirement: Color follows the terminal
gotest SHALL print no color codes to a stdout that is a pipe, whatever --no-color says, nor into a file --output names, whatever stdout is. The cases are the table in `tests/conformance/cli/streams_suite_test.go`.

#### Scenario: Output into a pipe
- **WHEN** stdout is a pipe
- **THEN** prints no color codes, even with --no-color=false

#### Scenario: A report written to a file
- **WHEN** spec or summary writes its report to a file --output names while stdout is a character device
- **THEN** the file holds no color codes

### Requirement: One output mode
gotest SHALL refuse with exit 2 two output modes asked for at once, and an unknown --format. The cases are the table in `tests/conformance/cli/streams_suite_test.go`.

#### Scenario: Two output modes
- **WHEN** two output modes are asked for at once
- **THEN** refuses them, and an unknown --format, with exit 2

### Requirement: Version
The version subcommand SHALL exit 0 and print the version on stdout.

#### Scenario: Asking for the version
- **WHEN** the version subcommand runs
- **THEN** exits 0 and prints the version on stdout

### Requirement: The version as JSON
`gotest version --json` SHALL print one JSON document holding the version, the Go it was built with, the platform, every subcommand and, per document that carries a schema, its schema number, so a tool learns what the CLI can do without parsing the version line.

#### Scenario: Asking for the version as JSON
- **WHEN** the version subcommand runs with --json
- **THEN** prints one JSON document naming the version, the subcommands and the audit's schema

### Requirement: The event stream's schema
`gotest version --json` SHALL name under `schemas` the schema of the go test -json stream as `events`, a number that grows when gotest adds a field to its events: 1 says a package verdict an interrupt cut off carries `Interrupted`, 2 that the run's closing `Result` carries `Behaviors`, 3 that it reports suite scope in `Suites`, 4 that it distinguishes traversal from matching behaviors and carries the selection result. A tool reads it to learn what the stream marks before it starts a run.

#### Scenario: Asking what the stream marks
- **WHEN** the version subcommand is asked with --json what the stream marks
- **THEN** names schema 4 of events in schemas

### Requirement: Every schema in the version
`gotest version --json` SHALL name under `schemas`, beside the stream's `events`, every document gotest writes that carries a schema number, with that number: `audit`, the audit's document and record; `scenarios`, the scenarios document; `bench`, the report of bench --json; `benchBaseline`, a saved benchmark baseline, and `reviewBaseline`, a compact suite review. A tool reads them before it parses a document, and a document gotest starts to number is added here.

#### Scenario: Asking which documents carry a schema
- **WHEN** the version subcommand is asked with --json which documents carry a schema
- **THEN** names audit, bench, benchBaseline and reviewBaseline in schemas with 1, scenarios with 2, events with 4, and no other

### Requirement: A shared fixture with per-test hooks
gotest SHALL refuse with exit 2 a shared fixture that declares BeforeEach or AfterEach, in the suite's package or another: shared fixtures have no per-test hooks, so the hook would never run. The error is located at the hook and says where the per-test work goes instead.

#### Scenario: A shared fixture declares a per-test hook
- **WHEN** a shared fixture declares BeforeEach or AfterEach, in the suite's package or another
- **THEN** fails with exit 2 and one error on stderr, located at the hook, that says shared fixtures have no per-test hooks and where the work goes instead

### Requirement: A group that is not a constant
gotest SHALL refuse with exit 2 a suite whose SuiteConfig sets ExclusiveGroup to anything but a string literal or a string constant, of its own package or another: the runner schedules by the group before anything runs. The error is located at the value and names the forms it accepts.

#### Scenario: A group read at run time
- **WHEN** a suite's ExclusiveGroup is neither a string literal nor a string constant
- **THEN** fails with exit 2, located at the value, naming the forms it accepts

### Requirement: Selecting groups
--group=<name> SHALL narrow a run to the suites of that ExclusiveGroup and --skip-group=<name> SHALL leave that group's suites out; both repeat. Shared fixtures SHALL follow the selection: one no selected suite reads never starts. A name no suite declares SHALL exit 2 before any build, naming the known groups; summary and spec with --input, and spec --static, SHALL refuse both flags with exit 2.

#### Scenario: Only one group
- **WHEN** --group=e2e is given
- **THEN** runs only the e2e group's suites and starts only their fixtures

#### Scenario: All but one group
- **WHEN** --skip-group=e2e is given
- **THEN** runs every suite outside the e2e group and starts none of its fixtures

#### Scenario: A group nobody declares
- **WHEN** --group or --skip-group names a group no suite declares
- **THEN** exits 2 before any build, naming the known groups

#### Scenario: A command that runs nothing
- **WHEN** --group or --skip-group is given to a command that runs no suite
- **THEN** exits 2, saying the command runs nothing

### Requirement: Groups in the summary
gotest summary SHALL print one line per named ExclusiveGroup that ran, with its suites and its wall time from its first suite's start to its last suite's end, in its terminal and Markdown summaries and the GitHub step summary, and its JSON document SHALL carry a matching groups entry. A group none of whose suites ran, all stopped or given up, SHALL have neither.

#### Scenario: A summary of grouped suites
- **WHEN** gotest summary runs suites of named groups
- **THEN** prints one line per named group with its suites and wall time
- **AND** prints the same lines in the Markdown summary and the GitHub step summary
- **AND** puts a groups entry with each group's suites and wall time in the JSON summary

### Requirement: The summary's headline
gotest summary's first line SHALL count as passed only the tests that passed and SHALL name beside them the tests that were skipped and those that were not run, in its terminal and Markdown summaries and the GitHub step summary. It SHALL say All only when every test passed, and SHALL claim no pass of a run in which none did. A run with failed tests SHALL open with their count, then the passed, skipped and not-run counts that are not zero.

#### Scenario: A run in which every test passed
- **WHEN** gotest summary runs a package whose tests all pass
- **THEN** the Markdown headline says All and the count of tests

#### Scenario: A run with skipped tests
- **WHEN** gotest summary runs a package with passed and skipped tests
- **THEN** the headline counts the passed tests and names the skipped ones
- **AND** the Markdown headline does not say All
- **AND** the GitHub step summary carries the Markdown headline

#### Scenario: A run in which nothing passed
- **WHEN** gotest summary runs a package whose tests are all skipped
- **THEN** the headline says no tests passed, names the skipped ones and exits 0

#### Scenario: A run with failed, passed and skipped tests
- **WHEN** gotest summary runs a package with failed, passed and skipped tests
- **THEN** the headline opens with the failed count, then the passed and the skipped

### Requirement: The headline of a run that failed with no failed test
gotest summary's first line, in its terminal and Markdown summaries and the GitHub step summary, of a run that ended with another exit code than 0 while no test and no package failed SHALL open with Run failed, that exit code and that no test failed, then the passed, skipped, not-run and vacuous counts that are not zero, and SHALL NOT say All.

#### Scenario: A run that failed with no failed test
- **WHEN** gotest summary --ci runs a package whose only problem is tests that passed without an assertion
- **THEN** the headline opens with Run failed with exit 1, says no test failed and counts the passed, skipped and vacuous tests
- **AND** the Markdown headline and the GitHub step summary open so too
- **AND** the summary of the run's saved stream opens so too

#### Scenario: A run that failed on its coverage limit
- **WHEN** gotest summary --min=100 runs a package whose tests pass and cover nothing
- **THEN** the headline opens with Run failed with exit 1, says no test failed and counts the passed test
- **AND** the Markdown headline does not say All

### Requirement: Annotations of a summary
gotest summary --github SHALL annotate a failed test at its file in its package's directory, and a package that failed to build at the path the compiler printed, which already names the file from the working directory.

#### Scenario: A package that fails to build
- **WHEN** gotest summary --github runs a package that fails to build
- **THEN** annotates the compiler's error at the file's path from the working directory

#### Scenario: A failed test
- **WHEN** gotest summary --github runs a package with a failed test
- **THEN** annotates the failure at the test file in its package's directory

### Requirement: The annotation of a run that failed with no failed test
gotest summary --github SHALL give a run that ended with another exit code than 0 while no test and no package failed one error annotation without a file, titled gotest run failed, naming the exit code and, for exit code 1 with tests that passed without an assertion, how many did; any other such run's annotation points to the run's own output.

#### Scenario: A run that failed with no failed test
- **WHEN** gotest summary --github --ci runs a package whose only problem is tests that passed without an assertion
- **THEN** writes one error annotation without a file, naming exit 1 and the 5 tests that passed without an assertion

#### Scenario: A run that failed on its coverage limit
- **WHEN** gotest summary --github --min=100 runs a package whose tests pass and cover nothing
- **THEN** writes one error annotation without a file, naming exit 1 and the run's own output

### Requirement: A run's result as an in-toto predicate
`gotest summary --input=<stream> --format=intoto-test-result` SHALL print the in-toto test-result predicate, v0.1, of the run the stream records: FAILED when a test or package failed or the run did not exit 0, WARNED when a test passed without an assertion, else PASSED; each leaf test as `<package>.<test>` in its list; the CLI and Go versions and the arguments from the manifest; the Actions run's url under GitHub Actions. A stream without a manifest SHALL exit 2.

#### Scenario: The predicate of a failed run
- **WHEN** summary writes the test-result predicate of a stream whose run failed a test and passed one without an assertion
- **THEN** prints result FAILED with the failed test in failedTests, the one without an assertion in warnedTests and the others in passedTests
- **AND** names the CLI version, the Go version and the arguments the manifest records in its configuration

#### Scenario: The predicate of a passed run in GitHub Actions
- **WHEN** summary writes the test-result predicate of a stream whose run passed, under GitHub Actions
- **THEN** prints result PASSED and the url of the Actions run

#### Scenario: A stream gotest did not write
- **WHEN** summary writes the test-result predicate of a stream without a run manifest
- **THEN** exits 2 naming --events-file on stderr, with nothing on stdout

### Requirement: The predicate of a failed run exits 0
`gotest summary --format=intoto-test-result` SHALL exit 0 for a run that failed: the result is the document's.

#### Scenario: The predicate of a run that failed only on its policy
- **WHEN** summary writes the test-result predicate of a stream whose run failed only on tests that passed without an assertion
- **THEN** exits 0 and prints result FAILED with those tests in warnedTests

### Requirement: Hooks that call t.T() where it is nil
gotest SHALL refuse with exit 2 a suite whose hook calls t.T() where its wrapper makes it nil: every hook under a benchmark method, BeforeAll and AfterAll under a fuzz method. One error names every such hook in source order, at the first. It reads the hook's own body, closures and aliases of t included, not the helpers it calls, and accepts a call whose result is checked for nil. The cases are the table in `tests/conformance/cli/rejections_suite_test.go`.

#### Scenario: Several hooks call t.T()
- **WHEN** several hooks call t.T() where their wrapper makes it nil
- **THEN** fails with exit 2 and one error on stderr that names every such hook in source order, located at the first

#### Scenario: t.T() reached other than by a plain call
- **WHEN** a hook reaches t.T() through parentheses, an alias of t or a method value
- **THEN** refuses it with exit 2 like a direct call

#### Scenario: A fuzz suite's per-input hooks
- **WHEN** a fuzz suite's BeforeEach and AfterEach call t.T()
- **THEN** runs the suite, each input with a real *testing.T

#### Scenario: A guarded call
- **WHEN** a hook checks t.T() for nil before it uses it
- **THEN** runs the suite

### Requirement: Generated files are the run's own
The files a run generates for its packages SHALL be the run's own: runs that share a cache SHALL never share or remove each other's, and a --debug run SHALL keep its own for inspection. A coverage profile the run needs and the user did not name SHALL lie in a work directory stamped as the run's own, so a later run removes it if this one is killed.

#### Scenario: Runs sharing a cache
- **WHEN** 16 runs of one package start at once and share one cache
- **THEN** passes every run

#### Scenario: A run ends
- **WHEN** a run ends
- **THEN** leaves none of the files it generated behind

#### Scenario: A --debug run ends
- **WHEN** a --debug run ends
- **THEN** names its overlay on stderr and keeps it

#### Scenario: A run with a coverage minimum ends
- **WHEN** a run given --min and no -coverprofile ends
- **THEN** leaves no coverage profile in the temp directory

### Requirement: Where a run's time went
A --debug run SHALL follow its own output on stderr with one line naming how long it spent discovering, generating, compiling, running and reporting, and in total; only the coverage verdict of a run given --min may come after it, and is not counted in it. Compiling overlaps running, so the line gives each span, not a sum. A run without --debug SHALL print no such line.

#### Scenario: A --debug run
- **WHEN** a passing package is run with --debug
- **THEN** the last line of stderr names the six spans as durations
- **AND** compile is no longer than run, and the others add up to no more than the total

#### Scenario: A run without --debug
- **WHEN** the package is run without --debug
- **THEN** stderr names no phases

### Requirement: The test binary cache
A run's start SHALL evict from the test binary cache the binaries of a checkout that no longer exists, those unused for 7 days, then the least recently used until the cache is at most 5 GiB, and an eviction SHALL never fail a run or take a binary a run is linking or copying. A run SHALL reuse a cached binary only when it still has the size and checksum recorded when it was last linked; one that does not, or has no record, SHALL be linked again.

#### Scenario: A checkout that no longer exists
- **WHEN** a cache key records a checkout that no longer exists
- **THEN** a run removes its binaries

#### Scenario: A binary unused for 7 days
- **WHEN** a cached binary has not been used for 7 days
- **THEN** a run removes it and keeps the binaries used since

#### Scenario: A cached binary damaged since it was linked
- **WHEN** a cached test binary is truncated, or zero-filled at its end, after a run linked it
- **THEN** the next run links it again, says so on stderr, and passes

#### Scenario: A cached binary no run recorded
- **WHEN** a cached test binary has no record beside it
- **THEN** the next run links it again without a word and records it

### Requirement: Packages a run builds
A run SHALL build a suite package only when it dispatches one of its suites. A package whose suites -run, -skip, a group flag or focus all leave out SHALL be reported as go test reports a package that ran no tests, without being built, so a build or vet failure in it is not that run's.

#### Scenario: A package the filter leaves out
- **WHEN** -run names a suite of one package and another package's suite fails vet
- **THEN** exits 0 and reports the other package as having no tests to run

#### Scenario: The same packages without the filter
- **WHEN** the two packages are run without -run
- **THEN** exits 2 and reports the vet finding under its package

### Requirement: Suite processes at once
A run SHALL start at most GOMAXPROCS suite processes at once, half of that under -race, -msan or -asan, and exactly the number -p gives when -p is given, whatever GOMAXPROCS is. The default --parallel budget SHALL be twice that number.

#### Scenario: -p above GOMAXPROCS
- **WHEN** three suites that each wait for the other two are run with -p 3 and GOMAXPROCS=1
- **THEN** all three pass

#### Scenario: No -p
- **WHEN** the same suites are run with GOMAXPROCS=1 and no -p
- **THEN** they do not all run at once, so at least one fails waiting

### Requirement: Building several packages
A run SHALL build its packages together and report each build failure under the package it belongs to, with the diagnostics go test prints for that package alone. A package that built SHALL run whether or not another failed, and SHALL start as soon as its binary is built or confirmed up to date where the platform lets gotest see that. Two packages whose import paths end in the same element SHALL both be built and run.

#### Scenario: Two packages that fail vet beside one that passes
- **WHEN** two packages each fail vet and a third passes
- **THEN** exits 2, reports each finding under its own package and runs the third

#### Scenario: A suite whose fixture's package does not compile
- **WHEN** a suite binds a shared fixture from a package that does not compile, and another package passes
- **THEN** exits 2, fails the suite's package as a build failure with the fixture package's diagnostics and runs the other

#### Scenario: Packages that share their last path element
- **WHEN** two packages named util are run together
- **THEN** both run and pass

### Requirement: Packages go rebuilt run first
Of the packages whose binaries are ready at once, the suites of those go rebuilt SHALL start before the suites of those whose cached binary go confirmed up to date, so after an edit the package changed reports first.

#### Scenario: One package edited after a run
- **WHEN** four packages ran once, the last of them is edited, and they run again with -p 1
- **THEN** the edited package's suite runs first

### Requirement: How test binaries are linked
A run SHALL link its test binaries without the symbol table and debug information, as go test does, unless -ldflags is given as an argument or in GOFLAGS, a -cpuprofile, -memprofile, -blockprofile or -mutexprofile flag is given, or --debug keeps the binaries.

#### Scenario: A plain run
- **WHEN** a package is run with no link or profile flag
- **THEN** its test binary carries no debug information

#### Scenario: A run that writes a CPU profile
- **WHEN** the package is run with -cpuprofile
- **THEN** its test binary carries debug information

#### Scenario: Link flags in GOFLAGS
- **WHEN** GOFLAGS sets -ldflags=-X for a variable the test prints
- **THEN** the test prints the value and the binary carries debug information

### Requirement: A run never executes a stale binary
A run SHALL execute a test binary built from the sources, build tags and link flags it was given, whatever an earlier run left in the cache. A cached binary the go command neither rebuilt nor found up to date in this run SHALL NOT be executed: its package is built again without the cache.

#### Scenario: A dependency changes and changes back
- **WHEN** a dependency's source is changed, run, and restored
- **THEN** each run prints the value its sources hold

#### Scenario: A test file changes and changes back
- **WHEN** a test file is changed, run, and restored
- **THEN** each run prints the value its sources hold

#### Scenario: Build tags as an argument and in GOFLAGS
- **WHEN** a run is given a build tag by -tags, then by GOFLAGS, then none
- **THEN** each run executes the binary built for its tags

#### Scenario: Link flags as an argument and in GOFLAGS
- **WHEN** a run is given -ldflags=-X as an argument, then in GOFLAGS, then none
- **THEN** each run prints the value it was given

#### Scenario: Vet after a run without it
- **WHEN** a package with a vet finding is run with -vet=off and then without
- **THEN** the second run reports the finding

#### Scenario: Runs at once over one cache
- **WHEN** three runs of one package start at once on an empty cache
- **THEN** all pass and leave no temporary file in the cache

#### Scenario: Runs at once with build tags in GOFLAGS
- **WHEN** two runs of one package start together over one cache, one with a build tag in GOFLAGS
- **THEN** each executes the binary built for its own tags

#### Scenario: A filtered run before a full one
- **WHEN** a run that -run narrows to one package is followed by an unfiltered run
- **THEN** the second run builds and runs the other package

### Requirement: A run builds for the go command's target platform
A run SHALL execute a test binary built for the target platform it was given, the go command's GOOS and GOARCH from the environment or go's env file: test binaries are named, built and cached for it, apart from every other platform's. gotest starts each binary on the host, or under -exec; a binary the host cannot start fails its suites with exit 2, naming the platform it was built for. The scenario below gives GOOS=linux on a Windows host and GOOS=windows on any other.

#### Scenario: A target platform the host cannot execute
- **WHEN** a test file is changed after a passing run and the next run is given another operating system as GOOS
- **THEN** exits 2 with each suite reported as not started and the platform its binary is built for named on stderr, and prints nothing the cached binary would
- **AND** leaves the cached binary of the host's platform as the passing run left it

### Requirement: Clearing the test binary cache
gotest clean --cache SHALL remove every cached binary no run is linking or copying, with its lock and record, and say how many.

#### Scenario: Clearing the cache
- **WHEN** gotest clean --cache runs
- **THEN** removes every cached binary no run is using and says how many
- **AND** refuses a package beside the flag with exit 2

### Requirement: Saving the event stream
A run given --events-file SHALL write to that file byte for byte the go test -json stream it prints, and SHALL change none of its other output, coverage or exit code. Each event SHALL reach the file when it reaches stdout, a suite's events when its process ends or, under --live, as written, so a run stopped or killed leaves every event written before, each line whole. summary --input SHALL render the file as the run's summary and exit as the run did.

#### Scenario: A -json run with --events-file
- **WHEN** a -json run is given --events-file
- **THEN** writes the bytes it prints to the file, making its directories

#### Scenario: Reading the file back
- **WHEN** a summary run's --events-file is read back with summary --input
- **THEN** renders the summary the run rendered, with its exit code

#### Scenario: Nothing else changes
- **WHEN** a summary with annotations and coverage is run with and without --events-file
- **THEN** prints, annotates, covers and exits the same

#### Scenario: A path that cannot be written
- **WHEN** --events-file names a path that cannot be written
- **THEN** exits 2 naming the flag before any package is built

#### Scenario: A run that does not pass
- **WHEN** a -json run that does not pass is given --events-file
- **THEN** writes its stream to the file, verdict included, and exits as without it

#### Scenario: A stopped run
- **WHEN** a -json run with --events-file is stopped while a suite holds
- **THEN** keeps the events of the suites that ended before the stop, each line whole
- **AND** writes the stopped suite's events too, as -json prints them
- **AND** ends with the run booked as interrupted, then closed with exit code 130

#### Scenario: A killed run
- **WHEN** a -json run with --events-file is killed while a suite holds
- **THEN** keeps the events of the suites that ended before the kill, each line whole

### Requirement: A live event stream
A -json run given --live, or made under GOTEST_LIVE=1, SHALL write each event of a suite process when the process writes it, each line whole, not when the process ends. The events SHALL be those it writes without, each suite's in its own order; nothing SHALL order two suites' events, and a package's verdict SHALL come after its last suite ended. --live SHALL be refused with exit 2 without -json; the variable SHALL change no other run.

#### Scenario: Two suites that hold
- **WHEN** a -json run is given --live while each of its two suites holds after its first method
- **THEN** writes each suite's first pass on stdout before either suite ends
- **AND** writes the package's verdict only after both suites ended
- **AND** writes each suite's events once each, in the order the suite wrote them, every line one whole event
- **AND** writes the events file byte for byte as stdout

#### Scenario: The variable
- **WHEN** a -json run is made under GOTEST_LIVE=1 while its suites hold
- **THEN** writes each suite's first pass on stdout before either suite ends

#### Scenario: A text run
- **WHEN** --live is given without -json
- **THEN** refuses it with exit 2, naming -json

#### Scenario: A method that hangs past --timeout
- **WHEN** --timeout expires in a --live run while one suite's method hangs after the other suite ended
- **THEN** names the hanging method in the stream with the line that names the deadline

### Requirement: What a run says it was
A -json run, and the run spec or summary renders, SHALL open its go test -json stream with a start event of the package `gotest run`, marked RunLevel, whose `Manifest` holds `Version` (the CLI's), `GoVersion` (the go command's), `Args`, `Commit` and `Dirty` (the checkout's full commit ID and whether it has uncommitted changes) and `Agent`, the coding agent the run is made under. A fact the run cannot learn SHALL be left out and SHALL NOT fail the run.

#### Scenario: A run in a checkout
- **WHEN** a -json run is made in a checkout
- **THEN** opens the stream with a RunLevel start of gotest run naming the CLI's version, the go command's version and the run's arguments
- **AND** names the checkout's commit and whether it has uncommitted changes

#### Scenario: A run outside a checkout
- **WHEN** a -json run is made outside a checkout
- **THEN** names no commit and no dirty flag, and exits 0

### Requirement: The agent a run is made under
A run's agent SHALL be named by the first row of the [agent table](../../docs/coding-agents.md#agents-gotest-recognises) whose variable the run's environment sets to the row's value, or to any non-blank value where the row names none: by the row's agent, or by the variable's value for `AI_AGENT`. `AI_AGENT` set to `0`, `false`, `no` or `off`, in any case, SHALL match no row, and the table SHALL be read on past it. A run no row matches SHALL name no agent.

#### Scenario: A run under an agent
- **WHEN** a -json run is made under an agent
- **THEN** names the agent AI_AGENT names, and claude-code under CLAUDECODE=1 alone
- **AND** names no agent without either

#### Scenario: A run under Codex
- **WHEN** a -json run is made with no AI_AGENT under CODEX_CI=1, or with CODEX_THREAD_ID set
- **THEN** names the agent codex
- **AND** a text run made so prints agent output and says on stderr which variable turned it on

#### Scenario: A run under any agent the table names records that name
- **WHEN** a -json run is made with no AI_AGENT under a row of the agent table alone
- **THEN** names the agent that row names

#### Scenario: A falsey AI_AGENT
- **WHEN** a -json run is made under AI_AGENT=0
- **THEN** names no agent, and a text run made so prints go test's text
- **AND** names claude-code when CLAUDECODE=1 is set too

### Requirement: What a run says it judged
The stream's last event SHALL be the verdict of `gotest run`, `pass` for exit code 0 and `fail` for any other, whose `Result` holds `ExitCode`; `Packages`, the other packages by their last verdict; `Tests`, every test verdict, subtests included; and `NotRun`, the declared units the census found without a verdict, only when the census judged the run. A stopped run SHALL close its stream so too.

#### Scenario: The end of a run
- **WHEN** a -json run of a failing and a passing package ends
- **THEN** closes the stream with a fail of gotest run carrying exit code 1, one package passed and one failed, two tests passed and two failed
- **AND** a passing run closes it with a pass carrying exit code 0 and 0 units not run

#### Scenario: A run the census does not judge
- **WHEN** a -json run is narrowed with -run
- **THEN** closes the stream with no count of units not run

### Requirement: The vacuous count a run closes with
The `Result` of the stream's last event SHALL hold `Vacuous`, how many tests passed without an assertion and declared no means, only when a test of the run reported its count.

#### Scenario: A run that counts vacuous passes
- **WHEN** a -json run holds tests that passed without an assertion
- **THEN** closes the stream with their count as Vacuous
- **AND** a run whose tests reported no count closes it with no Vacuous

### Requirement: The behaviors a run counts
The `Result` of the stream's last event SHALL hold `Behaviors`, the verdicts of the tests that had no tests of their own except successful wrappers and traversal-only passes, and of each test that failed while none of its own did, a fuzz target by its own verdict and no input it replays, a test run again under -count once for each run, and each declared unit the census found without a verdict as one failed.

#### Scenario: A failing It
- **WHEN** a -json run of a method with one When and two Its ends, one It failing
- **THEN** closes the stream counting one behavior passed and one failed
- **AND** four tests failed

#### Scenario: A method that fails after its Its
- **WHEN** a -json run's method fails after its two Its passed
- **THEN** counts the method as one failed behavior beside the two passed

#### Scenario: A run given -count=2
- **WHEN** a -json run of a method with one When and two Its is given -count=2
- **THEN** counts each It twice and no When, method or suite

#### Scenario: A method the census finds without a verdict
- **WHEN** a -json run's suite process exits 0 inside a method after one of its Its failed
- **THEN** counts the It and the method as two failed behaviors, the method not run

#### Scenario: Fuzz targets that replay inputs
- **WHEN** a -json run of a test beside two fuzz targets ends, one replaying four passing inputs, the other three of which two fail
- **THEN** counts each target as one behavior, 2 passed and 1 failed
- **AND** 12 tests passed and 3 failed

### Requirement: The behaviors a text run counts
A text run SHALL count the behaviors a -json run of its suites counts, from what its suite processes report. Without a positive -run or --exact, it omits subtests started through t.T().Run unless they failed. A suite process that says hello with a version below 3, or none, reports no skipped test, and a text run that holds one SHALL count no behaviors.

#### Scenario: A text and a -json run of one suite
- **WHEN** a text and a -json run of a package whose Its pass, fail and skip, and whose FailFast suite skips a method, end
- **THEN** both count 6 behaviors passed, 3 failed and 2 skipped

#### Scenario: Subtests started through t.T().Run
- **WHEN** a text and a -json run of a suite whose method runs two passing subtests through t.T().Run end
- **THEN** the -json run counts both subtests and the text run neither

#### Scenario: A text and a -json run of fuzz targets
- **WHEN** a text and a -json run of a test beside two fuzz targets end, one replaying four passing inputs, the other three of which two fail
- **THEN** both count 2 behaviors passed and 1 failed

#### Scenario: A suite process that says hello with version 2
- **WHEN** a text run's suite process says hello with version 2
- **THEN** records no behaviors
- **AND** ends stderr with a closing line that counts no tests

### Requirement: The run a document renders
spec and summary --format=json SHALL name the run they render in `run`, right after `version`: its `version`, `goVersion`, `args`, `commit`, `dirty`, `agent` and `exitCode`, as the run's events hold them, the exit code left out for a stream the run did not close. A document of a stream without the run's start SHALL hold no `run`.

#### Scenario: A live run's document
- **WHEN** spec --format=json renders a live run of a failing package
- **THEN** its run names the commit, the go command's version and exit code 1, after version
- **AND** summary --format=json of the run's saved stream names the same run

#### Scenario: A document of go test's own stream
- **WHEN** spec --format=json renders a stream go test wrote
- **THEN** holds no run

### Requirement: A replayed stream's exit code
spec and summary given --input SHALL exit as the run the stream records ended: with the `ExitCode` of the `Result` that closes it when that is not 0, the greatest of them when the stream holds several closed runs, and --format=json SHALL name that code as the run's `exitCode`. --render-only SHALL exit 0 whatever the run did.

#### Scenario: A run that failed only on its policy
- **WHEN** the saved stream of a --ci run that failed only on tests that passed without an assertion is replayed
- **THEN** summary --input and spec --input exit 1, as the run did, and 0 with --render-only

#### Scenario: A run that ended with another code
- **WHEN** the saved stream of a run that ended with exit code 2 or 130 is replayed
- **THEN** summary --input and spec --input exit with that code

#### Scenario: A stream of several closed runs
- **WHEN** a stream holds a run that failed only on its policy and a later run that passed
- **THEN** summary --input and spec --input exit 1
- **AND** summary --format=json names exit code 1 as the run's
- **AND** the test-result predicate of the stream says FAILED

### Requirement: A replayed stream without a closing result
When no closed run ended with another code than 0, or the stream holds no closing Result, as one an older gotest or go test wrote and one filtered of its RunLevel events do, spec and summary given --input SHALL exit by the verdicts the stream holds: 2 when a package failed to build or the stream holds no verdict to report (no test events, or a package it opened never reported), 1 when a test or a package failed, else 0.

#### Scenario: A stream without a closing result
- **WHEN** a stream that go test wrote, or gotest wrote and a filter stripped of its RunLevel events, is replayed
- **THEN** exits 1 when it holds a failed test and 0 when it holds none

#### Scenario: A run that did not close its stream
- **WHEN** the saved stream of a run that never closed it is replayed
- **THEN** exits 2, naming gotest run as the package without a verdict

### Requirement: A suite cut short by --timeout
A suite process an expired --timeout stopped SHALL fail its package on the text, -json and spec pipelines, whatever its tests reported: a method that returned when its context ended did not finish. The FAIL line of the run SHALL name the suite when no method was still running. An interrupt SHALL keep the tests' own verdicts, as the lifecycle spec states. A method running when the stop came SHALL be booked failed in the stream with the line that names the deadline.

#### Scenario: A method that returns when its context ends
- **WHEN** --timeout expires while a method waits for its context to end, and the method then returns
- **THEN** fails the package and the run with exit 1, on the text and -json pipelines
- **AND** names the suite in the run's FAIL line, on stderr and in the stream

### Requirement: Every run executes its tests
A run SHALL execute every suite it selects, whether or not anything changed since the last run, and SHALL mark no package as cached.

#### Scenario: Nothing changed between two runs
- **WHEN** a package is run twice with nothing changed in between
- **THEN** the second run executes its tests again and marks nothing cached

### Requirement: Agent output
A text run SHALL print for a coding agent when --agent is given, else when GOTEST_AGENT turns it on, else when the run's manifest would name an agent; --agent=false and GOTEST_AGENT=0 SHALL turn it off whatever is detected. It SHALL say so first on stderr, naming what turned it on and how to turn it off, print on stdout only the output of what failed, whole, and then the closing line, and exit as the text run does.

#### Scenario: A failing run under an agent
- **WHEN** a text run of a failing and a passing package is made under CLAUDECODE=1
- **THEN** prints on stdout the failing method's output and no line of the passing package
- **AND** ends stdout with the closing line naming FAIL, exit 1, the tests counted and the command that reruns the failures
- **AND** says first on stderr that agent output is on under CLAUDECODE=1 and that GOTEST_AGENT=0 turns it off

#### Scenario: Agent output turned off
- **WHEN** a text run under CLAUDECODE=1 is given --agent=false, or GOTEST_AGENT=0
- **THEN** prints go test's text, the passing package's ok line included, and no word of agent output

#### Scenario: Agent output asked for
- **WHEN** a text run with no agent variable is given --agent, or GOTEST_AGENT=1
- **THEN** prints no ok line and ends stdout with the closing line

### Requirement: The closing line
A text run that reaches its packages SHALL end with one line: `gotest:`; PASS for exit 0 with a behavior passed, or a package if it counts none, EMPTY for exit 0 with none, else FAIL; `exit` and the code; the behaviors passed, failed, skipped and not run if it counts them, else those not run if any; then those vacuous if any; the packages passed, failed and skipped; after an agent's failed run, `rerun:` and the command. It SHALL end stdout under agent output, else stderr before --debug's phases.

#### Scenario: A passing text run
- **WHEN** a text run of a passing package ends
- **THEN** prints on stdout go test's text alone
- **AND** ends stderr with the closing line naming PASS, exit 0, 1 test passed and 1 package passed

#### Scenario: A run with vacuous passes
- **WHEN** a run of a package with 5 tests that passed without an assertion ends
- **THEN** a text run ends stderr with the closing line naming PASS, exit 0 and 5 tests vacuous
- **AND** under agent output with --ci ends stdout with the closing line naming FAIL, exit 1 and 5 vacuous after the tests not run

#### Scenario: The tests a closing line counts
- **WHEN** a text run of a package whose Its pass, fail and skip, and whose FailFast suite skips a method, ends, under agent output and without
- **THEN** both end with the closing line counting 6 tests passed, 3 failed and 2 skipped

### Requirement: The census in a text run
A text run SHALL take the census of a -json run, under its rules: a function gotest generated that its suite process, exiting 0, neither reported on its channel nor closed with its result line, as under a TestMain that never calls m.Run or an -exec that never starts it, ran none of its declared units, and the run SHALL exit 2, naming each on stderr as -json does. No run's census SHALL judge a run given -count=0 or -h after -args, and a --failed run's SHALL judge only the units it reruns.

#### Scenario: A suite binary that never runs its tests
- **WHEN** a text run's suite binary exits 0 having run nothing, under a TestMain that never calls m.Run or under -exec true
- **THEN** fails with exit 2, naming on stderr the suite's declared test as never ran
- **AND** the closing line counts 1 test not run

#### Scenario: A run given -count=0
- **WHEN** a text or a -json run is given -count=0
- **THEN** passes, noting that the census was skipped

### Requirement: What a suite process reports
A suite process SHALL tell the runner on its channel, as each function gotest generated for it ends, that it ended and whether it passed, failed or was skipped, a suite its guard skips included. A function the process reported SHALL count as run in a text run's census whatever the process printed: a last line without its newline, a replaced os.Stdout, or output after the result line. A function it did not report counts by the result line alone.

#### Scenario: Output that hides the result line
- **WHEN** a text run's passing suite hides its result line
- **THEN** passes each with exit 0 and no census failure

#### Scenario: A process that ends before its function does
- **WHEN** a text run's suite process exits 0 from inside its last test
- **THEN** fails with exit 2, naming on stderr both of the suite's declared tests as never ran

### Requirement: A failure a binary exits 0 over
A suite process that reports a failed function and exits 0, as under a TestMain that calls m.Run and exits 0 whatever it returned, SHALL fail its package and the run with exit 1, in every output mode, saying on stderr that the suite failed and its binary exited 0. A process whose runtime reports no function is judged by its exit code alone.

#### Scenario: A TestMain that exits 0 over a failed test
- **WHEN** a TestMain calls m.Run and exits 0 over a failed test
- **THEN** a text run fails the package and exits 1, saying on stderr that the suite failed and its binary exited 0
- **AND** a -json run closes the stream with a fail carrying exit code 1 and one package failed
- **AND** under agent output the closing line names FAIL and exit 1

### Requirement: A runtime that reports nothing
A suite process whose runtime says hello with version 1 reports no function: it is older than v1.42.0. A text run's census SHALL count each of its functions as run, whatever it printed, and the run SHALL say once on stderr, in every output mode, how many suite processes ran on such a runtime and what it does not report: the census, tests that pass without an assertion, and Each rows past a failing one. A process that says no hello is held to its result line, which may end a longer line.

#### Scenario: A suite process that says hello with version 1
- **WHEN** a text run's suite process says hello with version 1 and ends stdout without a newline
- **THEN** passes with exit 0 and no census failure
- **AND** says once on stderr that 1 suite process ran on a runtime older than v1.42.0
- **AND** a run whose suite process reports says nothing of an older runtime

#### Scenario: A suite process that says no hello
- **WHEN** a text run's suite, under an -exec wrapper that closes descriptor 3, ends stdout without a newline
- **THEN** passes with exit 0 and no census failure

### Requirement: A run's record
A test run, a -json run, spec and summary SHALL record, when they run their packages, their manifest, their result and the units they failed in `runs/<key>/last.json` under the gotest cache, the key a hash of the working directory, replacing the record before it, but as a --changed run keeps it, and writing nothing into the module. A text run, which keeps no test verdicts, SHALL record the behaviors it counts and no test counts, never zeros for counts it does not have.

#### Scenario: The record of a failing run
- **WHEN** a text run of a failing package ends
- **THEN** its record names the failing method and exit code 1
- **AND** its record holds the behaviors it counted and no test counts
- **AND** the module holds no file it did not hold before

### Requirement: Rerunning what failed
--failed SHALL rerun only what the working directory's last run failed by its record: each failed method, a suite or fuzz target failed without a failed method, a package that failed whole and the method of a vacuous pass that failed a --ci run, of the packages given, else of the record's, in a text or -json run, spec or summary. It SHALL refuse -run and -list, and run nothing and exit 2, saying why on stderr, without a record, after a run that failed nothing and when no package given failed.

#### Scenario: Rerunning a failed method
- **WHEN** --failed follows a run in which one method of a suite failed and one passed, beside a passing package
- **THEN** runs only the failed method and exits 1
- **AND** -json --failed streams the failed method's verdict and no other method's
- **AND** spec --failed renders the failed method and no other

#### Scenario: Rerunning after vacuous passes
- **WHEN** --failed follows a --ci run that failed only on tests that passed without an assertion
- **THEN** runs only their methods and exits 1

#### Scenario: Nothing to rerun
- **WHEN** --failed is given without a record, after a run that failed nothing, or with a package that did not fail
- **THEN** runs nothing and exits 2, saying why on stderr

### Requirement: A failure whose test is gone
--failed SHALL run nothing and exit 1, naming the failures on stderr, when a failure it would rerun in a package given names no test that package declares any more: rerunning it would run nothing and pass.

#### Scenario: A failure whose test is gone
- **WHEN** --failed follows a run of which a failed method was renamed since
- **THEN** runs nothing and exits 1, naming on stderr the failure that names no test any more
- **AND** spec --failed and summary --failed exit 1 with the same line

### Requirement: A package's input hash
A run SHALL stamp each package's verdict event in the -json stream with `InputHash`, a digest of the source the verdict judged: the files of the package and of each package it reaches in a main module, generated files aside, with what they embed; the testdata trees of its directory and of those above it in its module; every other module's version; the go, toolchain and godebug lines of go.mod and go.work; the build flags, Go version, platform and CLI version.

#### Scenario: A run's input hashes
- **WHEN** a -json run is made with -tags
- **THEN** stamps each package's verdict event with an InputHash and no test event with one
- **AND** spec --format=json of the stream gives each package its inputHash

#### Scenario: Editing what a package reads
- **WHEN** a file of a package's dependency in its module, a file it embeds or a file of its testdata changes after a run
- **THEN** spec --check-fresh of the run's stream marks that package stale
- **AND** marks current a package that reads none of them

#### Scenario: Other build flags
- **WHEN** one package is run with and without -tags
- **THEN** its two verdicts carry two hashes

### Requirement: Links and special files under testdata
The input hash SHALL read a testdata tree through its links: a link to a file as the file's bytes, a link to a directory, testdata itself included, as that directory's tree at the link's place, and a link back to a directory it is already inside as the link alone. It SHALL open no file that is not a regular one: a named pipe, a socket or a device, linked or not, counts by its place alone, and a run with one under testdata ends as without it. Its scenarios are bound on Unix.

#### Scenario: A directory linked into testdata
- **WHEN** a file changes after a run that a package's testdata reaches through a link to a directory, or through a testdata that is such a link
- **THEN** --changed runs each such package again, and no other
- **AND** spec --check-fresh of the earlier run's stream marks them stale and the others current

#### Scenario: A named pipe under testdata
- **WHEN** a run is made of packages one of whose testdata holds a named pipe
- **THEN** exits 0 with its stream closed, each package's verdict stamped with an InputHash
- **AND** --changed after it runs nothing, and only that package once a file beside the pipe changed

#### Scenario: Links back into their own tree
- **WHEN** a run is made of a package whose testdata holds two links to the directory that holds them
- **THEN** exits 0 with its stream closed, the package's verdict stamped with an InputHash

### Requirement: What an input hash cannot see
The input hash SHALL cover nothing else: environment variables, the network, the clock and the files a test reads outside those trees are not in it, so a hash proves only that the source a verdict judged is the source the tree holds. The run's manifest SHALL name in `Build` the build flags the hashes cover.

#### Scenario: A file the hash does not cover
- **WHEN** a file the package's test reads outside its testdata trees changes after a run
- **THEN** spec --check-fresh of the run's stream marks the package current
- **AND** the run's manifest names its -tags in Build

### Requirement: What a run sees its tests read
A run SHALL give each suite process the test log go test gives a test binary and keep in the record, as each package's `Inputs`, what its suite processes read in its module: each environment variable by name and a digest keyed by the gotest cache, never its value; each file by its place there and a digest of its bytes, a directory listed of its entries, a place stat'ed of what is there. A variable the run sets, PWD, GOTEST_CI, the null device and a path outside the module SHALL not count.

#### Scenario: What a record keeps of what a test read
- **WHEN** a run's test reads an environment variable, a file beside it and a file elsewhere in its module
- **THEN** its record keeps the variable's name with a digest and never its value
- **AND** keeps both files by their place in the module and no file outside it

### Requirement: Inputs that cannot all be seen
A package's `Inputs` SHALL name in `Blind` why what its tests read cannot all be seen: a suite process of it started a program, bound a shared fixture, ran under -exec, was given a test log of the user's, wrote no whole log, was cut short or ran a benchmark; a file it read changed while it ran; or its runtime cannot say whether it started a program.

#### Scenario: A test that starts a program
- **WHEN** a run's test starts a program, as a passing one beside it does not
- **THEN** its record names in Blind that a program started, and nothing for the other

### Requirement: Checking a stream against the tree
spec and summary given --input and --check-fresh SHALL hash the stream's packages in the working tree under the build flags its manifest names, and mark each `current` when the hash is its InputHash, `stale` when it differs or the package is gone, `unknown` without one: in the JSON as the package's `freshness` beside its `inputHash`, counted in the stats' `stale`, and beside the package in text and Markdown. It SHALL change no exit code, and SHALL need --input.

#### Scenario: A stream checked against the tree
- **WHEN** spec --check-fresh reads a run's stream after one of its packages changed, and go test's own stream
- **THEN** its JSON marks the changed package stale and the others current, counting 1 stale
- **AND** marks the package of go test's stream unknown
- **AND** the terminal and Markdown spec and the summary mark the stale package, and exit as without --check-fresh

#### Scenario: A live run asked to check
- **WHEN** spec or summary is given --check-fresh without --input
- **THEN** refuses with exit 2, naming --input

### Requirement: Scope of a suite result
A test run SHALL record wrapper scope and reason in the closing event's `Result.Suites` and the saved record. Spec, summary and runs SHALL show scope separately from the verdict: `complete` for a whole wrapper, `filtered` for selection, `guarded` for a SuiteGuard, `interrupted` for a stop or deadline, and `incomplete` for other known omissions. Missing scope evidence SHALL be `unknown`.

#### Scenario: A selected table row
- **WHEN** a passing suite run selects a single table row with -run
- **THEN** the stream, record listing, spec and summary identify the suite as filtered and the stream holds only the selected row's verdict

#### Scenario: A guard stops the suite
- **WHEN** a test suite's guard returns a reason
- **THEN** the suite's passing package verdict does not make the suite complete and the scope gives its guard reason

#### Scenario: A suite stops before its verdict
- **WHEN** the run deadline stops a running suite
- **THEN** the saved suite scope is interrupted with the deadline as its cause

#### Scenario: An older passing stream
- **WHEN** spec and summary render a passing stream whose run holds no suite scopes
- **THEN** they show unknown suite scope

### Requirement: Reusing a historical pass locally
Spec and summary with --input and --check-fresh, and runs, SHALL report local reuse separately from source freshness. Local passes SHALL use --changed's scope, mode and observed-input rules. Reuse without a matching local record SHALL be unavailable. A pass that cannot be reused SHALL explain why and give a package rerun command with the recorded build flags. Checks SHALL preserve exit codes. Portable events SHALL carry no local observations.

#### Scenario: A local test input changes
- **WHEN** a saved passing stream and its local record are inspected before and after changing only an observed environment variable
- **THEN** source freshness still matches but all three views recommend rerunning the package because its inputs changed, as --changed does
- **AND** a copy inspected without the local record has unavailable local reuse

### Requirement: Running what changed
--changed SHALL run, of the packages given, those of which neither a kept verdict nor the working directory's record holds a verdict as current: of their input hash, of all their tests, passed, under a mode that covers the run's, with inputs unchanged. Without a record or a kept verdict of a package given it SHALL run every package and say so on stderr. Beside --failed a package chosen only for its failure SHALL rerun only what failed. It SHALL work in a text or -json run, spec and summary.

#### Scenario: A run after a change
- **WHEN** --changed follows a run, after a file two of its packages read changed
- **THEN** runs those two packages and the one that failed, and not the one unchanged
- **AND** -json and spec --changed hold no verdict of the unchanged package

#### Scenario: After a narrowed run
- **WHEN** --changed follows a --changed run that -run narrowed
- **THEN** runs again the packages the narrowed run ran, and none it left out

#### Scenario: Without a record
- **WHEN** --changed is given in a working directory without a record
- **THEN** runs every package and says on stderr that no run is recorded
- **AND** -json --changed lists every package in its manifest's Changed

#### Scenario: Beside --failed
- **WHEN** --changed --failed follows a run in which one method of an unchanged package failed
- **THEN** reruns only that method

### Requirement: Verdicts kept by their inputs
A run that records itself SHALL also keep each package's verdict in the gotest cache by its import path and input hash, for every checkout, with its mode, its run's start and its `Inputs`, written under a lock by a rename. A pass of a part of a package's tests SHALL not be kept; a failure SHALL drop the passes of its package and hash whose runs started before it. Each package and hash SHALL keep its newest 8, none past 30 days, and gotest clean --cache SHALL remove them.

#### Scenario: After a run of one package
- **WHEN** --changed follows a run of two packages, then a plain or a -run run of one of them
- **THEN** leaves both out

#### Scenario: A source changed and changed back
- **WHEN** --changed follows a run, a --changed run after an edit of a package's source, and the edit undone
- **THEN** leaves the package out

#### Scenario: Another checkout
- **WHEN** --changed is given in another checkout of a module a run passed in
- **THEN** leaves its packages out, saying nothing of a record

### Requirement: A kept verdict that stands
--changed SHALL hold a package current when, among the verdicts kept for its input hash, newest run first, a pass whose mode covers the run's and whose `Inputs` match what the package's tests would read now comes before any failure.

#### Scenario: A failure after a pass
- **WHEN** --changed follows a pass and then a failure of a package whose source and inputs are as they were
- **THEN** runs the package again and exits 1

### Requirement: A verdict whose inputs changed
--changed SHALL hold as current no verdict whose `Inputs` are blind or name a variable or a path whose digest differs from what a suite of the package would read now. When packages unchanged since their verdict run again for their inputs alone, it SHALL say so on stderr with their number and the first input that differs or the first reason they cannot all be seen.

#### Scenario: What a test read changed
- **WHEN** --changed follows a passing run, after an environment variable, a file beside a test or a file elsewhere in the module that one test read changed
- **THEN** runs that test's package again and exits 1, leaving the others out
- **AND** says on stderr that 1 unchanged package runs again for what its tests read, naming the variable or the file

#### Scenario: A change undone
- **WHEN** --changed follows a run, after a file a test read was changed and changed back
- **THEN** leaves the package out

#### Scenario: Inputs that cannot all be seen
- **WHEN** --changed follows a passing run of a package whose test starts a program, or one given a test log after -args
- **THEN** runs the package again, saying on stderr that what its tests read cannot all be seen and why

### Requirement: A run narrowed to what changed
A --changed run SHALL say how far it was narrowed: its manifest's `Changed` counts the packages it ran and those it left out unchanged and lists in `Packages`, sorted, the import paths of those it runs, and its closing line SHALL end its counts with `changed only:` and both numbers, or say that it found no record and all ran. Its census SHALL judge the packages it ran, never those it left out.

#### Scenario: A run that left packages out
- **WHEN** a --changed run leaves packages out as unchanged
- **THEN** ends stderr with a closing line counting the packages it ran and those unchanged
- **AND** opens its -json stream with a manifest whose Changed holds both counts
- **AND** lists in Changed the packages it runs, sorted
- **AND** closes the stream with 0 units not run

### Requirement: The packages of a record
A run's record SHALL list each package it judged with its verdict, its InputHash, its time, the mode the verdict was taken under and whether the verdict is of a part of the package's tests. A --changed run SHALL keep from the record before it the packages it did not run and their failed units, so the record holds the last verdict of every package. Writers SHALL take the checkout's lock, so runs side by side lose no package.

#### Scenario: The packages of a narrowed run
- **WHEN** a -run narrowed run of a package ends
- **THEN** its record lists the package with its verdict, its InputHash and its time, marked narrowed

#### Scenario: The record after a --changed run
- **WHEN** a --changed run leaves out packages the record before it held
- **THEN** the record keeps their verdicts and hashes beside those of the packages it ran

#### Scenario: The mode in a record
- **WHEN** a --ci -short run of a package ends
- **THEN** its record lists the package with a Mode whose Policy and Short are on
- **AND** the record of a plain run lists it with both off

### Requirement: The mode a verdict was taken under
A run's record SHALL stamp each package's verdict with its mode, `Mode`: `Policy`, whether CI mode's gates judged it, by --ci or the environment, and `Short`, whether its tests ran under -short, or -test.short after -args. --changed SHALL hold a recorded verdict as current only when its mode covers the run's: the same `Short`, and `Policy` on or the run's off, since a verdict CI mode took stands for a plain run and never the reverse.

#### Scenario: After a -short run
- **WHEN** --changed follows a -short run of a package unchanged since
- **THEN** a plain --changed run runs the package again, saying on stderr that the record does not hold its verdict under this run's -short and --ci
- **AND** a -short --changed run leaves it out

#### Scenario: CI mode and a plain run
- **WHEN** --changed follows a run of a package unchanged since, one of the two under --ci
- **THEN** after a plain run, --ci --changed runs the package again and fails on its test that passed without an assertion
- **AND** after a --ci run, a plain --changed run leaves the package out

### Requirement: A verdict without a mode
A verdict without a mode, as a record written before modes were stamped holds, or without `Inputs`, as one written before v1.44.0 holds, SHALL cover no run. When packages unchanged since their verdict run again for their mode alone, --changed SHALL say so on stderr with their number.

#### Scenario: A record without modes
- **WHEN** --changed reads a record whose packages carry no mode
- **THEN** runs every package given once, saying so on stderr
- **AND** leaves them out on the next --changed run

#### Scenario: A record without inputs
- **WHEN** --changed reads a record whose packages carry no Inputs
- **THEN** runs every package given once, saying on stderr that the record keeps none
- **AND** leaves them out on the next --changed run

### Requirement: A verdict of a part of a package's tests
A record SHALL mark a package's verdict as of a part of its tests, `Narrowed`, when the run selected among the tests by anything outside the package's own source: -run, -skip, --group or --skip-group; --failed, for every package it did not rerun whole; -count=0; -test.run, -test.skip, -test.list, -test.bench or -test.count=0 after -args, or a flag there asking the binary for its usage; and a focused suite or method anywhere among the packages given, for every package of the run.

#### Scenario: A run narrowed by focus
- **WHEN** --changed follows a run that a focused method in one package narrowed, the focus removed since
- **THEN** runs again the other package, whose failing test the focus kept from running, and exits 1

#### Scenario: A --failed run given packages
- **WHEN** --changed follows a --failed run given two packages, the one that had not failed broken since
- **THEN** runs that package again and exits 1

#### Scenario: Flags that leave nothing to run
- **WHEN** --changed follows a passing run of a package with a failing test given -count=0, or -test.run, -test.count=0 or -h after -args
- **THEN** each such run's record marks the package's verdict as of a part
- **AND** --changed after the -count=0 run runs the package again and exits 1

### Requirement: A verdict of a part is never current
A verdict of a part of a package's tests SHALL never be held as current. A package in which nothing ran for a reason in its own source, having no test files, every method excluded or benchmarks only, SHALL not be marked so: its input hash covers the reason. A focus SHALL mark so only the packages declaring a test or fuzz target an unfocused run runs: from a package declaring none it takes nothing.

#### Scenario: Packages that run nothing by their own source
- **WHEN** --changed follows a run of a package whose methods are all excluded, one holding only benchmarks, one without test files and one that passed
- **THEN** leaves all four out as unchanged

#### Scenario: A focused run beside a package that declares no test
- **WHEN** a run is narrowed by a focus and one of its packages declares no test
- **THEN** that package's verdict stays current and a later --changed run leaves it out

### Requirement: What a failed run leaves in its record
A record SHALL list as failed each package a failure of the run names, a test that passed without an assertion and failed a --ci run and a declared test the census found without a verdict among them. A run that failed without a failed package, as on a shared fixture's teardown or the coverage minimum, and a run in which a shared fixture's teardown failed beside other failures SHALL mark every passing verdict it records as of a part: no pass of that run is held as current.

#### Scenario: A pass without an assertion that failed a --ci run
- **WHEN** --ci --changed follows a --ci run that failed only on a test that passed without an assertion
- **THEN** the first run's record lists that test's package as failed
- **AND** --changed runs that package again, leaves the other out and exits 1

#### Scenario: A teardown failure alone
- **WHEN** --changed follows a run that only a shared fixture's teardown failed
- **THEN** runs both packages of that run again and exits 1

#### Scenario: A teardown failure beside a failed test
- **WHEN** --changed follows a run that a shared fixture's teardown and a test failed, the test fixed since
- **THEN** runs all three packages of that run again and exits 1 on the teardown

#### Scenario: A coverage minimum that failed
- **WHEN** --min --changed follows a run that only its coverage minimum failed
- **THEN** runs the package again and exits 1 on the minimum

### Requirement: Packages a failed run did not count
A run the census did not judge, as one that failed, SHALL mark as of a part each package holding a declared test without a verdict.

#### Scenario: A package a failed run did not count
- **WHEN** --changed follows a run that a test failed, beside a package whose binary ran none of its tests, the failing test fixed since
- **THEN** runs both again, leaves out the third that passed, and exits 2, naming the test that never ran
- **AND** a further --changed run runs that package alone and exits 2
- **AND** the failed run's record marks that package's verdict as of a part, and no other

### Requirement: What a --changed run that ran nothing leaves
A --changed run that ran no package SHALL leave the record as it found it, and keep its own record in the history.

#### Scenario: A --changed run that ran nothing
- **WHEN** a --changed run given only an unchanged package follows a run that failed another package
- **THEN** the record keeps the failed run's exit code, arguments and failures, and the history holds both runs

### Requirement: A coverage minimum when nothing ran
A --changed run that ran no package SHALL not judge the coverage minimum, --min or the configuration's min-coverage, and SHALL say on stderr that it was skipped, in a text or -json run, spec and summary: no profile holds anything to measure.

#### Scenario: Nothing ran under a minimum
- **WHEN** --changed with a coverage minimum follows a passing run with the same minimum, nothing changed since
- **THEN** runs nothing and exits 0, noting on stderr that the coverage minimum was skipped, for --min and for min-coverage in the configuration
- **AND** spec and summary note so too and exit 0

### Requirement: Run records kept
Each run that records itself SHALL also keep its record alone, with the path of its --events-file or of its kept stream, as a file of its own in the checkout's history under the gotest cache, written by a rename; each write SHALL remove all but the newest 50 and those kept over 30 days. gotest clean --cache SHALL remove the records of every checkout no run is writing, their streams with them.

#### Scenario: Three runs
- **WHEN** three runs are made in one working directory, one with --events-file
- **THEN** the history holds a record of each, the third naming its events file
- **AND** the second, a -json run, names its stream, kept gzip-compressed beside its record
- **AND** the history keeps no stream of the text run, nor of the run given --events-file
- **AND** gotest clean --cache removes them

#### Scenario: A full history
- **WHEN** a run is recorded beside 50 kept records, and in another directory beside one kept over 30 days
- **THEN** the first history holds the newest 50
- **AND** the second no longer holds the old one

### Requirement: A run's stream kept beside its record
A recorded run that writes the go test -json stream without --events-file, a -json run, a run rendered for an agent, spec and summary, SHALL keep that stream gzip-compressed beside its record, in place before the record is written, and its record SHALL name it; a text run SHALL keep none, nor a run given --events-file besides that file. Each write SHALL keep the streams of the newest 10 records only, remove the others and those a run left unrecorded over a day ago, and no other file.

#### Scenario: The streams of agent and report runs
- **WHEN** a run rendered for an agent, spec and summary are recorded
- **THEN** each record names its stream, kept beside it
- **AND** summary --input reads each stream as the run, with its exit code

#### Scenario: Streams past the newest 10
- **WHEN** a -json run is recorded beside 10 records that kept their streams, a stream a run left a day ago and one left now
- **THEN** the history keeps the streams of the newest 10 records only
- **AND** removes the stream left a day ago and keeps the one left now

### Requirement: Listing the runs
`gotest runs` SHALL list the working directory's kept records newest first, each with its time, manifest, result, failed units, events file, its packages with verdict and InputHash, and how many of them are current, stale and unknown in the working tree now, as text or with --format=json as one document opening with `version` that names in `historyDir` where they are kept; it SHALL exit 0 with no record too.

#### Scenario: Two runs listed
- **WHEN** gotest runs --format=json follows two runs, a package of the first changed since
- **THEN** prints one document opening with version that lists both newest first, with manifest, result and failed units
- **AND** counts the changed package of the first stale and every other package current
- **AND** lists the packages each run judged, sorted, with their verdict and InputHash
- **AND** gives the text runs their behaviors and no test counts
- **AND** names the directory the records are kept in, which holds a file for each
- **AND** the text format prints one line for each, newest first

#### Scenario: Nothing recorded
- **WHEN** gotest runs is given in a working directory without a record
- **THEN** says no run is recorded and exits 0

### Requirement: A stream no longer kept
`gotest runs` SHALL list no events file for a record whose stream, kept beside it, is no longer there, and SHALL list a run's --events-file whether or not it is still there.

#### Scenario: A stream no longer kept
- **WHEN** gotest runs lists a run whose kept stream was removed, beside a run whose --events-file was removed
- **THEN** lists the first without an events file and the second with its file

### Requirement: Importing a run
`gotest runs --import=<file>` SHALL keep a saved stream's run among the working directory's records, refusing with exit 2 a file that holds no package verdict.

#### Scenario: Importing a stream
- **WHEN** gotest runs --import names a saved stream of a run
- **THEN** lists it among the records as imported, with its packages and the file's path
- **AND** refuses with exit 2 a file that holds no package verdict

### Requirement: Reading a kept stream
A command that reads a saved stream, summary, spec and scenarios given --input, summary --format=intoto-test-result, audit --evidence and runs --import, SHALL read it gzip-compressed as it reads it plain, from a file or standard input, telling the two apart by the stream's first bytes, whatever its name.

#### Scenario: A gzip-compressed stream
- **WHEN** a run's kept stream is read back
- **THEN** summary --input, spec --input and summary --format=intoto-test-result render it as they render it decompressed
- **AND** runs --import keeps it as the run

### Requirement: The word of a listed run
The text format of `gotest runs` SHALL print for each run the closing line's word: FAIL for a non-zero exit code, EMPTY for exit 0 with nothing passed, counting behaviors where the record holds them, else tests, else packages, and PASS for any other.

#### Scenario: A run that ran nothing
- **WHEN** gotest runs follows a --changed run that left every package out
- **THEN** the text format prints EMPTY exit 0 for it and PASS exit 0 for the run before it

#### Scenario: A record without behaviors
- **WHEN** gotest runs lists a record that counts tests and no behaviors, as gotest before v1.43 wrote one, all its tests skipped
- **THEN** the text format prints EMPTY exit 0 for it

### Requirement: An agent's hook events
`gotest hook <event>` SHALL read a coding agent's hook event as JSON on stdin and never deny the agent a tool: it SHALL exit 0, writing nothing or one JSON object, for post-edit and pre-shell one whose hookSpecificOutput carries additionalContext and no permission decision, and SHALL exit 1, never 2, on an event it does not know.

#### Scenario: An event gotest hook does not know
- **WHEN** gotest hook runs an event it does not know
- **THEN** exits 1 and names the events it takes on stderr

### Requirement: Weakenings at the end of an agent's turn
In a git checkout of a module that uses gotest, `gotest hook stop` SHALL audit the working tree, running no test, against the merge base of HEAD and origin's default branch, else HEAD, and write a block decision whose reason lists each weakening not reported for the checkout before. It SHALL write nothing when stop_hook_active is set, for information, outside such a module or a checkout, and when the audit fails or takes over 20 seconds.

#### Scenario: A turn that weakened the estate
- **WHEN** an agent ends its turn in a checkout whose commits and uncommitted changes since the merge base with origin's default branch remove and exclude tests and change a body
- **THEN** exits 0 with a block decision whose reason lists the removed and the excluded test with class, subject, values and location, and asks to undo each or state it to the user
- **AND** lists no changed body

#### Scenario: A weakening reported before
- **WHEN** the agent ends its turn again with the same weakenings
- **THEN** exits 0 and writes nothing

#### Scenario: A checkout without a default branch
- **WHEN** an agent ends its turn in a checkout whose origin names no default branch
- **THEN** lists only the weakenings against HEAD

#### Scenario: A turn the hook does not judge
- **WHEN** an agent ends its turn with stop_hook_active set, outside a git checkout, or in a module without gotest
- **THEN** exits 0 and writes nothing

### Requirement: Lint findings after an agent's edit
After an agent edits `_test.go` files in a module that is gotest or requires it, named by `tool_input.file_path` or by the Add File, Update File and Move to lines of a Codex patch in `tool_input.command`, `gotest hook post-edit` SHALL lint each file's package once and return what lint reports as one additional context. It SHALL write nothing for packages lint finds clean, for a file that is not a test file, outside such a module, and when the lint does not finish within a minute.

#### Scenario: An edited test file with a lint finding
- **WHEN** an agent edits a test file whose package has a lint finding, in a module that requires gotest
- **THEN** exits 0 with the finding as additional context and no permission decision

#### Scenario: An edit lint has nothing to say about
- **WHEN** an agent edits a clean test file, a file that is not a test, or a test file in a module without gotest
- **THEN** exits 0 and writes nothing

#### Scenario: A Codex patch that edits a test file with a lint finding
- **WHEN** an agent's apply_patch edits a test file whose package has a lint finding, in a module that requires gotest
- **THEN** exits 0 with the finding as additional context and no permission decision

#### Scenario: A Codex patch across two packages
- **WHEN** an agent's apply_patch edits test files of two packages that each have a lint finding
- **THEN** exits 0 with one note that holds the findings of both packages

### Requirement: A note before go test skips the suites
Before an agent's shell command runs `go test`, after environment assignments, `env` or a `cd` included, over packages that declare gotest suites in a module that uses gotest, `gotest hook pre-shell` SHALL add a note that go test does not run them, with the command line rewritten to run `go tool gotest` where go.mod declares the tool, else `gotest`. It SHALL write nothing for go test over packages without suites, under -c, -n, -o or -fuzz, outside such a module, and for any other command.

#### Scenario: go test over gotest suites
- **WHEN** an agent is about to run go test, after an environment assignment or a cd, over packages that declare gotest suites
- **THEN** exits 0 with a note giving the command line with gotest in place of go test, and no permission decision

#### Scenario: A command that runs no suite
- **WHEN** an agent is about to run go test over packages with only stdlib tests, or a command other than go test
- **THEN** exits 0 and writes nothing

### Requirement: A note before a bare gotest
Before an agent's shell command runs a bare `gotest`, first in a simple command after environment assignments, in a module whose go.mod declares the gotest tool, the plugin's hook wrapper SHALL add a note that this runs the `gotest` on PATH, not the version go.mod pins, and to run `go tool gotest` instead: in the shape `gotest hook pre-shell` answers in, joined before that answer's note when it gives one. It SHALL add none for `go tool gotest`, a gotest named by its path, or another module.

#### Scenario: A bare gotest in a module that pins the tool
- **WHEN** an agent is about to run a bare gotest in a module whose go.mod declares the gotest tool
- **THEN** the wrapper exits 0 with a note that the gotest on PATH runs, not the version go.mod pins, and to run go tool gotest instead, and no permission decision
- **AND** joins the note before the note of gotest hook pre-shell when that gives one

#### Scenario: A gotest the note is not about
- **WHEN** an agent is about to run go tool gotest, a gotest by its path, or a bare gotest in a module whose go.mod does not declare the tool
- **THEN** the wrapper exits 0 and writes nothing

### Requirement: The plugin's hooks on Windows
Each hook of the plugin SHALL also name a `commandWindows`, the command Codex runs on Windows in place of `command`, that runs the PowerShell wrapper `hooks/gotest-hook.ps1` with the same event through `powershell -NoProfile -ExecutionPolicy Bypass -File`, which needs no `sh`. The PowerShell wrapper SHALL answer each event as the sh wrapper does, under Windows PowerShell 5.1 and PowerShell 7.

#### Scenario: The hooks file
- **WHEN** the plugin's hooks file is read
- **THEN** each hook runs the PowerShell wrapper with its own event on Windows

#### Scenario: The PowerShell wrapper
- **WHEN** the PowerShell wrapper and the sh wrapper are handed the same event
- **THEN** both write the same answer and start the same gotest
