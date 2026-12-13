# Lifecycle Specification

## Purpose
How a suite's tests end, the hooks and the body going wrong, FailFast, panics among parallel methods and in benchmarks, the rows of an Each table, the goroutines gotest.Go starts, a panic ahead of AfterEach included, how a run stopped, cut short or timed out tears its shared fixtures down, the order ExclusiveGroups run suites in, how runs of one module take turns at them, and what the run reports about them when they do.

## Requirements

### Requirement: A hook or body going wrong
A suite hook, a fixture's per-method hook or the body that fails, panics or overruns the Timeout SHALL fail the run and its method or suite, located at that hook, and SHALL run the later hooks that release what ran, a fixture's AfterEach only after its BeforeEach returned: after an overrun only AfterEach hooks, after a panic in a method no further method, except the panic of an Each row that had already failed. The cases are the tables in `tests/conformance/lifecycle/hooks_suite_test.go`.

#### Scenario: Each hook and each way it goes wrong
- **WHEN** a suite hook or the body fails an assertion, panics or overruns the Timeout
- **THEN** fails the run with exit 1 and the method or suite whose hook went wrong, located at that hook when it panics or overruns, running the later hooks the row lists and, after a panic in a method's hooks or body, no further method

#### Scenario: Each fixture per-method hook and each way it goes wrong
- **WHEN** a fixture's BeforeEach or AfterEach returns an error, panics or overruns the Timeout
- **THEN** fails the run with exit 1 and the method, naming the hook and located at it, running the later hooks the row lists and, after a panic, no further method

### Requirement: A panic among parallel methods
A panic in one parallel method SHALL fail the run, cut its running siblings short and still run AfterAll and the fixture teardown.

#### Scenario: A parallel method panics
- **WHEN** a parallel method panics while a sibling is still running
- **THEN** AfterAll and the fixture teardown run, the sibling is cut short and its AfterEach never runs, and the run fails

### Requirement: A benchmark that panics
A benchmark that panics SHALL fail the run and print the panic with its stack, SHALL report no result for itself while the benchmarks after it still run, and SHALL run AfterAll before the fixture is released.

#### Scenario: A benchmark panics
- **WHEN** a benchmark panics
- **THEN** fails the run
- **AND** prints the panic with its stack on stderr
- **AND** reports no result for it and a result for the benchmark after it
- **AND** runs AfterAll before the fixture is released

### Requirement: FailFast
A FailFast suite SHALL stop at the first failing method, failing it and the run and skipping every method not yet started with that method as the reason, a failure recorded in the method's cleanups included; a failure BeforeAll records without stopping SHALL NOT stop it. The shared fixtures of a run a FailFast suite stopped SHALL still be torn down before gotest exits.

#### Scenario: The first method fails
- **WHEN** the first method of a FailFast suite fails
- **THEN** fails the method
- **AND** fails the run
- **AND** skips every method that has not started, with the failing method as the reason

#### Scenario: A parallel method fails in a cleanup
- **WHEN** a parallel method of a FailFast suite fails only in a cleanup, the methods running one at a time
- **THEN** skips the method that has not started, with the failing method as the reason

#### Scenario: BeforeAll records a failure and goes on
- **WHEN** BeforeAll of a FailFast suite records a failure without stopping and no method fails
- **THEN** runs every method

#### Scenario: A FailFast suite bound to a shared fixture
- **WHEN** the first method of a FailFast suite bound to a shared fixture fails
- **THEN** skips the method after it and runs the shared fixture's AfterAll before gotest exits

### Requirement: Each rows
Every row of an Each table SHALL be its own subtest with its own verdict. An assertion that fails on a row's T, in a helper given it, on NewTWithDeadline of it or in Eventually given it SHALL fail the row and the method and let the row and the rows after it run; an It on it SHALL give its body a T that stops. A row that calls FailNow or skips SHALL end the method there, one that ends the method's own T SHALL end it with that verdict alone, and a loop that breaks SHALL leave the method running.

#### Scenario: A row fails
- **WHEN** one row of an Each table fails
- **THEN** fails that row and the method, and the rows after it still run

#### Scenario: A helper fails in a row
- **WHEN** an assertion fails in a helper an Each row hands its T
- **THEN** the failure names the helper's line, and the row goes on

#### Scenario: An It in a row
- **WHEN** an It runs on an Each row's T
- **THEN** an assertion that fails in its body ends the It there, and the row goes on

#### Scenario: A deadline on a row's T
- **WHEN** an assertion fails on NewTWithDeadline of an Each row's T
- **THEN** fails the row, and the row goes on

#### Scenario: A poll in a row
- **WHEN** Eventually is given an Each row's T and no poll passes
- **THEN** fails the row, and the row goes on

#### Scenario: A row stops
- **WHEN** a row of an Each table calls FailNow
- **THEN** fails that row and the method there, and the rows after it never run

#### Scenario: A row skips
- **WHEN** one row of an Each table skips
- **THEN** skips that row and the method from there, and the rows after it never run

#### Scenario: A row ends the method's own T
- **WHEN** a row of an Each table skips or fatally fails the method's own T
- **THEN** the method skips or fails there, with no failure of its own

#### Scenario: The loop breaks
- **WHEN** the loop over an Each table breaks
- **THEN** stops at the break and the method goes on

