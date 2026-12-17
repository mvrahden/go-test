//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd || aix || solaris || windows)

package gotestruntime

// startedProgram cannot tell here: it reads as a child.
func startedProgram() bool { return true }

// noteStart has nothing to keep here.
func noteStart() {}
