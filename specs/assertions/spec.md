# Assertions Specification

## Purpose
What gotest's assertions, polls and snapshots accept, where their failures point, what their failure messages say, and how they run in a Bubble's fake time.

## Requirements

### Requirement: Failure locations
An assertion that fails SHALL name the line it failed at and the assertion, in a method taking a *gotest.T or a *testing.T; inside a helper it SHALL name the helper's line and the caller's, also in a module whose path's first element has no dot, built with -trimpath, and also when the helper is in another such module the build requires.

#### Scenario: Failures in a plain build
- **WHEN** assertions fail in a method taking a *gotest.T, in one taking a *testing.T and in a helper
- **THEN** each failure names its assertion and the line it failed at
- **AND** the helper's failure names the helper's line and the caller's

#### Scenario: A helper in a dotless module under -trimpath
- **WHEN** a helper fails in a module whose path has no dot, built with -trimpath
- **THEN** the failure names the helper's line and the caller's

#### Scenario: A helper in a module whose later path element has a dot, under -trimpath
- **WHEN** a helper fails in a module whose path's first element has no dot and a later one has, built with -trimpath
- **THEN** the failure names the helper's line and the caller's

#### Scenario: A helper in a required dotless module under -trimpath
- **WHEN** a behavior another module declares fails in its helper, the module's path having no dot, required through a replace and built with -trimpath
- **THEN** the failure names the helper's line and the caller's

#### Scenario: A helper in a directory named like gotest's
- **WHEN** a helper fails in a file under a pkg/gotest directory of the user's module
- **THEN** the failure names the helper's line and the caller's

### Requirement: Counting assertions
Each assertion, MatchSnapshot and poll SHALL count once for the test of the T it is given, a T made from it, its *testing.T and a gotest.Go goroutine's included; a poll SHALL count once whatever its *R asserts, and the hooks of a method SHALL count for the method. A leaf, a test that opened no It, When or Each row, SHALL report its count as the gotest.assertions attribute when it ends, unless it was skipped or is an Each row whose body panicked; no other test SHALL report one.

#### Scenario: Assertions made in every place
- **WHEN** a leaf asserts on its T, its *testing.T, Ts made from them, in a helper, on a gotest.Go goroutine, in a poll and with TimeIsNow
- **THEN** reports one assertion per call, none for what the poll's R asserts

#### Scenario: Assertions made in hooks
- **WHEN** a method asserts only in BeforeEach and AfterEach
- **THEN** reports the hooks' two assertions as the method's

#### Scenario: Leaves below a method
- **WHEN** a method's When holds Its and its Each table rows
- **THEN** each It and each row reports its own count, and the method and the When report none
- **AND** an It that asserts only on the method's T reports 0
- **AND** a method whose Each table is empty reports 0

#### Scenario: A skipped test
- **WHEN** a test skips
- **THEN** reports no count

#### Scenario: A row that panics
- **WHEN** the body of an Each row panics
- **THEN** the row reports no count, and under --ci the run names no test as passing without an assertion

### Requirement: Declaring how a test asserts
t.AssertsBy(reason) SHALL declare that the test checks its outcome by other means than gotest's assertions: each leaf of the test, itself or one opened below it afterwards, SHALL report the reason, its runs of whitespace folded to one space, as the gotest.asserts-by attribute when it ends. An empty reason SHALL fail the test at the call.

#### Scenario: A leaf that declares how it asserts
- **WHEN** a leaf declares a reason and makes no assertion
- **THEN** reports the reason and a count of 0

#### Scenario: A declaration above an It
- **WHEN** a method declares a reason and then opens an It
- **THEN** the It reports the method's reason

#### Scenario: An empty reason
- **WHEN** a test declares an empty reason
- **THEN** fails at the line of the call

### Requirement: Named string types
Regexp, Contains and JSONEq SHALL treat a value of a named string type as the string it holds; JSONEq marshals one that implements json.Marshaler or encoding.TextMarshaler.

#### Scenario: A named pattern type
- **WHEN** Regexp is given a pattern of a named string type
- **THEN** compiles and matches it like a string

#### Scenario: Named string haystack and needle
- **WHEN** Contains compares named string kinds
- **THEN** checks the substring as it does for strings