### Requirement: A row that panics
A row that panics after its T failed SHALL fail with the panic's value at the line that panicked, without a stack, and SHALL end the method there as failed, the method naming the row and how many rows after it did not run; AfterEach, the methods after it and AfterAll SHALL run as after any failed method. A row that panics before its T failed SHALL end the suite as a panic in the method's body does.

#### Scenario: A row panics after it failed
- **WHEN** a row of an Each table panics after an assertion on its T failed
- **THEN** fails that row with the panic's value at the line that panicked, and prints no stack
- **AND** ends the method there as failed, naming the row and how many rows after it did not run
- **AND** runs AfterEach, the method after it and AfterAll

#### Scenario: Every way a row fails before it panics
- **WHEN** a row panics after it failed in a helper given its T, on NewTWithDeadline of it, in Eventually given it or in an It on it
- **THEN** the method ends there as failed and the method after it runs

### Requirement: Goroutines started by gotest.Go
A fatal assertion on a goroutine started by gotest.Go SHALL fail the method at the wait, a skip there SHALL skip the method at the wait, and a goroutine that leaves through runtime.Goexit with neither SHALL fail the method with a message that says so; the wait SHALL be held to the method's declared Timeout, and no other cleanup of the method SHALL be.

#### Scenario: A goroutine fails a fatal assertion
- **WHEN** a goroutine started by gotest.Go fails a fatal assertion
- **THEN** the wait on it fails the method there, and nothing after the wait runs

#### Scenario: A goroutine skips the test
- **WHEN** a goroutine started by gotest.Go skips the test
- **THEN** the wait on it skips the method there, without failing it

#### Scenario: A goroutine leaves without a verdict
- **WHEN** a goroutine started by gotest.Go leaves through runtime.Goexit without a verdict
- **THEN** the wait on it fails the method, saying the goroutine exited via runtime.Goexit

#### Scenario: A goroutine outlasts the method's Timeout
- **WHEN** a goroutine a method started with gotest.Go is still running when the method's declared Timeout passes
- **THEN** fails the method with a verdict naming the wait and its Timeout

#### Scenario: Another cleanup outlasts the method's Timeout
- **WHEN** a cleanup a method's helper registered on its testing.T runs past the method's declared Timeout
- **THEN** the method passes

### Requirement: Goroutines BeforeAll starts
A goroutine BeforeAll starts with gotest.Go, on the hook's T or any T derived from it, SHALL be waited for after AfterAll, as SHALL one it starts while that wait runs; the wait SHALL cover every goroutine before the fixture is released, even when the last one fails or panics, and SHALL be held to a declared SetupTimeout. The cases of the last goroutine are the table in `tests/conformance/lifecycle/goroutines_suite_test.go`.

#### Scenario: A goroutine only AfterAll stops
- **WHEN** BeforeAll starts a goroutine with gotest.Go that only AfterAll stops
- **THEN** the suite passes: the wait comes after AfterAll

#### Scenario: A goroutine on a derived T only AfterAll stops
- **WHEN** BeforeAll starts goroutines with gotest.Go on When, It, Each row and NewTWithDeadline Ts that only AfterAll stops
- **THEN** the suite passes: the waits come after AfterAll

#### Scenario: A hook taking a *testing.T
- **WHEN** a BeforeAll taking a *testing.T starts goroutines with gotest.Go on gotest.NewT(t) and NewTWithDeadline(t) that only AfterAll stops
- **THEN** the suite passes: the waits come after AfterAll

#### Scenario: The last of several goroutines goes wrong
- **WHEN** the last of several goroutines BeforeAll started with gotest.Go fails or panics
- **THEN** fails the suite and waits for every other one before the fixture is released

#### Scenario: A goroutine started while the wait runs
- **WHEN** a goroutine BeforeAll started starts another with gotest.Go once AfterAll stopped it
- **THEN** that one is waited for too, and its panic fails the suite

#### Scenario: The wait outlasts the SetupTimeout
- **WHEN** a goroutine BeforeAll started runs past the suite's declared SetupTimeout after AfterAll
- **THEN** fails the suite with a verdict naming the wait and its SetupTimeout

### Requirement: What BeforeAll takes from its T
The context of the T a suite's BeforeAll gets SHALL carry the SetupTimeout as its deadline and end at it only while BeforeAll is still running; once BeforeAll has returned it SHALL carry no deadline and SHALL end when the suite's methods are done, before AfterAll runs, or at a stop. A temporary directory and an environment variable BeforeAll takes from its T SHALL last until AfterAll has returned.

#### Scenario: Methods that run past the SetupTimeout
- **WHEN** a suite's methods run past its SetupTimeout
- **THEN** the context BeforeAll got is still live in them
- **AND** that context has ended by the time AfterAll runs

#### Scenario: BeforeAll waits past the SetupTimeout
- **WHEN** BeforeAll waits on its context past the SetupTimeout
- **THEN** its context ends at the SetupTimeout

#### Scenario: A temporary directory and an environment variable from BeforeAll
- **WHEN** BeforeAll takes a temporary directory and sets an environment variable through its T
- **THEN** AfterAll still finds both

