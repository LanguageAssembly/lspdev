package process

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"
)

// ErrGraceElapsed reports that a shutdown phase ran out of time.
var ErrGraceElapsed = errors.New("shutdown grace period elapsed")

// stderrDrainTimeout and stdoutDrainTimeout bound how long Close waits for a
// pipe copy after the process tree is killed. An escaped descendant can hold
// the pipes open indefinitely; after this wait the parent end is closed.
const (
	stderrDrainTimeout = 200 * time.Millisecond
	stdoutDrainTimeout = 200 * time.Millisecond
)

// Proc is a live child. Stdin and Stdout are the exclusive LSP byte stream.
type Proc struct {
	waitErr         error
	closeErr        error
	cmd             *exec.Cmd
	stdin           *os.File
	stdout          *stdoutPipe
	stderrPipe      *os.File
	stderr          *ring
	waitDone        chan struct{}
	stderrDone      chan struct{}
	closing         chan struct{}
	sys             sysState
	grace           time.Duration
	closeOnce       sync.Once
	stderrCloseOnce sync.Once
	forced          atomic.Bool
}

// Stdin is the write end of the child's standard input.
func (p *Proc) Stdin() io.WriteCloser { return p.stdin }

// Stdout is the read end of the child's standard output. It reaches EOF
// only after the child and everything sharing the pipe have exited, so the
// last frames a server writes before it exits are never lost.
func (p *Proc) Stdout() io.ReadCloser { return p.stdout }

// PID is the child's process id.
func (p *Proc) PID() int { return p.cmd.Process.Pid }

// Stderr returns the retained tail of the child's stderr.
func (p *Proc) Stderr() string { return p.stderr.String() }

// StderrDropped is how many earlier stderr bytes fell out of the tail.
func (p *Proc) StderrDropped() int64 { return p.stderr.Dropped() }

// Done is closed once the child has exited.
func (p *Proc) Done() <-chan struct{} { return p.waitDone }

// ExitCode is the child's exit status, or -1 while it runs or when a signal
// ended it.
func (p *Proc) ExitCode() int {
	select {
	case <-p.waitDone:
		return p.cmd.ProcessState.ExitCode()
	default:
		return -1
	}
}

// State is the child's exit state, with its resource usage, or nil while
// it runs.
func (p *Proc) State() *os.ProcessState {
	select {
	case <-p.waitDone:
		return p.cmd.ProcessState
	default:
		return nil
	}
}

// Forced reports whether Close had to interrupt or kill the child.
func (p *Proc) Forced() bool { return p.forced.Load() }

// Wait blocks until the child exits and returns the classified exit.
func (p *Proc) Wait() error {
	<-p.waitDone
	return p.exitErr()
}

// Kill ends the child and its whole process tree at once.
func (p *Proc) Kill() error {
	return p.sys.killTree(p.cmd.Process)
}

// Close shuts the child down: it closes stdin and waits the grace period,
// interrupts and waits again, then kills the process tree. Whatever path
// the child takes, every process it started is killed before Close returns,
// so nothing outlives the run. When ctx ends first, Close kills at once.
func (p *Proc) Close(ctx context.Context) error {
	p.closeOnce.Do(func() {
		close(p.closing)
		_ = p.stdin.Close()
		p.closeErr = p.escalate(ctx)
		p.waitStderr()
		p.waitStdout()
		p.sys.release()
		if p.closeErr == nil {
			p.closeErr = p.exitErr()
		}
	})
	return p.closeErr
}

func (p *Proc) escalate(ctx context.Context) error {
	if p.await(ctx) {
		return nil
	}
	p.forced.Store(true)
	if ctx.Err() == nil && p.sys.interrupt(p.cmd.Process) == nil && p.await(ctx) {
		return nil
	}
	_ = p.sys.killTree(p.cmd.Process)
	<-p.waitDone
	if err := ctx.Err(); err != nil {
		return connErr("shutdown", err, p.stderr.String())
	}
	return nil
}

// exited reports whether the child is already gone.
func (p *Proc) exited() bool {
	select {
	case <-p.waitDone:
		return true
	default:
		return false
	}
}

// Exited reports whether the child has already exited.
func (p *Proc) Exited() bool { return p.exited() }

// await reports whether the child exited within one grace period. An exit
// that already happened wins over a context that has ended since.
func (p *Proc) await(ctx context.Context) bool {
	if p.exited() {
		return true
	}
	timer := time.NewTimer(p.grace)
	defer timer.Stop()
	select {
	case <-p.waitDone:
		return true
	case <-timer.C:
		return p.exited()
	case <-ctx.Done():
		return p.exited()
	}
}

// waitStderr waits a short, bounded time for the stderr copy, then closes the
// parent end so an escaped descendant holding it cannot block shutdown.
func (p *Proc) waitStderr() {
	if p.stderrPipe == nil {
		<-p.stderrDone
		return
	}
	select {
	case <-p.stderrDone:
		return
	default:
	}
	timer := time.NewTimer(stderrDrainTimeout)
	defer timer.Stop()
	select {
	case <-p.stderrDone:
	case <-timer.C:
		p.stderrCloseOnce.Do(func() { _ = p.stderrPipe.Close() })
		<-p.stderrDone
	}
}

// waitStdout gives a stdout reader a short, bounded time to reach EOF, then
// closes the parent end so an escaped descendant holding stdout open cannot
// block it forever. The reader may be busy between two reads, so what counts is
// that it has started. If nobody has read stdout, it stays open.
func (p *Proc) waitStdout() {
	if !p.stdout.started.Load() {
		return
	}
	select {
	case <-p.stdout.eof:
		return
	default:
	}
	timer := time.NewTimer(stdoutDrainTimeout)
	defer timer.Stop()
	select {
	case <-p.stdout.eof:
	case <-timer.C:
		_ = p.stdout.Close()
	}
}

// reap waits for the child, then kills whatever it left behind in its
// process tree, so no descendant outlives the server it belongs to and
// holds the stdio pipes open.
func (p *Proc) reap() {
	p.waitErr = p.cmd.Wait()
	_ = p.sys.killTree(p.cmd.Process)
	close(p.waitDone)
}

// exitErr classifies the exit once stderr is fully read, so the error
// carries the child's last words.
func (p *Proc) exitErr() error {
	p.waitStderr()
	if p.waitErr == nil {
		return nil
	}
	op := "wait"
	if _, ok := errors.AsType[*exec.ExitError](p.waitErr); ok {
		op = "exit"
	}
	return connErr(op, p.waitErr, p.stderr.String())
}