#### Scenario: JSON text of a named string type
- **WHEN** JSONEq is given JSON text of a named string type
- **THEN** reads it as JSON, as it reads a string

### Requirement: A needle of the wrong type
Contains and NotContains SHALL fail, naming the haystack's type and the needle's, when the needle could be no element or key of the haystack, and SHALL name the type to convert it to only when the conversion keeps its value: a string kind to a string kind, a number that converts to the element type and back unchanged, sign included, and a rune, byte or byte slice to the string it is looked for in.

#### Scenario: A needle the haystack cannot hold
- **WHEN** Contains is given a needle no element of the haystack could be
- **THEN** fails naming the haystack's type and the needle's

#### Scenario: A needle that does not implement the element interface
- **WHEN** NotContains is given a needle that does not implement the interface the slice's elements are
- **THEN** fails naming the slice's type and the needle's

#### Scenario: A number of another numeric type
- **WHEN** Contains is given a number of another type than the slice's numeric elements
- **THEN** the failure names the type to convert it to

#### Scenario: A number the elements cannot hold exactly
- **WHEN** Contains is given a number the slice's numeric elements cannot hold exactly
- **THEN** the failure names no type to convert it to

#### Scenario: A rune, byte or byte slice in a string
- **WHEN** Contains is given a rune, a byte or a byte slice for a string
- **THEN** fails naming the string type to convert it to

#### Scenario: A needle a map cannot hash
- **WHEN** Contains is given a needle that is not comparable for a map keyed by an interface type
- **THEN** fails naming the needle's type

### Requirement: A nil needle
Contains SHALL take a nil needle as the nil element or key of a slice, array or map whose element or key type can be nil, and SHALL fail naming the haystack's type when it cannot be nil, a string's substring included.

#### Scenario: A map whose keys can be nil
- **WHEN** Contains is asked for a nil key in a map keyed by an interface or pointer type
- **THEN** finds the key when present and reports it absent otherwise

#### Scenario: A map whose keys cannot be nil
- **WHEN** Contains is asked for a nil key in a map whose key type cannot be nil
- **THEN** fails naming the map's type

#### Scenario: A slice whose elements can be nil
- **WHEN** Contains is asked for a nil element in a slice of a pointer type
- **THEN** finds the nil element when present and reports it absent otherwise

#### Scenario: A slice whose elements cannot be nil
- **WHEN** Contains is asked for a nil element in a slice whose element type cannot be nil
- **THEN** fails naming the slice's type

#### Scenario: A nil substring
- **WHEN** Contains is asked for a nil substring of a string
- **THEN** fails naming the string's type

### Requirement: Empty and NotEmpty on pointers
Empty and NotEmpty SHALL follow a pointer that is not nil to what it points to and SHALL fail the type guard when that has no length; a nil pointer SHALL be empty.

#### Scenario: A pointer to a value with no length
- **WHEN** NotEmpty is given a pointer that is not nil to a number or a struct
- **THEN** fails the type guard, naming NotNil and NotZero

#### Scenario: A pointer to a value with a length
- **WHEN** Empty and NotEmpty are given a pointer to a slice, or a nil pointer
- **THEN** the pointer is followed and the length decides, and the nil pointer is empty

### Requirement: InDelta at the edges of float64
InDelta SHALL fail when the delta is NaN, and SHALL hold two equal infinities within any delta.

#### Scenario: A NaN delta
- **WHEN** InDelta is given a NaN delta
- **THEN** fails: no distance is within NaN

#### Scenario: Equal infinities
- **WHEN** InDelta compares two equal infinities
- **THEN** they are within any delta

### Requirement: InDelta on integers
InDelta SHALL measure the distance between two integers exactly, neither rounding them through float64 nor overflowing their type.

#### Scenario: Integers past float64's exact range
- **WHEN** InDelta compares integers beyond float64's exact range
- **THEN** 9007199254740993 is not within a delta of 0 of 9007199254740992

#### Scenario: Integers at opposite ends of their type
- **WHEN** InDelta compares the smallest and the largest int64
- **THEN** measures their full distance, not one that wrapped around

### Requirement: Ordering a NaN
Greater, GreaterOrEqual, Less and LessOrEqual SHALL fail when either operand is NaN.