### Requirement: A panic ahead of a failing AfterEach
A panic in a test method or its BeforeEach SHALL be reported and fail the test even when AfterEach then fails a fatal assertion, and AfterEach SHALL still run.

#### Scenario: BeforeEach panics and AfterEach fails
- **WHEN** a test method's BeforeEach panics and its AfterEach fails a fatal assertion
- **THEN** the test fails with the panic reported, and its AfterEach still runs

### Requirement: A method's panic is printed once
A panic in a test method SHALL be reported with the line of the user's it happened at ahead of one stack, the runtime's own.

#### Scenario: A method panics
- **WHEN** a test method panics
- **THEN** the report names the line it happened at, and its stack shows that line once

### Requirement: A suite's AfterAll that leaves through runtime.Goexit
A suite's AfterAll that leaves through runtime.Goexit without failing or skipping its own T SHALL fail the suite with a message that says so.

#### Scenario: AfterAll leaves without a verdict
- **WHEN** a suite's AfterAll leaves through runtime.Goexit without a verdict
- **THEN** fails the suite, saying AfterAll left through runtime.Goexit

### Requirement: A context the default deadline ended
When the default deadline of a suite that declares no Timeout or SetupTimeout ends the context of a test method, BeforeAll or AfterAll still running, the harness SHALL write one line naming it and the default, unbuffered on stderr or, under -json, with its test, and SHALL leave its verdict as it is. A declared budget reports its own verdict, so it gets no such line, and neither does a context a stop or the end of its phase ended.

#### Scenario: A method waits past the default deadline
- **WHEN** GOTEST_TIMEOUT_SCALE is 0.1 and a method of a suite that declares no Timeout waits on t.Context() past the default 30s deadline, scaled to 3s
- **THEN** prints one line naming the method and the default deadline
- **AND** leaves the method's verdict as it is

#### Scenario: A method waits past a declared Timeout
- **WHEN** a suite declares a Timeout and its method waits on t.Context() past it
- **THEN** fails the method by the Timeout and prints no line about the default deadline

### Requirement: Budgets scaled for a slow machine
GOTEST_TIMEOUT_SCALE set to a number above zero SHALL multiply every Timeout and SetupTimeout a suite runs under and every Timeout a fixture runs under, declared or default, as both the context deadline and the budget held by verdict; NoDeadline stays, and processes the tests start do not inherit it. Unset or empty, it changes nothing. Any other value SHALL fail every suite before its fixtures, naming the value.

#### Scenario: A method within the scaled Timeout
- **WHEN** GOTEST_TIMEOUT_SCALE is 2 and a suite declares a 1s Timeout
- **THEN** passes a method that runs for 1.5s
- **AND** fails a method that runs past 2s by a 2s Timeout
- **AND** leaves the scale out of the environment of a process a test starts

#### Scenario: A fixture within the scaled Timeout
- **WHEN** GOTEST_TIMEOUT_SCALE is 2 and a fixture declares a 1s Timeout
- **THEN** sets up a fixture whose BeforeAll takes 1.5s
- **AND** fails a fixture whose BeforeAll runs past 2s by a 2s Timeout

#### Scenario: A scale that is no number
- **WHEN** GOTEST_TIMEOUT_SCALE is not a number above zero
- **THEN** fails every suite before its fixtures, naming the value

### Requirement: The scale reaches the budgets gotest adds
GOTEST_TIMEOUT_SCALE SHALL also multiply the budgets gotest adds to what fixtures and suites declare: the 30s a shared fixture process adds to its teardown budget, the 2m it gives a setup without a deadline once its runner is gone, the runner's waits for a fixture process that reported no budget, 30s for its setup and 2m or 30s for its exit, and the 30s a suite process adds to the teardown budget it reports. Messages name the scaled figure.

#### Scenario: A teardown budget under a scale below one
- **WHEN** GOTEST_TIMEOUT_SCALE is 0.1 and a shared fixture declaring a 20s Timeout is resident and its AfterAll never returns
- **THEN** its process is force-killed after 3s plus the fixture's 2s, 5s, and the run fails

#### Scenario: A teardown budget under a scale above one
- **WHEN** GOTEST_TIMEOUT_SCALE is 2 and a shared fixture declaring a 1s Timeout is resident and its AfterAll never returns
- **THEN** its process is force-killed after 1m plus the fixture's 2s, 1m2s, and the run fails

#### Scenario: The wait for a fixture process that reported nothing
- **WHEN** GOTEST_TIMEOUT_SCALE is 0.1 and a shared fixture process reports no budget for 5s
- **THEN** the run fails, saying the setup timed out after 3s

#### Scenario: A suite's teardown budget under a scale below one
- **WHEN** GOTEST_TIMEOUT_SCALE is 0.1 and the runner stops a suite whose fixture declares a 1s Timeout, whose SetupTimeout is 1s and which lingers 20s after its tests
- **THEN** kills the suite after 3s plus the fixture's 0.1s and the setup's 0.1s, 3.2s

### Requirement: What an expired --timeout names
An expired --timeout SHALL fail the run with exit 1 on the text, -json and spec pipelines alike, naming in one FAIL line what it cut short, the method where a stream exists and the suite in the text run, and SHALL still run the shared fixtures' AfterAll. It SHALL name as running only the tests whose process it cut short, not a test whose suite process ended on its own before it. A method that returned because the stop ended its context SHALL be booked failed, on -json and spec alike.

