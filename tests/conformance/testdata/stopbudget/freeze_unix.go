//go:build unix

package stopbudget

import (
	"os"
	"syscall"
	"time"
)

// freeze stops this process, again should it go on: a single stop was seen
// to get lost.
func freeze() {
	for {
		_ = syscall.Kill(os.Getpid(), syscall.SIGSTOP)
		time.Sleep(50 * time.Millisecond)
	}
}