#### Scenario: A NaN operand
- **WHEN** an ordering assertion is given a NaN operand
- **THEN** fails: NaN is neither below nor above any number

### Requirement: A NaN among list elements
ElementsMatch SHALL fail when an element of either list is not equal to itself, a NaN or a struct, array or interface value holding one, naming the first such element and its list: a NaN matches nothing, itself included.

#### Scenario: A NaN in either list
- **WHEN** ElementsMatch is given a list holding a NaN
- **THEN** fails naming the element and its list, whichever list holds it and also when both hold one

### Requirement: Failure messages
A failure message SHALL format the extra arguments by the first when it is of any string kind and carry every extra argument when it is not, and ErrorAs SHALL name the type it expected when the error is of another type.

#### Scenario: Extra arguments without a format
- **WHEN** an assertion's first extra argument is not a string
- **THEN** every extra argument is in the message

#### Scenario: A format of a named string type
- **WHEN** an assertion's first extra argument is of a named string type
- **THEN** formats the arguments after it

#### Scenario: ErrorAs on another error type
- **WHEN** ErrorAs is given an error of another type
- **THEN** names the type it expected

### Requirement: Values an assertion cannot read
An assertion SHALL fail with a message, not panic, when an error's Error method panics or when list elements cannot be compared with ==.

#### Scenario: A nil pointer in a non-nil error
- **WHEN** NoError is given a non-nil error holding a nil pointer whose Error method panics
- **THEN** fails naming the error's type and the panic

#### Scenario: Elements that cannot be compared
- **WHEN** ElementsMatch or Subset is given elements of an interface type that hold slices
- **THEN** fails naming the element's type and Equal

### Requirement: JSON numbers
JSONEq SHALL compare numbers by value: integers beyond float64's exact range stay distinct, an integer equals its decimal spelling at any exponent, and -0 equals 0.

#### Scenario: Integers past float64's exact range
- **WHEN** JSONEq compares integers beyond float64's exact range
- **THEN** tells 9007199254740993 from 9007199254740992

#### Scenario: An integer and its decimal spelling
- **WHEN** JSONEq compares an integer with its decimal spelling
- **THEN** 1 equals 1.0

#### Scenario: Exponents beyond any float
- **WHEN** JSONEq compares numbers whose exponents are spelled differently, however large
- **THEN** 1e10000000 equals 10e9999999

#### Scenario: Negative zero
- **WHEN** JSONEq compares -0 with 0
- **THEN** they are equal

### Requirement: One JSON value
JSONEq SHALL fail when an input holds anything but whitespace after its JSON value.

#### Scenario: A stray closing bracket
- **WHEN** JSONEq is given a value followed by a stray } or ]
- **THEN** fails: the input is not valid JSON

### Requirement: JSON text in UTF-8
JSONEq SHALL fail when JSON text it is given is not valid UTF-8.

#### Scenario: Bytes that are not UTF-8
- **WHEN** JSONEq is given JSON text holding a byte that is not valid UTF-8
- **THEN** fails naming the offset of that byte

### Requirement: Mismatch diffs
When Equal fails on values that do not each render on one short line, its message SHALL render both one field, element or entry per line and SHALL mark the lines that differ under "diff (-expected +actual):" in hunks with three lines of context, without file headers or line numbers, each hunk led by the path of its first change; that diff SHALL show a final newline only one side ends in, and a long changed line around its first difference, marking a missing final newline on it too.

#### Scenario: Values that render on several lines
- **WHEN** Equal fails on values whose rendering spans lines
- **THEN** the message carries a line diff: hunks of changes with three lines of context, without file headers

#### Scenario: A final newline on one side
- **WHEN** Equal fails on multi-line values that differ only in a final newline
- **THEN** the diff marks the side that does not end in one

#### Scenario: A nested field
- **WHEN** Equal fails on structs that differ in one nested field
- **THEN** the diff marks that field's line and no other

#### Scenario: Where a hunk is
- **WHEN** Equal fails on values that differ in a field of an element
- **THEN** the hunk is led by the path of its first changed line, such as at [1].Name:

#### Scenario: A deleted element
- **WHEN** Equal fails on slices of structs one of which lacks an element
- **THEN** the diff marks that element from its opening line to its closing one