#### Scenario: A method that honours its context
- **WHEN** a run's --timeout ends a method that honours its context
- **THEN** the method is booked failed in -json, and spec shows it failed

#### Scenario: A crash before the timeout
- **WHEN** one suite's process crashed on its own and another suite hangs until --timeout
- **THEN** names only the hung test as running when the timeout expired

#### Scenario: A method sleeping past --timeout on every pipeline
- **WHEN** --timeout expires while a method bound to a shared fixture sleeps, on the text, -json or spec pipeline
- **THEN** exits 1 naming in one FAIL line what was running, the method on -json and spec and the suite in the text run, and runs the shared fixture's AfterAll

### Requirement: A test waiting to run is not running
An expired --timeout SHALL NOT name a parallel test that was still waiting for a -parallel slot: only the tests holding a slot were running.

#### Scenario: A test waiting for a parallel slot
- **WHEN** parallel methods wait for the one slot -parallel=1 leaves and the method holding it hangs until --timeout
- **THEN** names only the method holding the slot, not those still waiting for it

### Requirement: A hung hook is named by its suite
An expired --timeout SHALL name the test method that was running, and the suite itself when none of its methods had started: a suite that hangs in its BeforeAll, or in a package fixture's BeforeAll, is named as the suite.

#### Scenario: A hook that hangs
- **WHEN** one suite hangs in its BeforeAll and another in a test method until --timeout
- **THEN** names the first suite itself and the second suite's method

### Requirement: The grace a stopped method gets
When a run is stopped, a method body or a suite's BeforeAll that has not returned 5s after its context ended, counted from its own start when it began after the stop, SHALL be cut short with a message saying so, its fixture released and its AfterAll not run; the 5s SHALL bound only the body and BeforeAll, and the stop SHALL NOT end AfterEach's context, so an AfterEach SHALL run to its end, followed by AfterAll and the fixture release.

#### Scenario: A body that ignores its context
- **WHEN** the run is stopped and a method body ignores its context
- **THEN** cuts the body short after 5s, saying so
- **AND** releases the fixture without running AfterAll

#### Scenario: A body that starts after the stop
- **WHEN** the run is stopped while a method's BeforeEach runs and its body then ignores its context
- **THEN** cuts the body short 5s after it began, saying so

#### Scenario: A BeforeAll that ignores its context
- **WHEN** the run is stopped while a suite's BeforeAll ignores its context
- **THEN** cuts BeforeAll short after 5s, saying so, and releases the fixture without running AfterAll

#### Scenario: A slow AfterEach
- **WHEN** the run is stopped and a method's AfterEach outlasts the 5s grace its body gets
- **THEN** runs AfterEach to its end, then AfterAll, then releases the fixture: the grace bounds only the body

#### Scenario: An AfterEach that waits on its context
- **WHEN** the run is stopped and a method's AfterEach waits on its context
- **THEN** leaves that context alone, so AfterEach runs to its end before AfterAll and the release

### Requirement: A forced stop
A stopped run still going when only its fixtures' teardown time is left of the release bound SHALL be forced, saying so, and the fixture teardown SHALL still get that time; a second Ctrl-C under plain go test, or the runner's force under the runner, SHALL force the stop at once, saying so, releasing the fixtures before the process ends by the signal.

#### Scenario: A run that outlasts its release bound
- **WHEN** the run is stopped and an AfterEach ignores its context until only the fixtures' teardown time is left of the release bound
- **THEN** forces the stop, saying so, and runs the fixture teardown to its end

#### Scenario: The runner's force
- **WHEN** the runner forces the stop of a suite whose stopped method body ignores its context
- **THEN** releases the fixture at once, saying so, and the process ends by the signal

### Requirement: Stopping benchmarks and fuzz seeds
A run stopped while a benchmark or a fuzz seed runs SHALL skip the benchmarks or seeds not started with the reason run stopping and run AfterAll before the fixture is released; a benchmark that ignores the stop SHALL be cut short after 5s, saying so, and its fixture released.

#### Scenario: Stopped during a benchmark
- **WHEN** the run is stopped while a benchmark runs
- **THEN** skips the benchmarks not started with the reason run stopping, then runs AfterAll before the fixture is released
- **AND** cuts a benchmark that ignores the stop short after 5s, saying so, and releases the fixture

#### Scenario: Stopped during a fuzz seed
- **WHEN** the run is stopped while a fuzz seed replays
- **THEN** skips the seeds not started with the reason run stopping, then runs AfterAll before the fixture is released

### Requirement: Exclusive groups
A run SHALL dispatch its suites in scopes that never overlap in time: the default group first, then each named ExclusiveGroup by name. A scope SHALL run its suites in parallel, up to the run's process budget, then its Exclusive suites one at a time. A shared fixture only a later group reads SHALL start at that group's start and be released at its last use. With no group declared, the run is the one-scope case of today.

#### Scenario: Three groups
- **WHEN** suites of the default group, of a group e2e and of a later group run
- **THEN** runs no suite of e2e beside a suite outside it
- **AND** runs the suites of e2e beside each other, two 1s suites within 1.8s
- **AND** runs e2e's Exclusive suite alone, after the group's other suites and before the next group

