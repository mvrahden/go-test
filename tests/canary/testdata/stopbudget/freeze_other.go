//go:build !unix

package stopbudget

// freeze blocks for good where no signal stops a process.
func freeze() { select {} }