#### Scenario: A long changed line
- **WHEN** Equal fails on values whose one changed line is longer than 80 bytes
- **THEN** the diff shows that line around its first difference with a caret under it

#### Scenario: A long last line without a final newline
- **WHEN** Equal fails on multi-line values whose changed last line is longer than 80 bytes and ends in a newline on one side only
- **THEN** the diff shows that line around its first difference and marks the side without the newline

#### Scenario: A changed row of hex bytes
- **WHEN** Equal fails on byte slices that are not UTF-8 and differ inside a row
- **THEN** the hunk names the first differing byte, such as at [12]:, not the start of its row

### Requirement: Renderings
A rendering SHALL follow pointers, include unexported fields and show no addresses; SHALL order map entries by key, and keys that render alike by their values; SHALL split text at its newlines, show bytes that are not text in hex, values of package sync by their type alone and unsigned integers in decimal; SHALL indent no deeper than level 32, naming the depth of the lines below it; and SHALL stop at 50,000 lines or 4 MiB, naming where the values first differ and the two values there.

#### Scenario: Elements holding pointers
- **WHEN** Equal fails on slices whose elements hold distinct pointers to equal values and one element differs
- **THEN** the diff marks a line of that element only

#### Scenario: An unexported field
- **WHEN** Equal fails on structs that differ only in an unexported field
- **THEN** the diff marks that field's line

#### Scenario: Text that spans lines
- **WHEN** Equal fails on strings that span lines
- **THEN** the diff marks the changed lines of text

#### Scenario: Keys that render alike
- **WHEN** Equal fails on maps whose keys render alike, such as distinct pointers to equal values
- **THEN** entries are ordered by their values and only the changed entry is marked, the same way every time

#### Scenario: Byte slices of text
- **WHEN** Equal fails on byte slices of UTF-8 text that span lines
- **THEN** they render as []byte("…") split at their newlines and the diff marks the changed lines

#### Scenario: Byte slices that are not text
- **WHEN** Equal fails on byte slices that are not UTF-8
- **THEN** they render as rows of eight hex bytes

#### Scenario: Values of package sync
- **WHEN** Equal fails on structs that hold a sync.Mutex and differ in another field
- **THEN** the mutex renders as sync.Mutex{…}

#### Scenario: Unsigned integers
- **WHEN** Equal fails on values holding unsigned integers
- **THEN** they render in decimal, a uintptr in hex

#### Scenario: Deep values
- **WHEN** Equal fails on values nested more than 32 levels deep
- **THEN** lines deeper than 32 levels keep that level's indent and name their depth

#### Scenario: Values too large to render
- **WHEN** Equal fails on values whose renderings pass 50,000 lines and agree up to there
- **THEN** the message says where they are cut and names the path of their first difference
- **AND** shows the two values at that path

### Requirement: Mismatches without a diff
When Equal fails on values that each render on one short line, its message SHALL show both and no diff; on two long single-line strings, or byte slices of text, it SHALL name the byte offset of their first difference and show both around it, with a caret under it that counts a wide character as two columns; on other values that each render on one line, one of them longer than 160 bytes, it SHALL show both around their first difference with a caret under it.

#### Scenario: Short values
- **WHEN** Equal fails on values that each render on one short line
- **THEN** the message shows both values and no diff

#### Scenario: Long strings
- **WHEN** Equal fails on two long single-line strings
- **THEN** the message names the byte offset of the first difference and shows both strings around it

#### Scenario: Long byte slices of text
- **WHEN** Equal fails on two long single-line byte slices of UTF-8 text
- **THEN** the message names the byte offset of the first difference and shows both around it

#### Scenario: Wide characters
- **WHEN** Equal fails on two long strings with wide characters before their first difference
- **THEN** the caret sits under the difference, a wide character counting two columns

#### Scenario: Long single-line renderings
- **WHEN** Equal fails on values that each render on one line, one longer than 160 bytes, that first differ past byte 160
- **THEN** the message shows both around their first difference with a caret under it

### Requirement: Values that look alike
When Equal fails on values of different dynamic types, its message SHALL name both types and, for long single-line text of one kind, show the text as two long strings are shown; on values whose renderings are identical it SHALL show the difference of their raw fields or, when those render alike too, say where the values differ and that the rendering does not show it instead of showing the value twice. No Equal or NotEqual message SHALL show an address.

