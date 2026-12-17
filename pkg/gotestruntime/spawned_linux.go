//go:build linux

package gotestruntime

import (
	"syscall"
	"unsafe"
)

// startedProgram reports whether this process has had a child: one it
// reaped leaves a resident set in RUSAGE_CHILDREN, one alive or not reaped
// yet makes waitid find a child. Either check failing reads as a child.
func startedProgram() bool {
	var ru syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_CHILDREN, &ru) != nil || ru.Maxrss > 0 {
		return true
	}
	const pAll = 0
	var info [128]byte // siginfo_t
	for {
		_, _, errno := syscall.Syscall6(syscall.SYS_WAITID, pAll, 0, uintptr(unsafe.Pointer(&info)),
			syscall.WEXITED|syscall.WNOHANG|syscall.WNOWAIT, 0, 0)
		if errno != syscall.EINTR {
			return errno != syscall.ECHILD
		}
	}
}

// noteStart has nothing to keep here.
func noteStart() {}
