// Package proctree starts a command as the root of its own process tree and
// stops that tree and nothing else: a shutdown request or a force-kill never
// reaches the caller or a sibling tree.
//
// On Unix the tree is a process group. On Windows it is a hidden console of its
// own, which scopes the console control event a shutdown request is, plus a job
// object, which scopes the force-kill.
package proctree

import (
	"context"
	"os"
	"os/exec"
	"sync"
	"time"
)

// Tree owns one started command and every process it starts.
type Tree struct {
	cmd *exec.Cmd

	mu          sync.Mutex
	adopted     bool
	released    bool
	interrupted bool
	ctrlC       bool
	holdJob     bool
	sys         sysTree
}

// New prepares cmd to start as the root of its own tree. For a command made by
// exec.CommandContext, a canceled context asks the tree to shut down instead of
// killing the root. Call it before cmd starts.
func New(cmd *exec.Cmd) *Tree {
	t := &Tree{cmd: cmd}
	prepare(cmd)
	if cmd.Cancel == nil {
		return t
	}
	cmd.Cancel = func() error {
		if err := t.Interrupt(); err != nil {
			return os.ErrProcessDone
		}
		return nil
	}
	return t
}

// Start starts the command and takes ownership of its tree.
func (t *Tree) Start() error {
	if err := t.cmd.Start(); err != nil {
		return err
	}
	t.Adopt()
	return nil
}

// Adopt takes ownership of a command the caller started itself. It must run
// before anything waits for the command.
func (t *Tree) Adopt() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.adoptLocked()
}

// adoptLocked runs at most once. A canceled context can call Cancel between
// cmd.Start and Adopt; the command is not waited for yet, so its pid is still
// the command's.
func (t *Tree) adoptLocked() {
	if t.adopted || t.released || t.cmd.Process == nil {
		return
	}
	t.adopted = true
	t.sys.adopt(t.cmd.Process.Pid)
	if t.holdJob {
		t.sys.holdJob(t.cmd.Process)
	}
}

// Interrupt asks every process in the tree to shut down: SIGTERM to the process
// group on Unix, CTRL_BREAK on the tree's console on Windows. It returns
// os.ErrProcessDone once the tree is released or its root has exited, and nil
// for a command that never started.
func (t *Tree) Interrupt() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.released {
		return os.ErrProcessDone
	}
	t.adoptLocked()
	if !t.adopted {
		return nil
	}
	t.interrupted = true
	return t.sys.interrupt(t.cmd.Process.Pid, t.ctrlC)
}

// CtrlC sends the tree, once, what a terminal's Ctrl-C sends: SIGINT to the
// process group on Unix, CTRL_BREAK on the tree's console on Windows. What
// Interrupt sends later is left as it was. It returns as Interrupt does.
func (t *Tree) CtrlC() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.released {
		return os.ErrProcessDone
	}
	t.adoptLocked()
	if !t.adopted {
		return nil
	}
	t.interrupted = true
	return t.sys.interrupt(t.cmd.Process.Pid, true)
}

// InterruptLikeCtrlC makes Interrupt send what a terminal's Ctrl-C sends,
// SIGINT, in place of SIGTERM on Unix, for a program that stops gracefully on
// it: go test -fuzz saves what it found. Windows already sends a console
// control event, which Go reports as an interrupt. Call it before Interrupt.
func (t *Tree) InterruptLikeCtrlC() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ctrlC = true
}

// HoldJobWithRoot keeps the tree whole while its root lives, also once the
// caller has let go of it or died: on Windows the root is given a handle of
// its own to the tree's job, so the job, and what runs in it, ends only when
// the root and the caller have both let go. A process group on Unix needs no
// holder. Call it before the command starts.
func (t *Tree) HoldJobWithRoot() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.holdJob = true
}

// Linger waits until every process of an interrupted tree has exited, or
// until ctx ends; call it once the root has been waited for and before
// Release. The root may exit first while another process still finishes its
// shutdown: an -exec command ends on the interrupt, the test binary it runs
// is still tearing its fixtures down. A tree nobody interrupted returns at
// once.
func (t *Tree) Linger(ctx context.Context) {
	t.mu.Lock()
	wait := t.interrupted && t.adopted && !t.released
	t.mu.Unlock()
	if !wait {
		return
	}
	poll := time.NewTicker(lingerPoll)
	defer poll.Stop()
	for t.sys.alive(t.cmd.Process.Pid) {
		select {
		case <-ctx.Done():
			return
		case <-poll.C:
		}
	}
}

const lingerPoll = 50 * time.Millisecond

// End stops what a root left running in its tree once the root has been
// waited for: the rest is interrupted, unless the tree already was, given
// until ctx ends to exit, as Linger gives it, and then killed. It is for a root
// stopped some other way than Interrupt, whose tree nothing else signalled.
// Call it before Release. On Unix it signals the group by the reaped root's
// pid: a group with a member left keeps that id, but once the group is empty
// the id may be reused, so a signal can reach a stranger's group then.
func (t *Tree) End(ctx context.Context) {
	t.mu.Lock()
	interrupted := t.interrupted
	t.mu.Unlock()
	if interrupted || t.Interrupt() == nil {
		t.Linger(ctx)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.adopted && !t.released && t.sys.alive(t.cmd.Process.Pid) {
		_ = t.sys.kill(t.cmd.Process.Pid)
	}
}

// Kill stops every process in the tree at once. It returns os.ErrProcessDone
// once the tree is released, and nil for a command that never started.
func (t *Tree) Kill() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.released {
		return os.ErrProcessDone
	}
	t.adoptLocked()
	if !t.adopted {
		return nil
	}
	return t.sys.kill(t.cmd.Process.Pid)
}

// Release ends ownership; call it once the command has been waited for. Its pid
// may belong to another process from then on, so nothing is signalled after.
// It also kills what the root left running in its tree.
func (t *Tree) Release() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.released {
		return
	}
	t.released = true
	if t.adopted {
		t.sys.release(t.cmd.Process.Pid)
	}
}