#### Scenario: Different dynamic types
- **WHEN** Equal fails on short values of different dynamic types
- **THEN** the message names both types and shows each value in its type

#### Scenario: Long strings of different types
- **WHEN** Equal fails on two long single-line strings of different types inside any
- **THEN** the message names both types, then the byte offset of the first difference and both strings around it

#### Scenario: GoString methods that render alike
- **WHEN** Equal fails on values whose GoString methods render them alike
- **THEN** the message shows the difference of their raw fields

#### Scenario: A difference the rendering hides
- **WHEN** Equal fails on values that render alike, such as two NaNs beside distinct pointers to equal values
- **THEN** the message names where they differ, says the rendering does not show it and shows the value once, without addresses

#### Scenario: NotEqual on values holding pointers
- **WHEN** NotEqual fails on values holding pointers
- **THEN** the message shows the value they share without addresses

### Requirement: Polls and their deadline
Eventually and Consistently SHALL judge a poll that started before waitFor by its result, even when it returns after waitFor and after many ticks; SHALL give a poll in flight at the deadline until waitFor past it, and fail, saying the poll is still running past its deadline, when it has not returned by then; and SHALL run a final poll at the deadline when no poll is in flight as it passes.

#### Scenario: An Eventually poll that hangs
- **WHEN** an Eventually poll runs past waitFor
- **THEN** fails no later than waitFor past the deadline and says the poll is still running past its deadline

#### Scenario: A Consistently poll that hangs
- **WHEN** a Consistently poll runs past waitFor
- **THEN** fails no later than waitFor past the deadline and says the poll is still running past its deadline

#### Scenario: A passing Consistently poll that ends after waitFor
- **WHEN** every Consistently poll passes but one runs past waitFor
- **THEN** passes

#### Scenario: An Eventually poll that passes after waitFor
- **WHEN** an Eventually poll started before waitFor passes after it
- **THEN** passes

#### Scenario: A Consistently poll slower than tick
- **WHEN** a passing Consistently poll in flight at the deadline takes many ticks
- **THEN** passes

#### Scenario: An Eventually final poll slower than tick
- **WHEN** the final Eventually poll passes after many ticks
- **THEN** passes

#### Scenario: A tick longer than waitFor
- **WHEN** tick is longer than waitFor and the first poll fails
- **THEN** a final poll runs at the deadline and can still pass

#### Scenario: A tick longer than waitFor for Consistently
- **WHEN** tick is longer than waitFor and every Consistently poll passes
- **THEN** a final poll runs at the deadline

### Requirement: Abandoned polls
A poll abandoned past its deadline SHALL keep running, since Go cannot stop it, and a panic it raises later SHALL be written to stderr with its stack instead of failing the test, which has already failed.

#### Scenario: A late panic
- **WHEN** a poll abandoned past its deadline panics later
- **THEN** the panic is written to stderr with its stack

### Requirement: Polling arguments
Eventually and Consistently SHALL fail without polling when waitFor or tick is not positive.

#### Scenario: A zero or negative duration
- **WHEN** waitFor or tick is not positive
- **THEN** fails saying both must be positive and polls nothing

### Requirement: Bubbles
gotest.Bubble(t, fn) SHALL run fn in a testing/synctest bubble on a T of t's test: its assertions SHALL count for that test and fail it at their lines, on an Each row's T failing the row and going on, and time in it SHALL be the bubble's fake clock, Eventually's and Consistently's polls included. Settle on that T SHALL return once every other goroutine of the bubble is durably blocked or has returned.

#### Scenario: An hour of backoff in a bubble
- **WHEN** a method waits an hour of backoff inside a Bubble
- **THEN** passes in less than a second of real time

#### Scenario: Assertions only inside a bubble
- **WHEN** a leaf asserts only inside a Bubble, on its T and its *testing.T
- **THEN** reports the two assertions as its count

#### Scenario: A failure inside a bubble
- **WHEN** an assertion fails inside a Bubble
- **THEN** fails the method at the assertion's line

#### Scenario: Bubbles in Each rows
- **WHEN** an Each row's Bubble fails
- **THEN** fails the row, and the next row runs and passes