#### Scenario: A group's shared fixture
- **WHEN** a shared fixture only the e2e group reads, while another e2e suite outlasts its reader
- **THEN** starts it after the default group ran, and releases it once its reader finished, while the group still runs

### Requirement: A stop during a group
A run stopped while a group runs SHALL skip every suite not started, the later groups' included, with the reason run stopping, start none of their shared fixtures, and release the ones it started, leaving no fixture process behind.

#### Scenario: Stopped while e2e runs
- **WHEN** a run is stopped while a suite of the e2e group runs
- **THEN** skips the later group's suites with the reason run stopping
- **AND** starts none of the later group's fixtures, releases the group's and leaves no fixture process behind

### Requirement: Exclusive across runs
Runs of one module on one machine, from one checkout or several, SHALL take turns at an exclusive scope: a named ExclusiveGroup for its whole run, the default group for its Exclusive suites; runs of other modules SHALL not wait for each other. A run that finds a scope held SHALL say so once on stderr, naming the holder's pid, and wait outside every suite's budget and the -json stream, holding no other scope meanwhile.

#### Scenario: Two runs of one module
- **WHEN** a run reaches its Exclusive suites while another run of the module runs its own
- **THEN** says once on stderr that it waits, naming the other run's pid, and nothing of it in the -json stream
- **AND** starts its Exclusive suite only once the other run's has ended

#### Scenario: A run waiting for a group
- **WHEN** a run reaches group e2e while another run of the module runs that group
- **THEN** runs its default group's Exclusive suite without waiting
- **AND** holds no scope while it waits, so a third run's Exclusive suite runs at once
- **AND** starts its e2e suite only once the other run's has ended

### Requirement: A wait for another run
A run waiting for another run's exclusive scope SHALL end the wait at a stop, skipping the suites not started with the reason run stopping, and at its --timeout, failing with a message that says it waited.

#### Scenario: Stopped while it waits
- **WHEN** a run waiting for another run's exclusive scope is interrupted
- **THEN** exits 130, skipping its Exclusive suite with the reason run stopping

#### Scenario: Its timeout passes while it waits
- **WHEN** a run's --timeout passes while it waits for another run's exclusive scope
- **THEN** fails, saying the timeout passed while its exclusive suites waited for another gotest run

### Requirement: A wait for the run records
A run that finds its checkout's run records locked when it ends SHALL wait for the lock and, once it has waited 2s, say so once on stderr with the lock's path, and nothing of it in the -json stream. A stop signal SHALL end the wait: the run says it is not recorded, leaves the records as they were, and ends with its closing line and its tests' own exit code. The wait is outside --timeout. Its scenarios hold the lock by flock, on Unix.

#### Scenario: The records held while a run ends
- **WHEN** a run ends while another process holds its checkout's record lock, and the lock is then released
- **THEN** says once on stderr that its record waits, naming the lock's path, and nothing of it in the -json stream
- **AND** records the run once the lock is free and exits 0

#### Scenario: Stopped while its record waits
- **WHEN** a run whose record waits for its checkout's record lock is interrupted
- **THEN** says the run is not recorded and ends with its closing line and exit 0, the lock still held
- **AND** leaves the checkout's last record and its history as they were

### Requirement: Runs that do not wait
A run SHALL not wait for another run when GOTEST_EXCLUSIVE_LOCK=0 is set for it, nor for the run whose suite started it: a gotest run a suite starts while its run holds a scope SHALL take that scope as its own, so a suite never waits for a run that waits for it.

#### Scenario: The lock turned off
- **WHEN** a run with GOTEST_EXCLUSIVE_LOCK=0 reaches its Exclusive suites while another run of the module runs its own
- **THEN** runs its Exclusive suite at once

#### Scenario: A run an Exclusive suite starts
- **WHEN** an Exclusive suite runs gotest on an Exclusive suite of its module, under the same cache
- **THEN** the nested run takes the scope its parent holds and passes without waiting

### Requirement: Stopping a run
A run interrupted while a method holds SHALL exit 130 when gotest runs directly, end the holding method's context, skip the methods that have not started with the reason run stopping, and run AfterAll before the fixture is released; a method running when the stop came SHALL say so. Under the gotest runner the suite's process then ends with its tests' own status, and the -json stream ends with a failed run naming the suites it stopped; under plain go test it ends by the Ctrl-C that stopped it.

#### Scenario: Interrupted while a method holds
- **WHEN** the run is interrupted while a method holds
- **THEN** exits 130 when gotest runs directly
- **AND** ends the holding method's context
- **AND** skips the methods that have not started with the reason run stopping
- **AND** runs AfterAll before the fixture is released
- **AND** ends the stream with a failed run naming the suite it stopped, the tests' own verdicts kept

#### Scenario: A method running when the stop came
- **WHEN** the run is interrupted while a method holds and the method returns once its context ends
- **THEN** writes run stopping: the stop came while this method ran in that method's output, and in none of a method that returned before the stop

