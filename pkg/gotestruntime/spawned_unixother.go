//go:build darwin || dragonfly || freebsd || netbsd || openbsd || aix || solaris

package gotestruntime

import "syscall"

// startedProgram reports whether this process has reaped a child: one
// leaves a resident set in RUSAGE_CHILDREN. A child never reaped is not
// seen here. A failed check reads as a child.
func startedProgram() bool {
	var ru syscall.Rusage
	return syscall.Getrusage(syscall.RUSAGE_CHILDREN, &ru) != nil || ru.Maxrss > 0
}

// noteStart has nothing to keep here.
func noteStart() {}
