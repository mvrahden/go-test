package linthelperreach

import "time"

// work is the code under test: its wait is what a benchmark measures.
func work() { time.Sleep(time.Millisecond) }

// background waits in a goroutine its caller does not wait for.
func background() { go func() { time.Sleep(time.Millisecond) }() }
