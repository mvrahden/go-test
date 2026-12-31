package protocol

// RunPackage is the package a -json run opens and closes itself under: its
// start event carries the Manifest, its verdict the RunResult. The space
// keeps it out of the import-path namespace.
const RunPackage = "gotest run"

// Manifest says what a run was: the CLI and the Go that ran it, its
// arguments, the checkout and the agent it ran under. A fact the run could
// not learn is left out.
type Manifest struct {
	Version   string   `json:"Version"`
	GoVersion string   `json:"GoVersion,omitempty"`
	Args      []string `json:"Args"`
	Commit    string   `json:"Commit,omitempty"`
	// Dirty is set only in a checkout: whether it has uncommitted changes.
	Dirty *bool  `json:"Dirty,omitempty"`
	Agent string `json:"Agent,omitempty"`
	// Build are the run's build flags its packages' input hashes cover,
	// each with its value as one word; absent for none.
	Build []string `json:"Build,omitempty"`
	// BuildContext identifies the target platform and relevant go env
	// settings without revealing their values.
	BuildContext string `json:"BuildContext,omitempty"`
	// Changed says a --changed run left out the packages it found
	// unchanged; absent for any other run.
	Changed *Changed `json:"Changed,omitempty"`
}

// Changed is how a --changed run narrowed itself.
type Changed struct {
	// Ran is how many packages it ran; Unchanged how many it left out.
	Ran       int `json:"Ran"`
	Unchanged int `json:"Unchanged"`
	// NoRecord marks a run that found no record and ran everything.
	NoRecord bool `json:"NoRecord,omitempty"`
	// Packages are the import paths it runs, sorted: Ran of them.
	Packages []string `json:"Packages"`
}

// InputHashField is the field a package's verdict event carries its input
// hash in.
const InputHashField = "InputHash"

// InterruptedField is the field a package's verdict event carries, true,
// when an interrupt cut the package off.
const InterruptedField = "Interrupted"

// EventsSchema numbers what gotest adds to go test's events; it grows when
// a field is added. 1: InterruptedField. 2: RunResult.Behaviors. 3: RunResult.Suites.
// 4: Traversal and RunResult.Selection.
const EventsSchema = 4

// SelectionResult is independent of assertion counts and Go's raw Tests.
type SelectionResult struct {
	Pattern string
	Status  string
	Targets map[string]string `json:"Targets,omitempty"`
}

// RunResult is what a run judged, including its exit and verdicts.
type RunResult struct {
	Selection *SelectionResult `json:"Selection,omitempty"`
	ExitCode  int              `json:"ExitCode"`
	// Packages counts each package by its last verdict; Tests counts every
	// test verdict, subtests included, nil for a text run, which keeps no
	// test verdicts.
	Packages Tally  `json:"Packages"`
	Tests    *Tally `json:"Tests,omitempty"`
	// Behaviors counts the verdicts of the tests that had no tests of their
	// own, and of a test that failed while none of its own did; nil where
	// the run could not count them, as before v1.43.
	Behaviors *Tally `json:"Behaviors,omitempty"`
	// NotRun is how many declared units the census found without a verdict;
	// absent when the census did not judge the run.
	NotRun *int `json:"NotRun,omitempty"`
	// Vacuous is how many tests passed without an assertion and declared no
	// other means; absent when no test's runtime reported a count.
	Vacuous *int `json:"Vacuous,omitempty"`
	// Suites carries the scope of each planned test or fuzz-seed wrapper.
	// A missing wrapper has unknown scope.
	Suites []SuiteScope `json:"Suites,omitempty"`
}

const (
	ScopeComplete    = "complete"
	ScopeFiltered    = "filtered"
	ScopeGuarded     = "guarded"
	ScopeInterrupted = "interrupted"
	ScopeIncomplete  = "incomplete"
	ScopeUnknown     = "unknown"
)

// SuiteScope records coverage independently of the wrapper's verdict.
// Test is the top-level name the events use. When several instances share
// that name, complete means every instance was complete.
type SuiteScope struct {
	Package string `json:"Package"`
	Test    string `json:"Test"`
	Status  string `json:"Status"`
	Reason  string `json:"Reason,omitempty"`
}

// Tally counts verdicts.
type Tally struct {
	Passed  int `json:"Passed"`
	Failed  int `json:"Failed"`
	Skipped int `json:"Skipped"`
}

// Add counts one verdict; another action counts nothing.
func (t *Tally) Add(action string) {
	switch action {
	case "pass":
		t.Passed++
	case "fail":
		t.Failed++
	case "skip":
		t.Skipped++
	}
}