### Requirement: A signal from outside the runner
Under the runner, a SIGINT or SIGTERM the runner did not send SHALL start a first stop, the holding method's context ended and AfterAll run before the fixture is released; the stream SHALL name it a stop from outside the runner and the package SHALL fail. A signal during a stop SHALL change nothing and SHALL never force it, and one landing after the runner's stop settled the run SHALL NOT end the process: it ends with its tests' own status, every verdict in the stream.

#### Scenario: A signal while a method holds
- **WHEN** a SIGTERM from outside the runner reaches a suite while a method holds
- **THEN** ends the holding method's context and runs AfterAll before the fixture is released
- **AND** names the stop in the stream as one from outside the runner
- **AND** fails the package and exits 1

#### Scenario: A second signal during the stop
- **WHEN** a second SIGTERM from outside the runner reaches the suite during the stop the first began
- **THEN** still runs AfterAll before the fixture is released, the stop not forced

#### Scenario: The signal lands after the stop settled the run
- **WHEN** a signal reaches the suite only after the runner's stop settled the run
- **THEN** ends with its tests' own status, every verdict in the stream

### Requirement: A stop reaches the suite on its channel
The runner's first stop SHALL reach a suite process as a line on the control channel it inherited, never as a signal, so the converter beside it relays the stream to its end; the teardown budget the suite reports SHALL travel the same way and bound the runner's wait after the stop. A process a test starts SHALL inherit no part of the channel, a descriptor named as the channel that is none SHALL be left alone, and the last suite SHALL leave no reader of it behind.

#### Scenario: The runner's stop
- **WHEN** the runner stops a suite whose method holds
- **THEN** sends it no signal: the run's stderr names none
- **AND** ends the -json stream whole, a verdict for every test in it

#### Scenario: A short teardown budget
- **WHEN** the runner stops a suite that reported a 32s teardown budget and lingers past it
- **THEN** kills the suite once that budget is spent, not the default's

#### Scenario: A long teardown budget
- **WHEN** the runner stops a suite that reported a teardown budget longer than its 40s linger
- **THEN** lets the suite end on its own

#### Scenario: A process a test starts
- **WHEN** a test under the runner starts a process of its own
- **THEN** the process inherits no descriptor of the channel

#### Scenario: A descriptor that is no channel
- **WHEN** a process inherits the channel's variable naming a descriptor that is a regular file
- **THEN** leaves that descriptor open

#### Scenario: The last suite's end
- **WHEN** the last suite of a process under the runner ends
- **THEN** leaves no goroutine reading the channel for a leak check in TestMain to find

### Requirement: A teardown budget reported during the stop
A stopped suite process or shared fixture process SHALL be killed once the teardown budget it last reported has passed, timed from the stop, or from its report when that came after the stop; until it reports one, the fallback stands. A budget reported while the runner waits SHALL move that end, earlier or later; the same budget again SHALL give no more time.

#### Scenario: A shared fixture process that reports its budget after the stop
- **WHEN** GOTEST_TIMEOUT_SCALE is 0.2 and the run is stopped during a shared fixture's 1.5s setup, after which its process reports an 8s teardown budget and freezes
- **THEN** kills the process once that budget has passed from its report, not after the 24s fallback

### Requirement: A suite's teardown budget comes before its fixtures
A suite process SHALL report its teardown budget as its fixtures' setup begins, so a stop during that setup is bounded by it: the runner SHALL kill the process once the budget has passed from the stop, and the process SHALL stop waiting for a setup that ignores its context within the budget, saying the run did not stop within it.

#### Scenario: A suite stopped during a fixture setup that never ends
- **WHEN** GOTEST_TIMEOUT_SCALE is 0.1 and the runner stops a suite with a 5.1s teardown budget during a fixture setup that never ends, its process frozen
- **THEN** kills the suite once its budget has passed, not after the 5m30s fallback

#### Scenario: A suite stopped during a fixture setup that ignores its context
- **WHEN** GOTEST_TIMEOUT_SCALE is 0.1 and the runner stops a suite with a 5.1s teardown budget during a fixture setup that ignores its context for 60s
- **THEN** the suite stops waiting for the setup within that budget, saying the run did not stop within its budget

### Requirement: A suite under a CLI older than its runtime
A suite process that a gotest CLI older than v1.38 started, one that names a teardown budget file or a stop file and passes no channel, SHALL fail each suite's tests as they start, before BeforeAll, saying that the runtime, at the version the build names, is newer than the CLI running it and that go tool gotest runs the CLI the module pins.

#### Scenario: A CLI that names a teardown budget file
- **WHEN** a suite is started with a teardown budget file named and no channel, as gotest v1.18 to v1.31 starts it
- **THEN** fails as it starts, before its BeforeAll runs
- **AND** names the runtime's version and go tool gotest

#### Scenario: A CLI that names a stop file
- **WHEN** a suite is started with a stop file named and no channel, as gotest v1.32 to v1.37 starts it
- **THEN** fails as it starts, before its BeforeAll runs

### Requirement: A suite process at rest
A suite process under the runner SHALL allocate nothing on the heap of its own accord while its tests wait: waiting for a stop on its channel SHALL not poll. A test that counts the process's heap allocations, by `runtime.MemStats` or `testing.AllocsPerRun`, SHALL count those of its own code alone, as it would under plain `go test`.

