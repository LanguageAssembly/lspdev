//go:build unix

package process

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// runPlatformHelper handles Unix-only helper behaviours.
func runPlatformHelper(mode string) (int, bool) {
	switch mode {
	case "spawn-escaped-stderr":
		signal.Ignore(os.Interrupt, syscall.SIGTERM)
		pid, err := spawnEscaped("escaped-hold", false)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1, true
		}
		printJSON(map[string]int{"pid": pid})
		time.Sleep(time.Hour)
		return 0, true
	case "spawn-escaped-stderr-and-exit":
		pid, err := spawnEscaped("escaped-hold", false)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1, true
		}
		printJSON(map[string]int{"pid": pid})
		return 0, true
	case "spawn-escaped-stdout":
		signal.Ignore(os.Interrupt, syscall.SIGTERM)
		pid, err := spawnEscaped("escaped-hold", true)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1, true
		}
		printJSON(map[string]int{"pid": pid})
		time.Sleep(time.Hour)
		return 0, true
	case "escaped-hold":
		signal.Ignore(os.Interrupt, syscall.SIGTERM)
		time.Sleep(time.Hour)
		return 0, true
	}
	return 0, false
}

// spawnEscaped starts a grandchild in a new session that inherits only the
// chosen pipe (stdout or stderr) and ignores SIGTERM, so killing the child's
// process group leaves it alive holding the pipe open.
func spawnEscaped(mode string, holdStdout bool) (int, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return 0, err
	}
	defer func() { _ = devNull.Close() }()
	files := []*os.File{devNull, devNull, devNull}
	if holdStdout {
		files[1] = os.Stdout
	} else {
		files[2] = os.Stderr
	}
	attr := &os.ProcAttr{
		Env:   mergeEnv(Spec{Env: map[string]string{helperEnv: mode}}),
		Files: files,
		Sys:   &syscall.SysProcAttr{Setsid: true},
	}
	proc, err := os.StartProcess(exe, []string{exe}, attr)
	if err != nil {
		return 0, err
	}
	// Release sets Pid to -1, so read it first. Passing -1 to kill signals
	// every process the user owns.
	pid := proc.Pid
	_ = proc.Release()
	return pid, nil
}

// killEscaped kills one escaped grandchild. It refuses any pid that kill
// would read as a group or as every process of the user.
func killEscaped(pid int) {
	if pid <= 1 {
		panic(fmt.Sprintf("refusing to kill pid %d", pid))
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
}

func waitGone(pid int) {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && alive(pid) {
		time.Sleep(20 * time.Millisecond)
	}
}