#### Scenario: A poll in a bubble
- **WHEN** Eventually polls for an hour inside a Bubble and no poll passes
- **THEN** fails after an hour of fake time, in less than a second of real time

#### Scenario: Settling a bubble
- **WHEN** a goroutine in a Bubble writes a value as it returns
- **THEN** the callback reads the value after Settle

### Requirement: What a bubble refuses
In a Bubble's callback, It, When, Each and Bubble on its T, Run, Parallel and Deadline on its *testing.T, and Context, Go, It, When, Each, Bubble, FailNow and SkipNow on a T from outside the bubble SHALL fail the test at the call, saying what cannot run there. Settle on a T outside a bubble SHALL fail at the call. A bubble whose goroutines all block with no timer due SHALL fail the test at the Bubble, naming each blocked goroutine's line.

#### Scenario: An It in a bubble
- **WHEN** an It is opened inside a Bubble
- **THEN** fails at the It's line, saying a bubble runs no subtest

#### Scenario: Parallel in a bubble
- **WHEN** the bubble's *testing.T calls Parallel
- **THEN** fails at the call, saying Parallel cannot run in a bubble

#### Scenario: The method's T in its bubble
- **WHEN** a Bubble's callback asks the method's own T for its Context
- **THEN** fails at the call, saying to use the T the callback is given

#### Scenario: A deadlocked bubble
- **WHEN** every goroutine in a Bubble blocks on a channel with no timer due
- **THEN** fails at the Bubble, naming the deadlock and the blocked goroutine's line

#### Scenario: Settle outside a bubble
- **WHEN** Settle is given the method's T
- **THEN** fails at the call, saying Settle runs only in a bubble

### Requirement: A bubble and the Timeout
The Timeout SHALL bound the real time a Bubble takes, never its fake time: its callback's T SHALL carry the bubble's own context, which has no deadline and ends when the callback returns. When the test's context ends while the bubble runs, Bubble SHALL fail the test at its call, saying the bubble was abandoned, and return, leaving the bubble's goroutines to run on.

#### Scenario: A bubble blocked outside itself
- **WHEN** a Bubble waits on a mutex held outside it past the Timeout
- **THEN** fails at the Bubble, saying the bubble was abandoned

### Requirement: Snapshot sections
MatchSnapshot SHALL key each section by the exact subtest name and SHALL find the baselines beside the test, also when the package is built with -trimpath. Under -trimpath the caller's file cannot be opened and the package directory go test runs in stands in for it, so a snapshot taken in a helper of another package is found beside the package under test, not beside the helper.

#### Scenario: Each rows and twin subtests
- **WHEN** Each rows and same-named subtests match snapshots
- **THEN** #0, #1, x and x#01 each read their own section

#### Scenario: A build under -trimpath
- **WHEN** the package is built with -trimpath
- **THEN** the baselines are still found beside the test, _ext suffix included

#### Scenario: A snapshot taken in a poll
- **WHEN** MatchSnapshot is given the recorder of an Eventually or Consistently poll
- **THEN** reads the section of the test that polls

### Requirement: Baselines keyed by the release before exact names
When a section's exact key is missing, MatchSnapshot SHALL compare against the section under the key the release before exact names derived (a trailing #<digits> stripped), unless another test's exact key or another migration claimed it this run. Under GOTEST_CI it SHALL leave the file as it was; otherwise it SHALL rename a matching section to the exact key. Benchmark and fuzz snapshots, which that release filed under unknown.snap as _, SHALL NOT be migrated.

#### Scenario: An old-keyed baseline
- **WHEN** a baseline is keyed the way the release before exact names keyed it
- **THEN** its content is compared under the new key
- **AND** under GOTEST_CI the file is left as it was
- **AND** otherwise a matching section is renamed to the new key

#### Scenario: An old key another test holds
- **WHEN** the old key of a section is the exact key of another test
- **THEN** the section is not reused for a second key

### Requirement: Snapshot updates switched off
GOTEST_UPDATE_SNAPSHOTS and GOTEST_CI SHALL each be off when unset, empty or set to a false spelling of strconv.ParseBool (0, f, F, false, FALSE, False), and on when set to a true spelling (1, t, T, true, TRUE, True). With GOTEST_UPDATE_SNAPSHOTS off, a stale snapshot SHALL fail and its baseline file SHALL stay unchanged.