#### Scenario: A method that only waits
- **WHEN** a method of a suite under the runner only sleeps while it counts the process's heap allocations
- **THEN** counts at most 10 more in a window one second longer than in a short one
- **AND** gets 0 from testing.AllocsPerRun of a function that only sleeps

### Requirement: A stop before the first suite opens
A stop the runner sends while a suite process runs its init or TestMain, before its first suite opens, SHALL be read when that suite opens: every suite the process opens then SHALL skip with the reason run stopping and set up no fixture.

#### Scenario: Interrupted during TestMain
- **WHEN** the run is interrupted while its suite processes run their TestMain, before their first suite opens
- **THEN** skips every suite with the reason run stopping
- **AND** sets up no fixture

### Requirement: A stopped run's shared fixtures
A run stopped while a method bound to a shared fixture ignores its context SHALL exit 130 and run the shared fixture's AfterAll before gotest exits, on the text, -json and spec pipelines alike; a stop that arrives once every verdict is in, while the shared fixtures tear down, SHALL keep the run's exit code and let their AfterAll finish.

#### Scenario: Interrupted on every pipeline
- **WHEN** the run is interrupted on the text, -json or spec pipeline while a method bound to a shared fixture ignores its context
- **THEN** exits 130 and runs the shared fixture's AfterAll before gotest exits, on every pipeline

#### Scenario: Interrupted while the shared fixtures tear down
- **WHEN** a passing run is interrupted while its shared fixture's AfterAll runs
- **THEN** exits 0 and lets the AfterAll finish

### Requirement: Every launcher stops cleanly
A run stopped by SIGINT, SIGTERM, SIGHUP or a second SIGINT SHALL end with its exit code, or by the signal where go run dies of a SIGTERM, SHALL finish the fixture teardown unless a second signal abandons it, saying so, and SHALL leave no suite process behind, whether gotest runs directly, under an -exec wrapper, even one closing descriptor 3, through go run or go tool; a SIGHUP ignored at start SHALL NOT stop it. The cases are the table in `tests/conformance/lifecycle/launcher_unix_test.go`.

#### Scenario: Each launcher and each signal
- **WHEN** a run is stopped by a signal, however gotest was launched
- **THEN** ends with its exit code, or by the signal where go run dies of a SIGTERM, finishes the fixture teardown unless a second signal abandons it saying so, and leaves no suite process behind

#### Scenario: A hangup
- **WHEN** a run is stopped by SIGHUP, as when its terminal closes
- **THEN** ends as a run stopped by SIGTERM does: the same exit code, the fixture teardown finished and the run booked as interrupted on its stream

#### Scenario: A hangup ignored at start
- **WHEN** a run started with SIGHUP ignored, as nohup starts it, gets a SIGHUP
- **THEN** runs on until a SIGINT stops it

#### Scenario: A wrapper that closes descriptor 3
- **WHEN** a run under an -exec wrapper that runs the suite with descriptor 3 closed is stopped by SIGINT
- **THEN** exits 130, finishes the fixture teardown and leaves no suite process behind

### Requirement: A suite under a wrapper that drops the channel
A suite process that has said no hello on its channel within 3s of its start SHALL be stopped by one SIGINT to its process group, as a terminal's Ctrl-C stops it, and so SHALL one whose stop line cannot be written; the converter beside it SHALL never receive that SIGINT. The stream SHALL end whole, and the suite SHALL tear down as under plain go test.

#### Scenario: A wrapper that closes descriptor 3 behind it
- **WHEN** a run is stopped while its suite, run by an -exec wrapper that closes descriptor 3, has said no hello
- **THEN** interrupts the suite's process group with SIGINT
- **AND** leaves the converter running, the suite's output converted once
- **AND** ends the stream whole, the methods not started skipped with the reason run stopping
- **AND** runs AfterAll before the fixture is released

#### Scenario: A stop line that cannot be written
- **WHEN** a run is stopped while the suite's channel, after its hello, is closed at the suite's end
- **THEN** interrupts the suite's process group with SIGINT and runs AfterAll before the fixture is released

### Requirement: A converter that ends early
A converter that ends before the suite's output does, killed, crashed or refusing a write, SHALL be replaced once the suite has ended by a fresh conversion of every byte the suite wrote, which the runner keeps until then, so the stream carries every verdict; a note on stderr SHALL name the package, the suite and how the converter ended.

#### Scenario: A converter killed mid-run
- **WHEN** the converter is killed while a suite runs
- **THEN** converts the suite's output again, every verdict in the stream
- **AND** says so on stderr, naming the suite and how the converter ended

### Requirement: A converter slow to read
The runner SHALL read a suite's output as the suite writes it, whatever the converter beside it has taken so far, so a converter slow to read holds up neither the suite nor the reading of its output, and SHALL hand the converter the rest once the suite has ended. A converter that has not taken it all a minute after the suite's output ended SHALL count as one that ended early.

#### Scenario: A converter that reads nothing until the suite is long gone
- **WHEN** the converter reads nothing until 7s after a suite that wrote 120 KiB has exited
- **THEN** converts the suite's output once, every verdict in the stream
- **AND** says nothing of the suite on stderr

### Requirement: A crash is the package's failure
A suite process that ends by a signal, a panic or an os.Exit SHALL fail its package by its real exit status, the run exiting 1 and a signal named on stderr and in the stream, and SHALL NOT attribute the end to the test that was running, which gets no verdict unless testing reported one, as under go test -json; every verdict the stream reported before the end SHALL be kept.

