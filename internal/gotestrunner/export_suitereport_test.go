package gotestrunner

// ExportRanFunctions are the generated functions of r's suite a text run
// counts as run.
var ExportRanFunctions = ranFunctions

// ExportRanNone reports whether r's binary ran no tests by its own warning.
var ExportRanNone = ranNone

// ExportNoteOldRuntime says what a run says of suite processes on a runtime
// that reports nothing.
func ExportNoteOldRuntime(c *OutputCollector) { c.noteOldRuntime() }
