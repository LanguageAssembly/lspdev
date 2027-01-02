//go:build unix

package buildrun

import (
	"fmt"
	"os/exec"
	"syscall"
)

// group puts the build in a process group of its own and makes
// cancelling it kill the whole group.
func group(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		_ = killGroup(cmd)
		return nil
	}
}

func killGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	// A pid of 1 or less cannot be negated into a safe process group id;
	// kill(-1, ...) signals every process the user owns.
	if cmd.Process.Pid <= 1 {
		return fmt.Errorf("buildrun: refusing to signal process group with pid %d", cmd.Process.Pid)
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	return nil
}