#### Scenario: A suite process that crashes
- **WHEN** a suite process ends by os.Exit(3), a panic on a goroutine or a SIGKILL while a method runs
- **THEN** fails its package and exits 1, the running method left without a verdict and the verdicts reported before the end kept

#### Scenario: A method that panics
- **WHEN** a method panics, ending its suite process
- **THEN** fails the method, its suite and its package, every verdict testing reported kept

### Requirement: No process outlives the run
A run SHALL leave no process a test started behind, even one the test never waits for.

#### Scenario: A process nobody waits for
- **WHEN** a test starts sleep 4242 and never waits for it
- **THEN** the test passes and no such process outlives the run

### Requirement: A second Ctrl-C to gotest
A second SIGINT reaching gotest while its suites stop SHALL, on every OS, force each suite process's stop, which releases the fixtures at once, and kill what still runs two seconds later or at a further SIGINT. It SHALL ask the shared fixture process to tear down within those two seconds, and SHALL exit 130 leaving no suite process behind.

#### Scenario: A method that ignores the stop
- **WHEN** a second SIGINT reaches gotest while a stopped method body ignores its context
- **THEN** releases the fixture at once, without AfterAll
- **AND** exits 130 and leaves no suite process behind

#### Scenario: A shared fixture that tears down slowly
- **WHEN** a second SIGINT reaches gotest while a shared fixture's 20s AfterAll runs
- **THEN** exits 130 within 5s, leaving no shared fixture process behind 2s later

#### Scenario: A method that ignores the stop beside a shared fixture
- **WHEN** a second SIGINT reaches gotest while a stopped method body bound to a shared fixture ignores its context
- **THEN** exits 130 once the shared fixture's AfterAll ran, leaving no shared fixture process behind

### Requirement: The run after a second Ctrl-C
Its processes gone, the run SHALL end on its own path, its stream complete and the run booked as interrupted; gotest SHALL exit by itself only when the run has not ended two seconds after that, or at a further SIGINT, and then between two events of the stream. An exit gotest makes itself SHALL first book the run as interrupted on a stream that does not hold that booking yet.

#### Scenario: A -json run whose method ignores the stop
- **WHEN** a second SIGINT reaches a -json run while a stopped method body ignores its context
- **THEN** books the run as interrupted on its stream

### Requirement: Stopping gotest through its standard input
With --control=stdin, gotest SHALL read its standard input by line: a stop line SHALL stop the run as a first SIGINT does; a force line SHALL act as a second SIGINT, never a repeat of the first, starting the stop if none is; the input's end SHALL stop a run not yet stopping. Lines and signals SHALL be one source: a SIGINT within 300ms of a stop line is that stop, a later one the second. Any other line SHALL be ignored, however long. Without --control, gotest SHALL NOT read its standard input.

#### Scenario: A stop line
- **WHEN** a stop line reaches gotest's standard input while a method holds
- **THEN** exits 130 and finishes the fixture teardown
- **AND** books the run as interrupted on its stream

#### Scenario: A force line after the stop
- **WHEN** a force line follows a stop line at once while the stopped method body ignores its context
- **THEN** releases the fixture at once, without AfterAll, exits 130 before a single stop's five-second grace is over, saying so, and leaves no suite process behind

#### Scenario: A force line with no stop under way
- **WHEN** a force line reaches gotest with no stop under way while the method body ignores its context
- **THEN** stops the run and forces the stop as a stop line followed by a force line does

#### Scenario: The input's end
- **WHEN** gotest's standard input ends while a method holds
- **THEN** stops the run as a SIGINT does: exit 130, the holding method's context ended and the fixture teardown finished

#### Scenario: Without the flag
- **WHEN** gotest runs without --control and its standard input carries a stop line, then ends
- **THEN** runs to its end, its exit the tests' own

#### Scenario: A stop line and a SIGINT
- **WHEN** a SIGINT follows a stop line
- **THEN** is the same stop within 300ms, finishing the fixture teardown, and later the second, abandoning the teardown saying so

### Requirement: A suite whose runner is gone
A suite process whose runner is gone SHALL stop by itself on every OS once its channel ends: it SHALL end the holding method's context, run none of the methods that have not started, run AfterAll before the fixture is released, and exit; on Unix it SHALL then end what its tests started.

#### Scenario: The runner is killed
- **WHEN** the runner of a suite process is killed while a method holds
- **THEN** ends the holding method's context
- **AND** the methods that have not started never run
- **AND** runs AfterAll before the fixture is released
- **AND** leaves no suite process behind
- **AND** ends a process the holding method started within 3s of the suite's exit, on Unix

### Requirement: A stop ends what the tests started
A run stopped while a test has a process of its own running SHALL end that process before gotest exits: once the suite's process has torn down, what is left of its process tree is, on Unix, interrupted and, past the teardown budget, killed, and on Windows killed at once.

#### Scenario: A process a test started
- **WHEN** the run is interrupted while a holding method has started a process of its own
- **THEN** ends that process before gotest exits
- **AND** interrupts it before killing it
- **AND** runs AfterAll before the fixture is released