#### Scenario: Updates disabled
- **WHEN** GOTEST_UPDATE_SNAPSHOTS is 0
- **THEN** a stale baseline still fails and is left as it was

#### Scenario: Other false spellings
- **WHEN** GOTEST_CI and GOTEST_UPDATE_SNAPSHOTS are spelled FALSE and f
- **THEN** both are off: a missing baseline is written and a stale one still fails

#### Scenario: True spellings
- **WHEN** GOTEST_UPDATE_SNAPSHOTS is spelled true or T
- **THEN** a stale baseline passes and is rewritten

#### Scenario: An empty value
- **WHEN** GOTEST_CI and GOTEST_UPDATE_SNAPSHOTS are set to the empty string
- **THEN** both are off: a missing baseline is written and a stale one still fails

### Requirement: Switch values that are no boolean
Any other value of GOTEST_UPDATE_SNAPSHOTS or GOTEST_CI, one with a space around a spelling included, SHALL be refused, naming the variable and the value: a run, and every other command that takes a run's flags, SHALL end with exit 2 before anything runs, whatever flags it is given, and MatchSnapshot in a test binary started without the CLI SHALL fail without reading or writing a baseline.

#### Scenario: A value that is neither on nor off
- **WHEN** GOTEST_UPDATE_SNAPSHOTS or GOTEST_CI is set to a value that is no boolean
- **THEN** the run ends with exit 2 before any test runs, naming the variable and the value
- **AND** MatchSnapshot under plain go test fails naming the variable and the value, and leaves the baseline as it was

### Requirement: Snapshot line endings
MatchSnapshot SHALL read every carriage return before a newline, and those at the end of the value, as part of the line ending, so a baseline written for such a value matches it again.

#### Scenario: Carriage returns at line ends
- **WHEN** a value ends lines with runs of carriage returns, or ends in one
- **THEN** matches the baseline written with plain newlines

### Requirement: Snapshot names
MatchSnapshot SHALL refuse a name that spans lines or spells a section header, before it writes anything.

#### Scenario: A name that could forge a section
- **WHEN** a snapshot name spans lines or spells a section header
- **THEN** is refused before anything is written

### Requirement: Snapshots of a failed test
MatchSnapshot called for a test that has already failed SHALL write no baseline. With GOTEST_UPDATE_SNAPSHOTS on it SHALL leave the test's section as it was and add none; with updates off and no section it SHALL add none. Each time it SHALL say so in one line of the test's output, at the line of the call, naming the section. With updates off it SHALL still compare the value against a section that exists, and under GOTEST_CI a missing section SHALL still fail.

#### Scenario: A failed row while updating
- **WHEN** an Each row that has failed matches a snapshot with GOTEST_UPDATE_SNAPSHOTS on
- **THEN** leaves its section as it was and adds none, says so in the row's output, and still rewrites the section of a row that passed

#### Scenario: A failed row without a baseline
- **WHEN** an Each row that has failed matches a snapshot whose section is missing, updates off
- **THEN** writes no section and says so in the row's output, and a failed row whose section exists is still compared

#### Scenario: A failed method
- **WHEN** a method that failed without stopping matches a snapshot
- **THEN** its section is not rewritten under an update, and none is written when it is missing

### Requirement: Sections no test read
When a suite ran whole and passed under GOTEST_CI or GOTEST_UPDATE_SNAPSHOTS, MatchSnapshot SHALL name in one line the sections of the suite's snapshot file that no test of the run read, and SHALL leave the file and the verdict as they are. A run that -run narrows to a subtest, or -skip narrows at all, names none, and a section of a method that skipped itself is not unread.

#### Scenario: A section whose test is gone
- **WHEN** a suite that ran whole and passed under GOTEST_CI leaves a section of its snapshot file unread
- **THEN** names the file and the section in one line, and leaves the file and the verdict as they are

#### Scenario: A run narrowed to one method
- **WHEN** -run names one method of the suite
- **THEN** names no unread section

#### Scenario: A method that skipped itself
- **WHEN** a method of a suite that ran whole and passed under GOTEST_CI skips itself before it reads its section
- **THEN** names the sections no test read but not that method's
